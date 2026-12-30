package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	deleteFile  = `{"fileId":"f1","fileName":"A & #?.mp4","path":"/电影/A & #?.mp4","isFolder":false}`
	deleteDir   = `{"fileId":"f2","fileName":"旧目录 ","path":"/电影/旧目录 ","isFolder":true}`
	trashedFile = `{"path":"/电影/A & #?.mp4","fileId":"f1","success":true}`
	trashedDir  = `{"path":"/电影/旧目录 ","fileId":"f2","success":true}`
)

func deleteAck(items string) string {
	return `{"code":0,"data":{"items":[` + items + `]}}`
}

func expectDeleteRequest(t *testing.T, r *http.Request, paths ...any) {
	t.Helper()
	var got map[string]any
	want := map[string]any{"driveId": "d1", "paths": paths}
	if r.Method != "POST" || r.RequestURI != "/api/files/delete" || r.Header.Get("Content-Type") != "application/json" ||
		json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected delete request %s %s %v", r.Method, r.RequestURI, got)
	}
}

func TestAliyunpanDelete(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		dryRun      bool
		calls       int
	}{
		{"preview", "pending", true, 2},
		{"trash", "trashed", false, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", tc.calls, func(i int, w http.ResponseWriter, r *http.Request) {
				switch i {
				case 0:
					expectParentList(t, r, "/电影", "", "")
					fmt.Fprint(w, fileListPage(deleteDir, "next+"))
				case 1:
					expectParentList(t, r, "/电影", "d1", "next+")
					fmt.Fprint(w, fileListPage(deleteFile, ""))
				case 2:
					expectDeleteRequest(t, r, "/电影/A & #?.mp4", "/电影/旧目录 ")
					fmt.Fprint(w, deleteAck(trashedFile+","+trashedDir))
				case 3:
					expectParentList(t, r, "/电影", "d1", "")
					fmt.Fprint(w, fileListPage("", ""))
				}
			})
			args := []string{"aliyunpan", "file", "--delete", "/电影/A & #?.mp4", "--delete", "/电影/旧目录 /"}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			raw := invoke(t, 0, args...)
			var got struct {
				Action  string
				DryRun  bool `json:"dry_run"`
				Changed bool
				Removed int
				Items   []struct {
					Path, State string
					ID          string `json:"file_id"`
					Folder      bool   `json:"is_folder"`
				}
			}
			if json.Unmarshal([]byte(raw), &got) != nil || got.Action != "delete" || got.DryRun != tc.dryRun || got.Changed == tc.dryRun ||
				(tc.dryRun && got.Removed != 0) || (!tc.dryRun && got.Removed != 2) || len(got.Items) != 2 ||
				got.Items[0].Path != args[3] || got.Items[0].Folder || got.Items[0].ID != "f1" || got.Items[0].State != tc.state ||
				got.Items[1].Path != "/电影/旧目录 " || !got.Items[1].Folder || got.Items[1].ID != "f2" || got.Items[1].State != tc.state {
				t.Fatalf("unexpected delete result: %s", raw)
			}
		})
	}
}

func TestAliyunpanDeletePreflight(t *testing.T) {
	for _, tc := range []struct{ name, before, code string }{
		{"missing item", fileListPage(deleteFile, ""), "not_found"},
		{"duplicate path", fileListPage(deleteFile+","+deleteFile, ""), "invalid_response"},
		{"missing drive", strings.Replace(fileListPage(deleteFile, ""), "d1", "", 1), "invalid_response"},
		{"wrong directory", strings.Replace(fileListPage(deleteFile, ""), "/电影", "/other", 1), "invalid_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", 1, func(_ int, w http.ResponseWriter, r *http.Request) {
				expectParentList(t, r, "/电影", "", "")
				fmt.Fprint(w, tc.before)
			})
			expectAliyunpanFailure(t, "file", tc.code, "--delete", "/电影/A & #?.mp4", "--delete", "/电影/旧目录 ")
		})
	}
}

func TestAliyunpanDeletePartialFailure(t *testing.T) {
	expectServiceRequests(t, "aliyunpan", 4, func(i int, w http.ResponseWriter, r *http.Request) {
		switch i {
		case 0:
			expectParentList(t, r, "/电影", "", "")
			fmt.Fprint(w, fileListPage(deleteFile, ""))
		case 1:
			expectParentList(t, r, "/", "d1", "")
			fmt.Fprint(w, `{"code":0,"data":{"target":{"driveId":"d1","isFolder":true},"files":[{"fileId":"f3","path":"/b","fileName":"b","isFolder":false}]}}`)
		case 2:
			expectDeleteRequest(t, r, "/电影/A & #?.mp4", "/b")
			fmt.Fprint(w, deleteAck(trashedFile+`,{"path":"/b","success":false,"reason":"test-token"}`))
		case 3:
			expectParentList(t, r, "/电影", "d1", "")
			fmt.Fprint(w, fileListPage("", ""))
		}
	})
	var out, errOut bytes.Buffer
	exit := execute([]string{"aliyunpan", "file", "--delete", "/电影/A & #?.mp4", "--delete", "/b"}, strings.NewReader(""), &out, &errOut)
	var got struct {
		Code, Error string
		Items       []struct{ Path, State, Reason string }
	}
	if exit != 1 || out.Len() != 0 || strings.Contains(errOut.String(), "test-token") || json.Unmarshal(errOut.Bytes(), &got) != nil ||
		got.Code != "delete_failed" || got.Error == "" || len(got.Items) != 2 || got.Items[0].State != "trashed" ||
		got.Items[1].State != "failed" || got.Items[1].Path != "/b" || got.Items[1].Reason == "" {
		t.Fatalf("unexpected partial failure: %d %s %s", exit, out.String(), errOut.String())
	}
}

func TestAliyunpanDeleteFailures(t *testing.T) {
	ok := deleteAck(trashedFile)
	for _, tc := range []struct {
		name, code string
		responses  []string
	}{
		{"auth", "auth_failed", []string{`{"code":401}`}},
		{"failed", "delete_failed", []string{deleteAck(`{"path":"/电影/A & #?.mp4","success":false}`)}},
		{"missing items", "write_unconfirmed", []string{deleteAck("")}},
		{"missing success", "write_unconfirmed", []string{deleteAck(`{"path":"/电影/A & #?.mp4"}`)}},
		{"wrong ID", "write_unconfirmed", []string{strings.Replace(ok, "f1", "f2", 1)}},
		{"wrong path", "write_unconfirmed", []string{deleteAck(trashedDir)}},
		{"unexpected response", "write_unconfirmed", []string{"test-token"}},
		{"unavailable", "write_unconfirmed", []string{ok, `{"code":1002}`}},
		{"other drive", "write_unconfirmed", []string{ok, strings.Replace(fileListPage("", ""), "d1", "d2", 1)}},
		{"same path", "write_unconfirmed", []string{ok, fileListPage(strings.Replace(deleteFile, "f1", "other", 1), "")}},
		{"renamed", "write_unconfirmed", []string{ok, fileListPage(strings.ReplaceAll(deleteFile, "A & #?.mp4", "new"), "")}},
		{"still on next page", "write_unconfirmed", []string{ok, fileListPage(deleteDir, "more"), fileListPage(deleteFile, "")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", 1+len(tc.responses), func(i int, w http.ResponseWriter, r *http.Request) {
				switch i {
				case 0:
					expectParentList(t, r, "/电影", "", "")
					fmt.Fprint(w, fileListPage(deleteFile, ""))
					return
				case 1:
					expectDeleteRequest(t, r, "/电影/A & #?.mp4")
				case 2:
					expectParentList(t, r, "/电影", "d1", "")
				case 3:
					expectParentList(t, r, "/电影", "d1", "more")
				}
				fmt.Fprint(w, tc.responses[i-1])
			})
			msg := expectAliyunpanFailure(t, "file", tc.code, "--delete", "/电影/A & #?.mp4")
			if strings.Contains(msg, "传输任务") {
				t.Errorf("wrong error message: %s", msg)
			}
		})
	}
}
