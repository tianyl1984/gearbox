package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func archive(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		out, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func checkFile(t *testing.T, path string, want []byte) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("unexpected file %s: %v", path, err)
	}
}

func TestUpdatePair(t *testing.T) {
	const tag = "v1.2.3"
	binary := "gearbox"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	// The staged and final checks both execute the real, versioned CLI.
	candidate := filepath.Join(t.TempDir(), binary)
	build := exec.Command("go", "build", "-ldflags=-s -w -X main.version="+tag, "-o", candidate, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v, %s", err, out)
	}
	newCLI, err := os.ReadFile(candidate)
	if err != nil {
		t.Fatal(err)
	}
	cliName := fmt.Sprintf("gearbox-%s-%s.zip", runtime.GOOS, runtime.GOARCH)
	cliZip := archive(t, map[string][]byte{binary: newCLI})
	newDoc := []byte("---\nname: gearbox\nmetadata:\n  version: \"v1.2.3\"\n---\n")
	skillZip := archive(t, map[string][]byte{
		"gearbox/SKILL.md":              newDoc,
		"gearbox/references/driller.md": []byte("new"),
		"gearbox/scripts/install.sh":    []byte("mac"),
		"gearbox/scripts/install.ps1":   []byte("windows"),
	})
	manifest := []byte(fmt.Sprintf(`{"version":"%s","checksums":{"%s":"%x","gearbox-skill.zip":"%x"}}`,
		tag, cliName, sha256.Sum256(cliZip), sha256.Sum256(skillZip)))

	for _, tc := range []struct{ name, failure string }{
		{"update", ""}, {"already current", ""}, {"bad skill digest", "gearbox-skill.zip 的 SHA-256 校验失败"},
		{"bad CLI digest", cliName + " 的 SHA-256 校验失败"},
		{"download error", "404"}, {"rollback after verification", "版本校验失败"},
		{"bad release", "无效"}, {"CLI moved during download", "安装目标已变更"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			cfg := filepath.Join(home, ".config", "gearbox")
			record := filepath.Join(cfg, "install.json")
			dir := filepath.Join(home, "agent skills", "gearbox")
			doc := filepath.Join(dir, "SKILL.md")
			exe := filepath.Join(home, "bin", binary)
			oldDoc := []byte("---\nname: gearbox\n---\nmetadata:\n  version: v1.2.3\n")
			if tc.name == "already current" {
				oldDoc = newDoc
			}
			data, _ := json.Marshal(map[string]string{"skill_dir": dir})
			write(t, record, data)
			write(t, filepath.Join(cfg, "config.json"), []byte("unchanged"))
			write(t, doc, oldDoc)
			write(t, filepath.Join(dir, "obsolete"), []byte("old"))
			write(t, exe, []byte("old"))
			oldExe := exe
			var requests []string
			client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "" || req.Method != "GET" {
					t.Fatal("unexpected request")
				}
				url := req.URL.String()
				requests = append(requests, url)
				status := http.StatusOK
				var body []byte
				switch url {
				case "https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-version.json":
					body = manifest
					if tc.name == "bad release" {
						body = bytes.Replace(manifest, []byte(tag), []byte("../evil"), 1)
					}
				case downloadURL + tag + "/gearbox-skill.zip":
					body = skillZip
					if tc.name == "bad skill digest" {
						body = []byte("corrupt")
					}
				case downloadURL + tag + "/" + cliName:
					body = cliZip
					if tc.name == "bad CLI digest" {
						body = []byte("corrupt")
					}
					if tc.name == "CLI moved during download" {
						oldExe = exe + ".moved"
						if err := os.Rename(exe, oldExe); err != nil {
							t.Fatal(err)
						}
					}
					if tc.name == "download error" {
						status = 404
					}
					if tc.name == "rollback after verification" {
						// Force the installed CLI's version check to lose the Skill.
						if err := os.Remove(record); err != nil {
							t.Fatal(err)
						}
					}
				default:
					t.Fatalf("unexpected request: %s", url)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body))}, nil
			})}
			// Even if the CLI is current, a legacy Skill must trigger both downloads.
			got, err := run(client, exe, tag)
			checkFile(t, filepath.Join(cfg, "config.json"), []byte("unchanged"))
			for _, parent := range []string{filepath.Dir(dir), filepath.Dir(exe)} {
				if files, _ := filepath.Glob(filepath.Join(parent, ".gearbox-*")); len(files) != 0 {
					t.Fatalf("leftover staging files: %v", files)
				}
			}
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("expected %s, got %v", tc.failure, err)
				}
				checkFile(t, doc, oldDoc)
				checkFile(t, filepath.Join(dir, "obsolete"), []byte("old"))
				checkFile(t, oldExe, []byte("old"))
				return
			}
			if err != nil || got.After != (Versions{tag, tag}) {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}
			if tc.name == "already current" {
				if got.Changed || got.Before != got.After || len(requests) != 1 {
					t.Fatalf("unexpected update: %+v, %v", got, requests)
				}
				return
			}
			if !got.Changed || got.Before != (Versions{tag, unknown}) || len(requests) != 3 {
				t.Fatalf("unexpected update: %+v, %v", got, requests)
			}
			checkFile(t, doc, newDoc)
			checkFile(t, exe, newCLI)
			checkFile(t, record, data)
			if _, err := os.Stat(filepath.Join(dir, "obsolete")); !os.IsNotExist(err) {
				t.Fatal("old Skill was not replaced")
			}
		})
	}
}

func TestInvalidManifestStopsBeforeDownloadingArchives(t *testing.T) {
	validSum := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name, skill, cli, want string
		status                 int
	}{
		{"missing Skill checksum", "", validSum, skillArchive, 200},
		{"missing CLI checksum", validSum, "", cliArchive, 200},
		{"truncated checksum", validSum, "ab", cliArchive, 200},
		{"non-hex checksum", strings.Repeat("z", 64), validSum, skillArchive, 200},
		{"manifest unavailable", validSum, validSum, "gearbox-version.json", 404},
		{"forbidden", validSum, validSum, "403", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			dir := filepath.Join(home, "skills", "gearbox")
			record, _ := json.Marshal(map[string]string{"skill_dir": dir})
			write(t, filepath.Join(home, ".config", "gearbox", "install.json"), record)
			write(t, filepath.Join(dir, "SKILL.md"), []byte("---\nname: gearbox\n---\n"))
			sums := map[string]string{}
			if tc.skill != "" {
				sums[skillArchive] = tc.skill
			}
			if tc.cli != "" {
				sums[cliArchive] = tc.cli
			}
			data, _ := json.Marshal(map[string]any{"version": "v1.2.3", "checksums": sums})
			calls := 0
			client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 || req.URL.String() != manifestURL {
					t.Fatalf("unexpected request: %s", req.URL)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(bytes.NewReader(data))}, nil
			})}
			_, err := run(client, filepath.Join(home, "bin", "gearbox"), "v1.0.0")
			if calls != 1 || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected a single manifest request and %q, got %d and %v", tc.want, calls, err)
			}
		})
	}
}

func TestUnsafeArchive(t *testing.T) {
	for _, name := range []string{"gearbox/../escape", "gearbox/a/../../escape", "gearbox//file", "gearbox/a\\file", "other/SKILL.md"} {
		data := archive(t, map[string][]byte{name: []byte("test")})
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if unpackSkill(z, filepath.Join(t.TempDir(), "gearbox")) == nil {
			t.Fatalf("accepted path %q", name)
		}
	}
}

func TestPreserveFailedRollback(t *testing.T) {
	target := filepath.Join(t.TempDir(), "gearbox")
	write(t, target, []byte("original"))
	r, err := stage(target, "gearbox")
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.next, []byte("new"))
	if err := r.replace(); err != nil {
		t.Fatal(err)
	}
	// Block moving the new file out of the way.
	if err := os.Mkdir(r.next, 0700); err != nil {
		t.Fatal(err)
	}
	if err := r.restore(); err == nil || !strings.Contains(err.Error(), r.backup) {
		t.Fatalf("expected backup location: %v", err)
	}
	r.cleanup()
	checkFile(t, r.backup, []byte("original"))
}
