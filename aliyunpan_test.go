package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestAliyunpanArguments(t *testing.T) {
	path := configPath(t)
	for _, args := range [][]string{{"--help"}, {"aliyunpan"}, {"aliyunpan", "-h"}, {"aliyunpan", "file", "--help"}} {
		help := invoke(t, 0, args...)
		if !strings.Contains(help, "gearbox aliyunpan file --list") || !strings.Contains(help, "file --delete") ||
			!strings.Contains(help, "file --rename") || !strings.Contains(help, "--new-name") {
			t.Fatalf("missing file usage: %v", args)
		}
	}
	for _, args := range [][]string{
		{"unknown"}, {"file"}, {"file", "--path", "/a"}, {"file", "--list", "extra"},
		{"file", "--list", "--list"}, {"file", "--list=false"}, {"file", "--unknown"},
		{"file", "--list", "--path"}, {"file", "--list", "--path", " "},
		{"file", "--list", "--path", "/a", "--path", "/b"},
		{"file", "--download"}, {"file", "--download", ""}, {"file", "--download", "2"},
		{"file", "--download", "/"}, {"file", "--download", "/ "}, {"file", "--download", "/a/../b"},
		{"file", "--download", "/a", "--download", "/b"}, {"file", "--download", "/a", "/b"},
		{"file", "--list", "--download", "/a"}, {"file", "--download", "/a", "--path", "/b"},
		{"file", "--download", "/a", "--save-to", "/tmp"},
		{"file", "--rename"}, {"file", "--rename", "/a"}, {"file", "--rename", "/a", "--dry-run"},
		{"file", "--rename", "/", "--new-name", "b"}, {"file", "--rename", "a", "--new-name", "b"},
		{"file", "--rename", "/a", "--new-name", ""}, {"file", "--rename", "/a", "--new-name", "  "},
		{"file", "--rename", "/a", "--new-name", " . "}, {"file", "--rename", "/a", "--new-name", ".."},
		{"file", "--rename", "/a", "--new-name", "b/c"}, {"file", "--rename", "/a", "--new-name", `b\c`},
		{"file", "--rename", "/a", "--new-name", "--dry-run"}, {"file", "--rename", "/a", "--new-name", "--help"},
		{"file", "--rename", "/a", "--new-name", "b", "--dry-run=false"},
		{"file", "--rename", "/a", "--new-name", "b", "--new-name", "c"},
		{"file", "--rename", "/a", "--new-name", "b", "--rename", "/c"},
		{"file", "--rename", "/a", "--new-name", "b", "--delete", "/c"},
		{"file", "--rename", "/a", "--new-name", "b", "--path", "/"},
		{"file", "--list", "--new-name", "b"}, {"file", "--delete", "/a", "--new-name", "b"},
		{"file", "--download", "/a", "--new-name", "b"},
		{"file", "--delete"}, {"file", "--delete", ""}, {"file", "--delete", "2"},
		{"file", "--delete", "/"}, {"file", "--delete", "/ "}, {"file", "--delete", "/a/../b"},
		{"file", "--delete", "/a//b"}, {"file", "--delete", `/a\b`}, {"file", "--delete", "/a", "/b"},
		{"file", "--delete", "/a", "--delete", "/a/"}, {"file", "--delete", "/a/b/c", "--delete", "/a"},
		{"file", "--delete", "/a", "--list"}, {"file", "--delete", "/a", "--path", "/b"},
		{"file", "--download", "/a", "--delete", "/b"}, {"file", "--delete", "/a", "--dry-run=false"},
		{"file", "--delete", "/a", "--dry-run", "--dry-run"}, {"file", "--dry-run"},
		{"file", "--list", "--dry-run"}, {"file", "--download", "/a", "--dry-run"},
	} {
		expectAliyunpanFailure(t, args[0], "invalid_argument", args[1:]...)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("help and invalid arguments should not initialize configuration")
	}
}

func TestAliyunpanConfig(t *testing.T) {
	path := configPath(t)
	args := []string{"aliyunpan", "file", "--list"}
	if msg := invoke(t, 1, args...); !strings.Contains(msg, path) || !strings.Contains(msg, "aliyunpan.token") {
		t.Fatalf("unexpected first run message: %s", msg)
	}
	for _, cfg := range []string{
		`{"driller":{"host":"https://example.com","token":"private"}}`,
		`{"aliyunpan":{"host":"https://xxx","token":"xxx"}}`,
		`{"aliyunpan":{"host":"https://example.com"}}`,
		`{"aliyunpan":{"host":"https://user:private@example.com","token":"private"}}`,
		`{"aliyunpan":{"host":"https://example.com/?token=private","token":"private"}}`,
	} {
		writeConfig(t, path, cfg)
		if msg := invoke(t, 1, args...); !strings.Contains(msg, "aliyunpan.host") || strings.Contains(msg, "private") {
			t.Fatalf("unexpected config error: %s", msg)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != cfg {
			t.Fatal("existing configuration was overwritten")
		}
	}
}

func fileListPage(files, marker string) string {
	return `{"code":0,"data":{"target":{"path":"/电影","isFolder":true,"driveId":"d1"},"files":[` + files + `],"nextMarker":"` + marker + `"}}`
}

func expectParentList(t *testing.T, r *http.Request, dir, driveID, marker string) {
	t.Helper()
	query := url.Values{"path": {dir}}
	if driveID != "" {
		query.Set("driveId", driveID)
	}
	if marker != "" {
		query.Set("marker", marker)
	}
	if r.Method != "GET" || r.URL.Path != "/api/files" || !reflect.DeepEqual(r.URL.Query(), query) {
		t.Errorf("expected GET /api/files with %v, got %s %s", query, r.Method, r.RequestURI)
	}
}

func TestAliyunpanList(t *testing.T) {
	const folder = "/电影 & 4K+#% "
	const marker = "a+/b=&"
	pages := []struct {
		query url.Values
		data  string
	}{
		{url.Values{"path": {"/"}}, `{
			"target":{"isFolder":true,"driveId":"d1"},
			"files":[{"index":99,"fileId":"f1","fileName":"电影 & 4K+#% ","path":"/电影 & 4K+#% ","isFolder":true,"fileSize":0,"updatedAt":"2026-06-01"}],
			"nextMarker":"a+/b=&"
		}`},
		{url.Values{"path": {"/"}, "marker": {marker}, "driveId": {"d1"}}, `{
			"target":{"isFolder":true,"driveId":"d1"},
			"files":[
				{"fileId":"f2","fileName":"a.txt","path":"/a.txt","isFolder":false,"fileSize":4294967296,"updatedAt":"2026-06-02","thumbnail":"private"},
				{"fileId":"f4","fileName":"b.txt","path":"/b.txt","isFolder":false,"fileSize":2,"updatedAt":"2026-06-03"}
			],
			"nextMarker":""
		}`},
		{url.Values{"path": {folder}}, `{
			"target":{"isFolder":true},"files":[{"fileId":"f3","fileName":"新片","path":"/电影 & 4K+#% /新片","isFolder":true}],"nextMarker":""
		}`},
		{url.Values{"path": {folder + "/新片"}}, `{"target":{"isFolder":true},"files":[],"nextMarker":""}`},
	}
	expectServiceRequests(t, "aliyunpan", len(pages), func(i int, w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/files" || !reflect.DeepEqual(r.URL.Query(), pages[i].query) {
			t.Errorf("unexpected request %s %s, want GET /api/files with %v", r.Method, r.RequestURI, pages[i].query)
		}
		fmt.Fprintf(w, `{"code":0,"message":"ok","data":%s}`, pages[i].data)
	})
	list := func(args ...string) string {
		t.Helper()
		return invoke(t, 0, append([]string{"aliyunpan", "file", "--list"}, args...)...)
	}
	type entry struct {
		Index     int    `json:"index"`
		ID        string `json:"file_id"`
		Name      string `json:"name"`
		Path      string `json:"path"`
		IsFolder  bool   `json:"is_folder"`
		Size      int64  `json:"size"`
		UpdatedAt string `json:"updated_at"`
	}
	var root, children []entry
	raw := list()
	want := []entry{
		{1, "f1", "电影 & 4K+#% ", folder, true, 0, "2026-06-01"},
		{2, "f2", "a.txt", "/a.txt", false, 4294967296, "2026-06-02"},
		{3, "f4", "b.txt", "/b.txt", false, 2, "2026-06-03"},
	}
	if json.Unmarshal([]byte(raw), &root) != nil || !reflect.DeepEqual(root, want) || strings.Contains(raw, "private") {
		t.Fatalf("unexpected root listing: %s", raw)
	}
	raw = list("--path", root[0].Path)
	if json.Unmarshal([]byte(raw), &children) != nil || len(children) != 1 || children[0].Index != 1 || children[0].Path != folder+"/新片" {
		t.Fatalf("unexpected subdirectory: %s", raw)
	}
	if got := list("--path", children[0].Path); got != "[]" {
		t.Fatalf("empty directory = %s", got)
	}
}

func TestAliyunpanFailures(t *testing.T) {
	const first = `{"code":0,"data":{"target":{"isFolder":true},"files":[{"fileId":"a","fileName":"a","path":"/a","isFolder":true}],"nextMarker":"m"}}`
	for _, tc := range []struct {
		name       string
		status     int
		body, code string
	}{
		{"auth", 401, "test-token", "auth_failed"},
		{"redirect", 302, "", "api_error"},
		{"missing", 404, "", "not_found"},
		{"unavailable", 503, "test-token", "api_error"},
		{"account", 200, `{"code":1001,"message":"test-token"}`, "not_logged_in"},
		{"upstream", 200, `{"code":1002,"message":"test-token"}`, "api_error"},
		{"invalid", 200, "<html>", "invalid_response"},
		{"missing code", 200, `{"data":{"target":{"isFolder":true},"files":[]}}`, "invalid_response"},
		{"missing target", 200, `{"code":0,"data":{"files":[]}}`, "invalid_response"},
		{"missing files", 200, `{"code":0,"data":{"target":{"isFolder":true}}}`, "invalid_response"},
		{"invalid item", 200, `{"code":0,"data":{"target":{"isFolder":true},"files":[null]}}`, "invalid_response"},
		{"file", 200, `{"code":0,"data":{"target":{"isFolder":false},"files":[]}}`, "invalid_argument"},
		{"repeat marker", 200, first, "invalid_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", 2, func(i int, w http.ResponseWriter, r *http.Request) {
				if i == 0 {
					fmt.Fprint(w, first)
					return
				}
				if tc.status == 302 {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			expectAliyunpanFailure(t, "file", tc.code, "--list")
		})
	}
}

func expectAliyunpanFailure(t *testing.T, module, code string, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	exit := execute(append([]string{"aliyunpan", module}, args...), strings.NewReader(""), &out, &errOut)
	var failure struct{ Code, Error string }
	if exit != 1 || out.Len() != 0 || json.Unmarshal(errOut.Bytes(), &failure) != nil ||
		failure.Code != code || failure.Error == "" || strings.Contains(errOut.String(), "test-token") {
		t.Fatalf("exit %d, stdout=%q, stderr=%q", exit, out.String(), errOut.String())
	}
	return failure.Error
}

const serverDownloadDir = "/data/a1550caff46f42c2847572695905039b"

func TestAliyunpanDownload(t *testing.T) {
	if help := invoke(t, 0, "aliyunpan", "file", "--help"); !strings.Contains(help, "--download") || !strings.Contains(help, serverDownloadDir) {
		t.Fatalf("missing download usage: %s", help)
	}
	for _, tc := range []struct {
		source, state string
	}{
		{"/电影/示例 & 4K+#[1].mp4", "running"},
		{"/带空格的目录 ", "completed"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", 2, func(i int, w http.ResponseWriter, r *http.Request) {
				if i == 0 {
					if r.Method != "POST" || r.RequestURI != "/api/transfer/download" || r.Header.Get("Content-Type") != "application/json" {
						t.Errorf("unexpected download request %s %s", r.Method, r.RequestURI)
					}
					var got map[string]any
					want := map[string]any{"panPaths": []any{tc.source}, "saveTo": serverDownloadDir, "isOverwrite": false}
					if json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("unexpected download payload: %v", got)
					}
					fmt.Fprint(w, `{"code":0,"data":{"id":"job-1","state":"queued"}}`)
					return
				}
				if r.Method != "GET" || r.RequestURI != "/api/transfer/jobs/job-1" {
					t.Errorf("unexpected readback %s %s", r.Method, r.RequestURI)
				}
				fmt.Fprintf(w, `{"code":0,"data":{"id":"job-1","type":"download","state":"%s","saveTo":"%s","message":"test-token"}}`, tc.state, serverDownloadDir)
			})
			raw := invoke(t, 0, "aliyunpan", "file", "--download", tc.source)
			want := map[string]string{"job_id": "job-1", "state": tc.state, "path": tc.source, "save_to": serverDownloadDir}
			var got map[string]string
			if json.Unmarshal([]byte(raw), &got) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("unexpected job: %s", raw)
			}
		})
	}
}

func TestAliyunpanDownloadFailures(t *testing.T) {
	for _, tc := range []struct {
		name          string
		calls, status int
		body, code    string
	}{
		{"auth", 1, 401, "test-token", "auth_failed"},
		{"local root", 1, 403, "test-token", "permission_denied"},
		{"missing", 1, 404, "", "not_found"},
		{"no account", 1, 200, `{"code":1001}`, "not_logged_in"},
		{"gateway", 1, 502, "test-token", "write_unconfirmed"},
		{"invalid response", 1, 200, "test-token", "write_unconfirmed"},
		{"missing id", 1, 200, `{"code":0,"data":{}}`, "write_unconfirmed"},
		{"invalid id", 1, 200, `{"code":0,"data":{"id":"../other"}}`, "write_unconfirmed"},
		{"read failed", 2, 404, "", "write_unconfirmed"},
		{"other job", 2, 200, `{"code":0,"data":{"id":"other","type":"download","saveTo":"` + serverDownloadDir + `","state":"running"}}`, "write_unconfirmed"},
		{"other path", 2, 200, `{"code":0,"data":{"id":"abc","type":"download","saveTo":"/tmp","state":"running"}}`, "write_unconfirmed"},
		{"failed", 2, 200, `{"code":0,"data":{"id":"abc","type":"download","saveTo":"` + serverDownloadDir + `","state":"failed"}}`, "download_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", tc.calls, func(i int, w http.ResponseWriter, r *http.Request) {
				if i == 0 && tc.calls == 2 {
					fmt.Fprint(w, `{"code":0,"data":{"id":"abc"}}`)
					return
				}
				if i == 1 && r.Method != "GET" {
					t.Errorf("unexpected resubmission: %s", r.Method)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			msg := expectAliyunpanFailure(t, "file", tc.code, "--download", "/电影")
			if tc.calls == 2 && !strings.Contains(msg, "abc") {
				t.Errorf("missing job ID: %s", msg)
			}
		})
	}
}

func TestAliyunpanDownloadDoesNotExpandMissingPath(t *testing.T) {
	expectServiceRequests(t, "aliyunpan", 1, func(_ int, w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/files/info" || r.URL.Query().Get("path") != "/电影/*.mp4" {
			t.Errorf("expected exact file lookup, got %s %s", r.Method, r.RequestURI)
		}
		w.WriteHeader(404)
	})
	expectAliyunpanFailure(t, "file", "not_found", "--download", "/电影/*.mp4")
}
