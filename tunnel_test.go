package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	tunnelSource  = "https://source.example/中文.zip?signature=test-token&v=1"
	tunnelQueued  = `{"task":{"id":"job-1","status":"queued"}}`
	tunnelRunning = `{"task":{"id":"job-1","type":"url","status":"running","filename":"中文.zip","stage":"upload","transferred":4294967296,"total":8589934592,"url":"` + tunnelSource + `"}}`
	tunnelMissing = `{"error":"任务不存在"}`
)

type tunnelStep struct {
	method, response string
}

func expectTunnel(t *testing.T, steps ...tunnelStep) {
	t.Helper()
	expectServiceRequests(t, "tunnel", len(steps), func(i int, w http.ResponseWriter, r *http.Request) {
		step := steps[i]
		want := map[string]string{"taskId": "job-1"}
		if step.method == "taskSubmit" {
			want = map[string]string{"type": "url", "url": tunnelSource}
		}
		var body map[string]string
		if r.Method != "POST" || r.RequestURI != "/api/"+step.method || r.Header.Get("Content-Type") != "application/json" ||
			json.NewDecoder(r.Body).Decode(&body) != nil || !reflect.DeepEqual(body, want) {
			t.Errorf("unexpected request %d: %s %s %v", i, r.Method, r.RequestURI, body)
		}
		fmt.Fprint(w, step.response)
	})
}

func expectTunnelError(t *testing.T, code string, args ...string) {
	t.Helper()
	var out, errOut bytes.Buffer
	exit := execute(append([]string{"tunnel"}, args...), strings.NewReader(""), &out, &errOut)
	var got struct{ Code, Error string }
	if exit != 1 || out.Len() != 0 || json.Unmarshal(errOut.Bytes(), &got) != nil ||
		got.Code != code || got.Error == "" || strings.Contains(errOut.String(), "test-token") {
		t.Fatalf("expected %s, got exit %d, stdout=%q, stderr=%q", code, exit, out.String(), errOut.String())
	}
}

func TestTunnelArguments(t *testing.T) {
	cfg := configPath(t)
	for _, args := range [][]string{{"--help"}, {"tunnel"}, {"tunnel", "--help"}, {"tunnel", "-h"}} {
		help := invoke(t, 0, args...)
		for _, op := range []string{"add", "list", "status", "url", "download", "delete"} {
			if !strings.Contains(help, "gearbox tunnel --"+op) {
				t.Errorf("missing --%s in %s", op, help)
			}
		}
	}
	for _, args := range [][]string{
		{"--unknown"}, {"--add"}, {"--add", "file:///test-token"}, {"--add", "ftp://example.com"},
		{"--add", "https://"}, {"--add", "https://example.com/\r\nx"}, {"--add", tunnelSource, "--dry-run"},
		{"--add", tunnelSource, "--status", "job-1"}, {"--status", " "}, {"--url", "../invalid"},
		{"--list", "extra"}, {"--list=false"}, {"--list", "--list"}, {"--list", "--dry-run"},
		{"--list", "--output", "a"}, {"--delete", "job-1", "--list"}, {"--list", "--status", "job-1"},
		{"--status", "job-1", "extra"}, {"--url", "job-1", "--output", "a"},
		{"--download", "job-1", "--output", ""}, {"--download", "job-1", "--output", "a", "--output", "b"},
		{"--delete", "--dry-run"}, {"--delete", "job-1", "--dry-run=false"},
		{"--delete", "job-1", "--dry-run", "--dry-run"}, {"--delete", "job-1", "--delete", "job-2"},
	} {
		expectTunnelError(t, "invalid_argument", args...)
	}
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatal("help and invalid arguments should not initialize config")
	}
	expectTunnelError(t, "config_error", "--status", "job-1")
	writeConfig(t, cfg, `{"tunnel":{"host":"https://example.com"},"aria2":{"token":"test-token"}}`)
	expectTunnelError(t, "config_error", "--status", "job-1")
}

func TestTunnelAdd(t *testing.T) {
	expectTunnel(t, tunnelStep{"taskSubmit", tunnelQueued}, tunnelStep{"taskGet", tunnelRunning})
	got := invoke(t, 0, "tunnel", "--add", " "+tunnelSource+" ")
	want := `{"bytes_done":4294967296,"bytes_total":8589934592,"filename":"中文.zip","stage":"upload","status":"running","task_id":"job-1"}`
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestTunnelStatusAndURL(t *testing.T) {
	const success = `{"task":{"id":"job-1","status":"success","filename":"a.zip","size":10,"downloadUrl":"https://cdn.example/a.zip?sig=test-token&x=2"}}`
	const failed = `{"task":{"id":"job-1","status":"failed","error":"Get \"https://example.com/a?sig=test-token\": timeout"}}`
	expectTunnel(t, tunnelStep{"taskGet", success}, tunnelStep{"taskGet", success}, tunnelStep{"taskGet", failed})
	if got := invoke(t, 0, "tunnel", "--status", "job-1"); !strings.Contains(got, `"size":10`) || strings.Contains(got, "test-token") {
		t.Fatal(got)
	}
	if got := invoke(t, 0, "tunnel", "--url", "job-1"); got != `{"download_url":"https://cdn.example/a.zip?sig=test-token&x=2","filename":"a.zip","task_id":"job-1"}` {
		t.Fatal(got)
	}
	if got := invoke(t, 0, "tunnel", "--status", "job-1"); !strings.Contains(got, "timeout") || strings.Contains(got, "test-token") {
		t.Fatal(got)
	}
}

func TestTunnelErrors(t *testing.T) {
	for _, tc := range []struct{ name, op, response, code string }{
		{"login", "--status", `{"error":302,"location":"test-token"}`, "auth_failed"},
		{"endpoint", "--status", `{"error":404}`, "api_error"},
		{"rejected", "--status", `{"error":"test-token"}`, "api_error"},
		{"missing", "--delete", tunnelMissing, "not_found"},
		{"malformed", "--status", "test-token", "invalid_response"},
		{"wrong ID", "--delete", `{"task":{"id":"other","status":"running"}}`, "invalid_response"},
		{"bad status", "--status", `{"task":{"id":"job-1","status":"?!"}}`, "invalid_response"},
		{"queued", "--url", tunnelQueued, "task_not_ready"},
		{"running", "--download", tunnelRunning, "task_not_ready"},
		{"canceled", "--url", `{"task":{"id":"job-1","status":"canceled"}}`, "download_failed"},
		{"failed", "--download", `{"task":{"id":"job-1","status":"failed","error":"test-token"}}`, "download_failed"},
		{"missing URL", "--url", `{"task":{"id":"job-1","status":"success"}}`, "invalid_response"},
		{"bad URL", "--download", `{"task":{"id":"job-1","status":"success","downloadUrl":"file:///test-token"}}`, "invalid_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectTunnel(t, tunnelStep{"taskGet", tc.response})
			expectTunnelError(t, tc.code, tc.op, "job-1")
		})
	}
}

func TestTunnelDelete(t *testing.T) {
	expectTunnel(t, tunnelStep{"taskGet", tunnelRunning}, tunnelStep{"taskGet", tunnelRunning},
		tunnelStep{"taskDelete", `{"ok":true}`}, tunnelStep{"taskGet", tunnelMissing})
	for _, dry := range []bool{true, false} {
		args := []string{"tunnel", "--delete", "job-1"}
		if dry {
			args = append(args, "--dry-run")
		}
		raw := invoke(t, 0, args...)
		var result struct {
			TaskID           string `json:"task_id"`
			DryRun           bool   `json:"dry_run"`
			Changed          bool
			Status, Filename string
		}
		if json.Unmarshal([]byte(raw), &result) != nil || result.TaskID != "job-1" || result.DryRun != dry ||
			result.Changed == dry || result.Status != "running" || result.Filename != "中文.zip" || strings.Contains(raw, "test-token") {
			t.Fatal(raw)
		}
	}
}

func TestTunnelUnconfirmedWrites(t *testing.T) {
	for _, tc := range []struct {
		name, op, value string
		steps           []tunnelStep
	}{
		{"no ID", "--add", tunnelSource, []tunnelStep{{"taskSubmit", `{}`}}},
		{"no readback", "--add", tunnelSource, []tunnelStep{{"taskSubmit", tunnelQueued}, {"taskGet", tunnelMissing}}},
		{"other source", "--add", tunnelSource, []tunnelStep{{"taskSubmit", tunnelQueued}, {"taskGet", strings.Replace(tunnelRunning, tunnelSource, "https://other.example/", 1)}}},
		{"no ack", "--delete", "job-1", []tunnelStep{{"taskGet", tunnelQueued}, {"taskDelete", `{"ok":false}`}}},
		{"still present", "--delete", "job-1", []tunnelStep{{"taskGet", tunnelQueued}, {"taskDelete", `{"ok":true}`}, {"taskGet", tunnelQueued}}},
		{"endpoint missing", "--delete", "job-1", []tunnelStep{{"taskGet", tunnelQueued}, {"taskDelete", `{"ok":true}`}, {"taskGet", `{"error":404}`}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectTunnel(t, tc.steps...)
			expectTunnelError(t, "write_unconfirmed", tc.op, tc.value)
		})
	}
}

func completedTask(address, filename string) tunnelStep {
	return tunnelStep{"taskGet", fmt.Sprintf(`{"task":{"id":"job-1","status":"success","downloadUrl":%q,"filename":%q,"size":5}}`, address, filename)}
}

func TestTunnelDownload(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "本地 文件.zip")
	const contents = "\x01\x00\xff\r\n"
	server := expectHTTPRequests(t, 1, func(_ int, w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.RequestURI != "/file?sig=test-token&n=1" ||
			r.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("unexpected download request %s %s %v", r.Method, r.RequestURI, r.Header)
		}
		fmt.Fprint(w, contents)
	})
	step := completedTask(server+"/file?sig=test-token&n=1", "remote.zip")
	expectTunnel(t, step, step)
	raw := invoke(t, 0, "tunnel", "--download", "job-1", "--output", output)
	var result struct {
		TaskID string `json:"task_id"`
		Path   string
		Size   int64
	}
	if json.Unmarshal([]byte(raw), &result) != nil || result.TaskID != "job-1" || result.Path != output ||
		result.Size != int64(len(contents)) || strings.Contains(raw, "test-token") {
		t.Fatal(raw)
	}
	expectTunnelError(t, "conflict", "--download", "job-1", "--output", output)
	if data, err := os.ReadFile(output); err != nil || string(data) != contents {
		t.Fatalf("unexpected file contents %q, %v", data, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("unexpected files %v, %v", files, err)
	}
}

func TestTunnelDownloadFailures(t *testing.T) {
	for _, name := range []string{"http", "size", "interrupted", "conflict"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			output := filepath.Join(dir, "local.zip")
			server := expectHTTPRequests(t, 1, func(_ int, w http.ResponseWriter, r *http.Request) {
				switch name {
				case "http":
					http.Error(w, "test-token", http.StatusForbidden)
				case "size":
					fmt.Fprint(w, "abc")
				case "interrupted":
					w.Header().Set("Content-Length", "5")
					fmt.Fprint(w, "ab")
				case "conflict":
					if err := os.WriteFile(output, []byte("original"), 0600); err != nil {
						t.Error(err)
					}
					fmt.Fprint(w, "12345")
				}
			})
			expectTunnel(t, completedTask(server+"/file?sig=test-token", "file.zip"))
			code, count := "download_failed", 0
			if name == "conflict" {
				code, count = "conflict", 1
			}
			expectTunnelError(t, code, "--download", "job-1", "--output", output)
			if files, err := os.ReadDir(dir); err != nil || len(files) != count {
				t.Fatalf("unexpected files %v, %v", files, err)
			}
			if name == "conflict" {
				if data, err := os.ReadFile(output); err != nil || string(data) != "original" {
					t.Fatalf("overwrote another file: %q, %v", data, err)
				}
			}
		})
	}
}

func TestTunnelDefaultFilename(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	server := expectHTTPRequests(t, 2, func(_ int, w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "12345")
	})
	address := server + "/object/fallback%20name.zip?sig=test-token"
	expectTunnel(t, completedTask(address, "中文.zip"), completedTask(address, ""),
		completedTask(address, "../escape"), completedTask(address, `..\escape`))
	for _, name := range []string{"中文.zip", "fallback name.zip"} {
		got := invoke(t, 0, "tunnel", "--download", "job-1")
		if data, err := os.ReadFile(name); err != nil || string(data) != "12345" || strings.Contains(got, "test-token") {
			t.Fatalf("got %s, contents %q, %v", got, data, err)
		}
	}
	expectTunnelError(t, "invalid_argument", "--download", "job-1")
	expectTunnelError(t, "invalid_argument", "--download", "job-1")
}

func expectTunnelList(t *testing.T, pages ...string) {
	t.Helper()
	expectServiceRequests(t, "tunnel", len(pages), func(i int, w http.ResponseWriter, r *http.Request) {
		want := map[string]any{"limit": float64(200)}
		if i != 0 {
			want["cursor"] = "cursor-1"
		}
		var body map[string]any
		if r.Method != "POST" || r.RequestURI != "/api/taskList" || r.Header.Get("Content-Type") != "application/json" ||
			json.NewDecoder(r.Body).Decode(&body) != nil || !reflect.DeepEqual(body, want) {
			t.Errorf("unexpected page request %d: %s %s %v", i, r.Method, r.RequestURI, body)
		}
		fmt.Fprint(w, pages[i])
	})
}

func TestTunnelList(t *testing.T) {
	expectTunnelList(t,
		`{"list":[
			{"id":"job-3","type":"url","status":"running","url":"https://source.example/?sig=test-token",
			 "stage":"upload","transferred":10,"total":20,"createdAt":1800000000001},
			{"id":"job-2","type":"docker","status":"success","filename":"sample.tar","size":42,
			 "downloadUrl":"https://cdn.example/?sig=test-token","createdAt":1800000000000}
		],"nextCursor":"cursor-1"}`,
		`{"list":[{"id":"job-1","type":"url","status":"failed","createdAt":1800000000000,
			"error":"GET https://example.org/?token=test-token failed"}],"nextCursor":""}`)
	raw := invoke(t, 0, "tunnel", "--list")
	var got []struct {
		Index                                int
		TaskID                               string `json:"task_id"`
		Status, Type, Filename, Stage, Error string
		Done                                 int64 `json:"bytes_done"`
		Total                                int64 `json:"bytes_total"`
		Size                                 int64
		CreatedAt                            int64 `json:"created_at"`
	}
	if json.Unmarshal([]byte(raw), &got) != nil || len(got) != 3 || strings.Contains(raw, "test-token") ||
		got[0].Index != 1 || got[0].TaskID != "job-3" || got[0].CreatedAt != 1800000000001 || got[0].Type != "url" ||
		got[0].Status != "running" || got[0].Stage != "upload" || got[0].Done != 10 || got[0].Total != 20 ||
		got[1].Index != 2 || got[1].TaskID != "job-2" || got[1].Type != "docker" || got[1].Filename != "sample.tar" || got[1].Size != 42 ||
		got[2].Index != 3 || got[2].TaskID != "job-1" || got[2].Status != "failed" || !strings.Contains(got[2].Error, "failed") {
		t.Fatal(raw)
	}
}

func TestTunnelListPageBoundary(t *testing.T) {
	rows := make([]string, 200)
	for i := range rows {
		rows[i] = fmt.Sprintf(`{"id":"task-%d","status":"queued","type":"url","createdAt":%d}`, i, 200-i)
	}
	full := `{"list":[` + strings.Join(rows, ",") + `]`
	t.Run("empty", func(t *testing.T) {
		expectTunnelList(t, `{"list":[]}`)
		if raw := invoke(t, 0, "tunnel", "--list"); raw != "[]" {
			t.Fatal(raw)
		}
	})
	t.Run("legacy worker at capacity", func(t *testing.T) {
		expectTunnelList(t, full+"}")
		expectTunnelError(t, "api_error", "--list")
	})
	t.Run("exactly 200", func(t *testing.T) {
		expectTunnelList(t, full+`,"nextCursor":""}`)
		raw := invoke(t, 0, "tunnel", "--list")
		var got []struct{ Index int }
		if json.Unmarshal([]byte(raw), &got) != nil || len(got) != 200 || got[199].Index != 200 {
			t.Fatalf("expected 200 indexed items, got %d", len(got))
		}
	})
}

func TestTunnelListErrors(t *testing.T) {
	const first = `{"list":[{"id":"job-1","status":"running"}],"nextCursor":"cursor-1"}`
	for _, tc := range []struct {
		name, code string
		pages      []string
	}{
		{"invalid JSON", "invalid_response", []string{"test-token"}},
		{"no list", "invalid_response", []string{`{"list":null}`}},
		{"bad ID", "invalid_response", []string{`{"list":[{"id":"../a","status":"running"}]}`}},
		{"bad state", "invalid_response", []string{`{"list":[{"id":"job-1","status":"?"}]}`}},
		{"empty with cursor", "invalid_response", []string{`{"list":[],"nextCursor":"cursor-1"}`}},
		{"cursor repeats", "invalid_response", []string{first, strings.Replace(first, "job-1", "job-2", 1)}},
		{"missing pagination metadata", "invalid_response", []string{first, `{"list":[]}`}},
		{"duplicate ID", "invalid_response", []string{first, `{"list":[{"id":"job-1","status":"success"}],"nextCursor":""}`}},
		{"second page denied", "auth_failed", []string{first, `{"error":302,"location":"test-token"}`}},
		{"read failure", "api_error", []string{first, `{"error":500}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectTunnelList(t, tc.pages...)
			expectTunnelError(t, tc.code, "--list")
		})
	}
}
