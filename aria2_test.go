package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	ariaGID      = "0123456789abcdef"
	ariaURL      = "https://example.org/示例.zip?signature=test-token&x=1"
	ariaActive   = `{"gid":"0123456789abcdef","status":"active","totalLength":"8589934592","completedLength":"4294967296","downloadSpeed":"1024","dir":"/data","files":[{"path":"/data/示例.zip","uris":[{"uri":"test-token"}]}]}`
	ariaComplete = `{"gid":"0123456789abcdef","status":"complete","files":[{"path":"/data/示例.zip"}]}`
	ariaOther    = `{"gid":"2222222222222222","status":"error","errorCode":"3","errorMessage":"test-token"},{"gid":"3333333333333333","status":"removed"}`
)

type rpcStep struct {
	method string
	params []any
	result string
}

var ariaKeys = []string{
	"gid", "status", "totalLength", "completedLength", "downloadSpeed", "dir",
	"files", "bittorrent", "seeder", "followedBy", "errorCode",
}

func expectRPC(t *testing.T, steps ...rpcStep) {
	t.Helper()
	expectRPCAt(t, "/proxy/jsonrpc", "test-token", steps...)
}

func expectRPCAt(t *testing.T, path, token string, steps ...rpcStep) {
	t.Helper()
	url := expectHTTPRequests(t, len(steps), func(i int, w http.ResponseWriter, r *http.Request) {
		step := steps[i]
		wantPath := path
		if wantPath == "" {
			wantPath = "/jsonrpc"
		}
		if r.Method != "POST" || r.RequestURI != wantPath || r.Header.Get("Authorization") != "" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected %s %s %v", r.Method, r.RequestURI, r.Header)
		}
		var body struct {
			Version    string `json:"jsonrpc"`
			ID, Method string
			Params     json.RawMessage
		}
		params := step.params
		if token != "" {
			params = append([]any{"token:" + token}, params...)
		}
		want, _ := json.Marshal(params)
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Version != "2.0" || body.ID == "" ||
			body.Method != "aria2."+step.method || !bytes.Equal(body.Params, want) {
			t.Errorf("request %d: %#v params %s, want %s %s", i, body, body.Params, step.method, want)
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":%s}`, body.ID, step.result)
	})
	writeConfig(t, configPath(t), fmt.Sprintf(`{"aria2":{"host":%q,"token":%q},"driller":false}`, url+path, token))
}

func expectAriaFailure(t *testing.T, code string, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	exit := execute(append([]string{"aria2"}, args...), strings.NewReader(""), &out, &errOut)
	var failure struct{ Code, Error string }
	if exit != 1 || out.Len() != 0 || json.Unmarshal(errOut.Bytes(), &failure) != nil ||
		failure.Code != code || failure.Error == "" || strings.Contains(errOut.String(), "test-token") {
		t.Fatalf("exit %d, stdout=%q, stderr=%q", exit, out.String(), errOut.String())
	}
	return failure.Error
}

func TestAria2Arguments(t *testing.T) {
	cfg := configPath(t)
	for _, args := range [][]string{{"--help"}, {"aria2"}, {"aria2", "-h"}, {"aria2", "--help"}} {
		help := invoke(t, 0, args...)
		for _, name := range []string{"add", "torrent", "list", "status", "clear"} {
			if !strings.Contains(help, "gearbox aria2 --"+name) {
				t.Fatalf("missing --%s in %s", name, help)
			}
		}
	}
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.torrent")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"task", "--list"}, {"--list", "--clear"}, {"--list", "--list"}, {"--clear", "--clear"},
		{"--clear=false"}, {"--clear", "--dry-run=false"}, {"--dry-run", "--clear", "--dry-run"},
		{"--list", "extra"}, {"--list", "--dry-run"}, {"--dry-run"}, {"--unknown"},
		{"--add"}, {"--add", " "}, {"--add", "https://"}, {"--add", "file:///test"},
		{"--add", "magnet:?dn=test-token"}, {"--add", "https://example.org/\nX"},
		{"--add", ariaURL, "--torrent", empty}, {"--add", ariaURL, "--dry-run"},
		{"--clear", "--add", ariaURL}, {"--add", ariaURL, "--add", ariaURL},
		{"--torrent", dir}, {"--torrent", empty}, {"--torrent", filepath.Join(dir, "missing.torrent")},
		{"--status", "123"}, {"--status", "1234567890abcdef0"}, {"--status", "x123456789abcdef"},
	} {
		expectAriaFailure(t, "invalid_argument", args...)
	}
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatal("help and invalid arguments should not create config")
	}
}

func TestAria2Config(t *testing.T) {
	path := configPath(t)
	if msg := expectAriaFailure(t, "config_error", "--list"); !strings.Contains(msg, path) || !strings.Contains(msg, "aria2.host") {
		t.Fatal(msg)
	}
	data, err := os.ReadFile(path)
	var template map[string]struct{ Host, Token string }
	if err != nil || json.Unmarshal(data, &template) != nil || template["aria2"].Host != "https://xxx" || template["aria2"].Token != "" {
		t.Fatalf("invalid template %s, %v", data, err)
	}
	for _, cfg := range []string{
		string(data), `{"aliyunpan":{"host":"http://example.com","token":"test-token"}}`,
		`{"aria2":{"host":"ftp://example.com"}}`, `{"aria2":{"host":"http://test-token@example.com"}}`,
		`{"aria2":{"host":"http://example.com/?key=test-token"}}`,
	} {
		writeConfig(t, path, cfg)
		expectAriaFailure(t, "config_error", "--list")
		if data, err := os.ReadFile(path); err != nil || string(data) != cfg {
			t.Fatal("existing config was overwritten")
		}
	}
}

func TestAria2Add(t *testing.T) {
	for _, source := range []string{
		ariaURL, "http://example.org/archive", "ftp://example.org/file",
		"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=示例",
	} {
		t.Run(source, func(t *testing.T) {
			expectRPC(t, rpcStep{"addUri", []any{[]string{source}}, `"` + ariaGID + `"`},
				rpcStep{"tellStatus", []any{ariaGID, ariaKeys}, ariaActive})
			got := invoke(t, 0, "aria2", "--add", source)
			want := `{"gid":"0123456789abcdef","status":"active","name":"示例.zip","bytes_total":8589934592,"bytes_done":4294967296,"speed":1024,"save_to":"/data"}`
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		})
	}
	t.Run("local torrent without token", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "示例 1.torrent")
		data := []byte("d4:infod4:name3:abc6:pieces3:\x00\xff\x10ee")
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		expectRPCAt(t, "", "", rpcStep{"addTorrent", []any{base64.StdEncoding.EncodeToString(data)}, `"` + ariaGID + `"`},
			rpcStep{"tellStatus", []any{ariaGID, ariaKeys}, `{"gid":"0123456789abcdef","status":"waiting","bittorrent":{"info":{"name":"全集"},"announceList":[["test-token"]]},"files":[{"path":"第1集"}]}`})
		got := invoke(t, 0, "aria2", "--torrent", file)
		if !strings.Contains(got, `"name":"全集"`) || !strings.Contains(got, `"status":"waiting"`) || strings.Contains(got, "test-token") {
			t.Fatal(got)
		}
	})
}

func TestAria2Status(t *testing.T) {
	expectRPC(t, rpcStep{"tellStatus", []any{ariaGID, ariaKeys},
		`{"gid":"0123456789abcdef","status":"complete","followedBy":["1111111111111111"],"files":[{"path":"C:\\Downloads\\示例.zip"}]}`})
	got := invoke(t, 0, "aria2", "--status", strings.ToUpper(ariaGID))
	if !strings.Contains(got, `"followed_by":["1111111111111111"]`) || !strings.Contains(got, `"name":"示例.zip"`) {
		t.Fatal(got)
	}
}

func TestAria2List(t *testing.T) {
	waiting := make([]string, 100)
	for i := range waiting {
		waiting[i] = fmt.Sprintf(`{"gid":"%016x","status":"waiting"}`, i+1)
	}
	expectRPC(t,
		rpcStep{"tellActive", []any{ariaKeys}, "[" + ariaActive + `,{"gid":"ffffffffffffffff","status":"active","seeder":"true"}]`},
		rpcStep{"tellWaiting", []any{0, 100, ariaKeys}, "[" + strings.Join(waiting, ",") + "]"},
		rpcStep{"tellWaiting", []any{100, 100, ariaKeys}, `[{"gid":"1111111111111111","status":"paused"}]`},
		rpcStep{"tellStopped", []any{0, 100, ariaKeys}, "[" + ariaComplete + "," + ariaOther + "]"},
		rpcStep{"tellActive", []any{ariaKeys}, "[]"},
		rpcStep{"tellWaiting", []any{0, 100, ariaKeys}, "[]"},
		rpcStep{"tellStopped", []any{0, 100, ariaKeys}, "[]"},
	)
	raw := invoke(t, 0, "aria2", "--list")
	var got []struct {
		Index       int
		GID, Status string
		Seeder      bool
		ErrorCode   int `json:"error_code"`
	}
	if json.Unmarshal([]byte(raw), &got) != nil || len(got) != 105 || strings.Contains(raw, "test-token") ||
		got[0].GID != ariaGID || got[0].Status != "complete" || !got[1].Seeder ||
		got[102].Status != "paused" || got[103].ErrorCode != 3 || got[104].Status != "removed" {
		t.Fatal(raw)
	}
	for i, task := range got {
		if task.Index != i+1 {
			t.Errorf("wrong index %d at %d", task.Index, i)
		}
	}
	if raw := invoke(t, 0, "aria2", "--list"); raw != "[]" {
		t.Fatal(raw)
	}
}

func stoppedRPC(result string) rpcStep {
	return rpcStep{"tellStopped", []any{0, 100, []string{"gid", "status"}}, result}
}

func TestAria2Clear(t *testing.T) {
	const second = `{"gid":"4444444444444444","status":"complete"}`
	before := "[" + ariaComplete + "," + ariaOther + "," + second + "]"
	t.Run("preview", func(t *testing.T) {
		expectRPC(t, rpcStep{"tellStopped", []any{0, 100, []string{"gid", "status", "files", "bittorrent"}}, before})
		raw := invoke(t, 0, "aria2", "--clear", "--dry-run")
		want := `{"action":"clear","candidates":[{"gid":"0123456789abcdef","name":"示例.zip","status":"complete"},{"gid":"4444444444444444","name":"","status":"complete"}],"changed":false,"dry_run":true,"removed":0}`
		if raw != want {
			t.Fatal(raw)
		}
	})
	t.Run("keeps new completions and other records", func(t *testing.T) {
		expectRPC(t, stoppedRPC(before),
			rpcStep{"removeDownloadResult", []any{ariaGID}, `"OK"`},
			rpcStep{"removeDownloadResult", []any{"4444444444444444"}, `"OK"`},
			stoppedRPC("["+ariaOther+`,{"gid":"5555555555555555","status":"complete"}]`))
		if raw := invoke(t, 0, "aria2", "--clear"); raw != `{"action":"clear","changed":true,"dry_run":false,"removed":2}` {
			t.Fatal(raw)
		}
	})
	t.Run("no completed jobs", func(t *testing.T) {
		expectRPC(t, stoppedRPC("["+ariaOther+"]"))
		if raw := invoke(t, 0, "aria2", "--clear"); raw != `{"action":"clear","changed":false,"dry_run":false,"removed":0}` {
			t.Fatal(raw)
		}
	})
	t.Run("read all pages before removal", func(t *testing.T) {
		items := make([]string, 100)
		for i := range items {
			items[i] = fmt.Sprintf(`{"gid":"%016x","status":"removed"}`, i+1)
		}
		page := stoppedRPC("[" + strings.Join(items, ",") + "]")
		next := []any{100, 100, []string{"gid", "status"}}
		expectRPC(t, page, rpcStep{"tellStopped", next, "[" + ariaComplete + "]"},
			rpcStep{"removeDownloadResult", []any{ariaGID}, `"OK"`},
			page, rpcStep{"tellStopped", next, "[]"})
		if raw := invoke(t, 0, "aria2", "--clear"); !strings.Contains(raw, `"removed":1`) {
			t.Fatal(raw)
		}
	})
	t.Run("interrupted", func(t *testing.T) {
		expectRPC(t, stoppedRPC(before),
			rpcStep{"removeDownloadResult", []any{ariaGID}, `"OK"`},
			rpcStep{"removeDownloadResult", []any{"4444444444444444"}, `"unknown"`},
			stoppedRPC("["+second+"]"))
		if msg := expectAriaFailure(t, "write_unconfirmed", "--clear"); !strings.Contains(msg, "已确认清理 1") || !strings.Contains(msg, "4444444444444444") {
			t.Fatal(msg)
		}
	})
}

func TestAria2InvalidResults(t *testing.T) {
	add := rpcStep{"addUri", []any{[]string{ariaURL}}, `"` + ariaGID + `"`}
	addArgs := []string{"--add", ariaURL}
	status := func(s string) rpcStep { return rpcStep{"tellStatus", []any{ariaGID, ariaKeys}, s} }
	clear := []string{"--clear"}
	before := stoppedRPC("[" + ariaComplete + "]")
	remove := rpcStep{"removeDownloadResult", []any{ariaGID}, `"OK"`}
	for _, tc := range []struct {
		name, code string
		args       []string
		steps      []rpcStep
	}{
		{"bad gid", "write_unconfirmed", addArgs, []rpcStep{{add.method, add.params, `"test-token"`}}},
		{"readback mismatch", "write_unconfirmed", addArgs, []rpcStep{add, status(`{"gid":"2222222222222222","status":"active"}`)}},
		{"failed download", "download_failed", addArgs, []rpcStep{add, status(`{"gid":"0123456789abcdef","status":"error"}`)}},
		{"negative", "invalid_response", []string{"--status", ariaGID}, []rpcStep{status(`{"gid":"0123456789abcdef","status":"active","downloadSpeed":"-1"}`)}},
		{"null results", "invalid_response", clear, []rpcStep{stoppedRPC("null")}},
		{"no gid", "invalid_response", clear, []rpcStep{stoppedRPC("[" + ariaComplete + `,{"status":"complete"}]`)}},
		{"duplicate", "invalid_response", clear, []rpcStep{stoppedRPC("[" + ariaComplete + "," + ariaComplete + "]")}},
		{"not acknowledged", "write_unconfirmed", clear, []rpcStep{before, {remove.method, remove.params, `"other"`}}},
		{"record remains", "write_unconfirmed", clear, []rpcStep{before, remove, before}},
		{"verification fails", "write_unconfirmed", clear, []rpcStep{before, remove, stoppedRPC("null")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectRPC(t, tc.steps...)
			expectAriaFailure(t, tc.code, tc.args...)
		})
	}
}

func TestAria2RPCErrors(t *testing.T) {
	torrent := filepath.Join(t.TempDir(), "invalid.torrent")
	if err := os.WriteFile(torrent, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	query := []string{"--status", ariaGID}
	add := []string{"--add", ariaURL}
	for _, tc := range []struct {
		name       string
		args       []string
		status     int
		body, code string
	}{
		{"auth", query, 400, `{"jsonrpc":"2.0","id":"gearbox","error":{"code":1,"message":"Unauthorized"}}`, "auth_failed"},
		{"http auth", query, 401, "test-token", "auth_failed"},
		{"missing", query, 400, `{"jsonrpc":"2.0","id":"gearbox","error":{"code":1,"message":"GID 0123456789abcdef is not found"}}`, "not_found"},
		{"rpc", query, 200, `{"jsonrpc":"2.0","id":"gearbox","error":{"code":1,"message":"test-token"}}`, "api_error"},
		{"redirect", query, 307, "test-token", "api_error"},
		{"wrong id", query, 200, `{"jsonrpc":"2.0","id":"other","result":{}}`, "invalid_response"},
		{"invalid response", query, 200, "test-token", "invalid_response"},
		{"bad uri", add, 400, `{"jsonrpc":"2.0","id":"gearbox","error":{"code":1,"message":"No URI to download."}}`, "invalid_argument"},
		{"bad torrent", []string{"--torrent", torrent}, 400, `{"jsonrpc":"2.0","id":"gearbox","error":{"code":1,"message":"Bencode decoding failed"}}`, "invalid_argument"},
		{"gateway", add, 502, "test-token", "write_unconfirmed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := expectHTTPRequests(t, 1, func(_ int, w http.ResponseWriter, r *http.Request) {
				if tc.status == 307 {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			writeConfig(t, configPath(t), fmt.Sprintf(`{"aria2":{"host":%q,"token":"test-token"}}`, url))
			expectAriaFailure(t, tc.code, tc.args...)
		})
	}
}
