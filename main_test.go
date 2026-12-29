package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configPath(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return filepath.Join(home, ".config", "gearbox", "config.json")
}

func writeConfig(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func invoke(t *testing.T, wantExit int, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	code := execute(args, strings.NewReader(""), &out, &errOut)
	if code != wantExit {
		t.Fatalf("exit %d, stdout=%q, stderr=%q", code, out.String(), errOut.String())
	}
	if code != 0 {
		var failure struct{ Error string }
		if out.Len() != 0 || json.Unmarshal(errOut.Bytes(), &failure) != nil || failure.Error == "" {
			t.Fatalf("expected JSON error on stderr, got stdout=%q, stderr=%q", out.String(), errOut.String())
		}
		return failure.Error
	}
	if errOut.Len() != 0 || !json.Valid(out.Bytes()) {
		t.Fatalf("expected JSON on stdout, got stdout=%q, stderr=%q", out.String(), errOut.String())
	}
	return strings.TrimSpace(out.String())
}

func TestFirstRun(t *testing.T) {
	path := configPath(t)
	args := []string{"driller", "rule", "--search", "aaa"}
	if msg := invoke(t, 1, args...); !strings.Contains(msg, path) {
		t.Fatalf("missing config path: %s", msg)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("expected private config file, got %v, %v", info, err)
	}
	data, err := os.ReadFile(path)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, data) != nil || compact.String() != `{"driller":{"host":"https://xxx","token":"xxx"}}` {
		t.Fatalf("unexpected template %q, %v", data, err)
	}
	invoke(t, 1, args...)

	writeConfig(t, path, "{broken")
	invoke(t, 1, args...)
	if data, err := os.ReadFile(path); err != nil || string(data) != "{broken" {
		t.Fatal("existing configuration was overwritten")
	}
}

func TestArguments(t *testing.T) {
	path := configPath(t)
	invoke(t, 0, "--help")
	invoke(t, 0, "driller", "rule", "--help")
	for _, args := range [][]string{
		{"--version", "extra"}, {"update", "--cli"}, {"update", "--skill"},
		{"other"}, {"driller", "unknown"}, {"driller", "rule"},
		{"driller", "rule", "--search"}, {"driller", "rule", "--search", "  "},
		{"driller", "rule", "--search", "a", "b"}, {"driller", "rule", "--unknown"},
	} {
		invoke(t, 1, args...)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("help and invalid arguments should not initialize config")
	}
}

func TestLocalVersion(t *testing.T) {
	cfg := configPath(t)
	if got := invoke(t, 0, "--version"); got != `{"cli":"dev","skill":"unknown"}` {
		t.Fatal(got)
	}
	if got := invoke(t, 1, "update"); !strings.Contains(got, "install.json") {
		t.Fatal(got)
	}
	dir := filepath.Join(t.TempDir(), "中文 skills", "gearbox")
	record, _ := json.Marshal(map[string]string{"skill_dir": dir})
	writeConfig(t, filepath.Join(filepath.Dir(cfg), "install.json"), string(record))
	writeConfig(t, filepath.Join(dir, "SKILL.md"), "---\r\nname: gearbox\r\nmetadata:\r\n  version: \"v1.2.3\"\r\n---\r\n")
	if got := invoke(t, 0, "--version"); got != `{"cli":"dev","skill":"v1.2.3"}` {
		t.Fatal(got)
	}
	writeConfig(t, filepath.Join(dir, "SKILL.md"), "---\nname: other\n---\n")
	if got := invoke(t, 1, "update"); !strings.Contains(got, "name") {
		t.Fatal(got)
	}
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatal("version and update should not initialize Driller")
	}
}

func TestSearchRules(t *testing.T) {
	const keyword = `中文 "a&b"`
	const results = `[{"id":2,"matching_condition":"a&b","status":0,"param":null},{"id":1,"strategy":"直连"}]`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		exit   int
		want   string
	}{
		{"matches", 200, results, 0, results},
		{"empty", 200, "[]", 0, "[]"},
		{"login", 200, `{"error":302,"location":"https://example.org/"}`, 1, "鉴权失败"},
		{"missing endpoint", 200, `{"error":404}`, 1, "/api/listRule"},
		{"forbidden", 403, "denied", 1, "鉴权失败"},
		{"server error", 500, "test-secret", 1, "500"},
		{"invalid JSON", 200, "<html>", 1, "响应格式错误"},
		{"null", 200, "null", 1, "响应格式错误"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.RequestURI != "/api/listRule" ||
					r.Header.Get("Authorization") != "Bearer test-secret" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected request method, URL or headers")
				}
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["matching_condition"] != keyword {
					t.Errorf("unexpected body %v, %v", body, err)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			writeConfig(t, configPath(t), fmt.Sprintf(`{"driller":{"host":"%s/","token":"test-secret"}}`, server.URL))
			got := invoke(t, tc.exit, "driller", "rule", "--search", " "+keyword+" ")
			if (tc.exit == 0 && got != tc.want) || !strings.Contains(got, tc.want) || strings.Contains(got, "test-secret") {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
