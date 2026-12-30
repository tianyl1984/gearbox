package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func renameEntry(name string, folder bool) string {
	return fmt.Sprintf(`{"fileId":"f1","fileName":%q,"path":%q,"isFolder":%t}`, name, "/电影/"+name, folder)
}

func expectRenameRequest(t *testing.T, r *http.Request, source, newName string) {
	t.Helper()
	var got map[string]string
	want := map[string]string{"driveId": "d1", "path": source, "newName": newName}
	if r.Method != "POST" || r.RequestURI != "/api/files/rename" || r.Header.Get("Content-Type") != "application/json" ||
		json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected rename request %s %s %v", r.Method, r.RequestURI, got)
	}
}

func TestAliyunpanRename(t *testing.T) {
	for _, tc := range []struct {
		name, oldName, newName  string
		folder, dryRun, changed bool
	}{
		{"preview", "2026.mp4", "按用户指定的名称.mp4", false, true, false},
		{"unchanged", "原名.mp4", "原名.mp4", false, false, false},
		{"file", "旧版.mp4", "  新版 & #+.mp4  ", false, false, true},
		{"folder", "旧目录 ", "-归档目录", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "/电影/" + tc.oldName
			newName := strings.TrimSpace(tc.newName)
			dest := "/电影/" + newName
			calls := 2
			if tc.changed {
				calls += 2
			}
			expectServiceRequests(t, "aliyunpan", calls, func(i int, w http.ResponseWriter, r *http.Request) {
				switch i {
				case 0:
					expectParentList(t, r, "/电影", "", "")
					fmt.Fprint(w, fileListPage("", "next"))
				case 1:
					expectParentList(t, r, "/电影", "d1", "next")
					fmt.Fprint(w, fileListPage(renameEntry(tc.oldName, tc.folder), ""))
				case 2:
					expectRenameRequest(t, r, source, newName)
					fmt.Fprintf(w, `{"code":0,"data":{"fileId":"f1","path":%q}}`, dest)
				case 3:
					expectParentList(t, r, "/电影", "d1", "")
					fmt.Fprint(w, fileListPage(renameEntry(newName, tc.folder), ""))
				}
			})
			args := []string{"aliyunpan", "file", "--rename", source}
			if strings.HasPrefix(tc.newName, "-") {
				args = append(args, "--new-name="+tc.newName)
			} else {
				args = append(args, "--new-name", tc.newName)
			}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			raw := invoke(t, 0, args...)
			var got map[string]any
			want := map[string]any{
				"action": "rename", "dry_run": tc.dryRun, "changed": tc.changed,
				"file_id": "f1", "is_folder": tc.folder,
				"old_path": source, "new_path": dest, "old_name": tc.oldName, "new_name": newName,
			}
			if json.Unmarshal([]byte(raw), &got) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("unexpected rename result: %s", raw)
			}
		})
	}
}

func TestAliyunpanRenameFailures(t *testing.T) {
	old := renameEntry("a", false)
	newEntry := renameEntry("b", false)
	before := fileListPage(old, "")
	after := fileListPage(newEntry, "")
	other := strings.Replace(newEntry, "f1", "f2", 1)
	ack := `{"code":0,"data":{"fileId":"f1","path":"/电影/b"}}`
	for _, tc := range []struct {
		name, code string
		responses  []string
	}{
		{"missing", "not_found", []string{fileListPage("", "")}},
		{"conflict", "conflict", []string{fileListPage(old+","+other, "")}},
		{"ambiguous", "invalid_response", []string{fileListPage(old+","+old, "")}},
		{"no drive", "invalid_response", []string{strings.Replace(before, "d1", "", 1)}},
		{"auth", "auth_failed", []string{before, `{"code":401}`}},
		{"upstream", "api_error", []string{before, `{"code":1002,"message":"test-token"}`}},
		{"malformed response", "write_unconfirmed", []string{before, "test-token"}},
		{"wrong response ID", "write_unconfirmed", []string{before, strings.Replace(ack, "f1", "f2", 1), after}},
		{"wrong response path", "write_unconfirmed", []string{before, strings.Replace(ack, "/电影/b", "/b", 1), after}},
		{"read failed", "write_unconfirmed", []string{before, ack, `{"code":1002}`}},
		{"old path remains", "write_unconfirmed", []string{before, ack, fileListPage(old+","+newEntry, "")}},
		{"missing new path", "write_unconfirmed", []string{before, ack, fileListPage("", "")}},
		{"wrong file", "write_unconfirmed", []string{before, ack, fileListPage(other, "")}},
		{"wrong type", "write_unconfirmed", []string{before, ack, fileListPage(renameEntry("b", true), "")}},
		{"wrong drive", "write_unconfirmed", []string{before, ack, strings.Replace(after, "d1", "d2", 1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectServiceRequests(t, "aliyunpan", len(tc.responses), func(i int, w http.ResponseWriter, r *http.Request) {
				switch i {
				case 0:
					expectParentList(t, r, "/电影", "", "")
				case 1:
					expectRenameRequest(t, r, "/电影/a", "b")
				case 2:
					expectParentList(t, r, "/电影", "d1", "")
				}
				fmt.Fprint(w, tc.responses[i])
			})
			expectAliyunpanFailure(t, "file", tc.code, "--rename", "/电影/a", "--new-name", "b")
		})
	}
}
