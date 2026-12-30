package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestAliyunpanTaskArguments(t *testing.T) {
	path := configPath(t)
	for _, args := range [][]string{{"--help"}, {"aliyunpan", "--help"}, {"aliyunpan", "task", "-h"}} {
		help := invoke(t, 0, args...)
		if !strings.Contains(help, "gearbox aliyunpan task --list") || !strings.Contains(help, "task --clear") {
			t.Fatalf("missing task usage: %s", help)
		}
	}
	for _, args := range [][]string{
		{}, {"--list", "--clear"}, {"--clear", "--clear"}, {"--list", "--list"},
		{"--list", "--dry-run"}, {"--dry-run"}, {"--clear", "--dry-run=false"},
		{"--clear=false"}, {"--clear", "extra"}, {"--clear", "--path", "/"},
	} {
		expectAliyunpanFailure(t, "task", "invalid_argument", args...)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("help or invalid arguments initialized configuration")
	}
}

const (
	activeJobs = `{"id":"r","type":"download","title":"电影","state":"running","saveTo":"/data/folder","createdAt":1767330000000,"filesTotal":4,"filesDone":2,"filesFailed":1,"bytesTotal":8589934592,"bytesDone":4294967296,"speed":1024,"message":"test-token"},
		{"id":"q","type":"upload","state":"queued"},
		{"id":"p","type":"download","state":"paused"}`
	endedJobs = `{"id":"d","type":"download","title":"说明.txt","state":"completed"},
		{"id":"u","type":"upload","title":"报告","state":"failed"},
		{"id":"c","type":"download","title":"图片","state":"canceled"}`
)

func jobList(items string) string {
	return `{"code":0,"data":{"jobs":[` + items + `]}}`
}

func TestAliyunpanTaskList(t *testing.T) {
	expectServiceRequests(t, "aliyunpan", 2, func(i int, w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/api/transfer/jobs?type=download" {
			t.Errorf("unexpected request %s %s", r.Method, r.RequestURI)
		}
		if i == 0 {
			fmt.Fprint(w, jobList(activeJobs))
		} else {
			fmt.Fprint(w, jobList(""))
		}
	})
	raw := invoke(t, 0, "aliyunpan", "task", "--list")
	want := `[
		{"index":1,"job_id":"r","title":"电影","state":"running","save_to":"/data/folder","created_at":1767330000000,
		 "files_total":4,"files_done":2,"files_failed":1,"bytes_total":8589934592,"bytes_done":4294967296,"speed":1024},
		{"index":2,"job_id":"p","title":"","state":"paused","save_to":"","created_at":0,
		 "files_total":0,"files_done":0,"files_failed":0,"bytes_total":0,"bytes_done":0,"speed":0}
	]`
	var got, expected any
	if json.Unmarshal([]byte(raw), &got) != nil || json.Unmarshal([]byte(want), &expected) != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("unexpected task list: %s", raw)
	}
	if raw := invoke(t, 0, "aliyunpan", "task", "--list"); raw != "[]" {
		t.Fatalf("expected empty list, got %s", raw)
	}
}

func expectClearRequests(t *testing.T, responses ...string) {
	t.Helper()
	expectServiceRequests(t, "aliyunpan", len(responses), func(i int, w http.ResponseWriter, r *http.Request) {
		if i == 1 {
			body, err := io.ReadAll(r.Body)
			if r.Method != "POST" || r.RequestURI != "/api/transfer/clear" || r.Header.Get("Content-Type") != "application/json" || err != nil || string(body) != "{}" {
				t.Errorf("unexpected clear request %s %s %s", r.Method, r.RequestURI, body)
			}
		} else if r.Method != "GET" || r.RequestURI != "/api/transfer/jobs" {
			t.Errorf("expected unfiltered job list, got %s %s", r.Method, r.RequestURI)
		}
		fmt.Fprint(w, responses[i])
	})
}

func TestAliyunpanTaskClear(t *testing.T) {
	all := jobList(activeJobs + "," + endedJobs)
	t.Run("preview", func(t *testing.T) {
		expectClearRequests(t, all)
		raw := invoke(t, 0, "aliyunpan", "task", "--clear", "--dry-run")
		var result struct {
			DryRun     bool `json:"dry_run"`
			Changed    bool
			Removed    int
			Candidates []struct {
				ID                 string `json:"job_id"`
				Type, Title, State string
			}
		}
		if json.Unmarshal([]byte(raw), &result) != nil || !result.DryRun || result.Changed || result.Removed != 0 || len(result.Candidates) != 3 {
			t.Fatalf("unexpected preview: %s", raw)
		}
		for i, id := range []string{"d", "u", "c"} {
			if result.Candidates[i].ID != id || result.Candidates[i].Title == "" {
				t.Fatalf("wrong preview: %s", raw)
			}
		}
		if result.Candidates[1].Type != "upload" || result.Candidates[1].State != "failed" {
			t.Fatalf("missing failed upload: %s", raw)
		}
	})
	t.Run("retains active jobs", func(t *testing.T) {
		expectClearRequests(t, all, `{"code":0,"data":{"removed":3}}`, jobList(activeJobs))
		if raw := invoke(t, 0, "aliyunpan", "task", "--clear"); raw != `{"action":"clear","changed":true,"dry_run":false,"removed":3}` {
			t.Fatalf("unexpected result: %s", raw)
		}
	})
	t.Run("no finished jobs", func(t *testing.T) {
		expectClearRequests(t, jobList(activeJobs))
		if raw := invoke(t, 0, "aliyunpan", "task", "--clear"); raw != `{"action":"clear","changed":false,"dry_run":false,"removed":0}` {
			t.Fatalf("unexpected result: %s", raw)
		}
	})
	t.Run("newly finished during clear", func(t *testing.T) {
		expectClearRequests(t, all, `{"code":0,"data":{"removed":4}}`, jobList(`{"id":"p","type":"download","state":"completed"}`))
		if raw := invoke(t, 0, "aliyunpan", "task", "--clear"); !strings.Contains(raw, `"removed":4`) {
			t.Fatalf("did not use server count: %s", raw)
		}
	})
}

func TestAliyunpanTaskClearFailures(t *testing.T) {
	before := jobList(endedJobs)
	ack := `{"code":0,"data":{"removed":3}}`
	for _, tc := range []struct {
		name, code string
		responses  []string
	}{
		{"invalid list", "invalid_response", []string{`{"code":0,"data":{"jobs":null}}`}},
		{"invalid job", "invalid_response", []string{jobList("null")}},
		{"auth", "auth_failed", []string{before, `{"code":401}`}},
		{"invalid count", "write_unconfirmed", []string{before, `{"code":0,"data":{}}`}},
		{"invalid response", "write_unconfirmed", []string{before, "test-token"}},
		{"read failed", "write_unconfirmed", []string{before, ack, "test-token"}},
		{"record remains", "write_unconfirmed", []string{before, ack, jobList(`{"id":"u","type":"upload","state":"failed"}`)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectClearRequests(t, tc.responses...)
			expectAliyunpanFailure(t, "task", tc.code, "--clear")
		})
	}
}
