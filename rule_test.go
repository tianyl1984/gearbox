package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

type apiStep struct{ method, body, response string }

// Match the entire sequence, including reads, to catch accidental writes on preview or retry.
func expectRequests(t *testing.T, steps ...apiStep) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(calls.Add(1)) - 1
		if i >= len(steps) {
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(500)
			return
		}
		step := steps[i]
		if r.Method != "POST" || r.RequestURI != "/api/"+step.method || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request to %s, expected POST /api/%s with Bearer token", r.RequestURI, step.method)
		}
		var got, want any
		if json.NewDecoder(r.Body).Decode(&got) != nil || json.Unmarshal([]byte(step.body), &want) != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s body = %v, want %s", step.method, got, step.body)
		}
		fmt.Fprint(w, step.response)
	}))
	t.Cleanup(func() {
		server.Close()
		if n := int(calls.Load()); n != len(steps) {
			t.Errorf("got %d requests, want %d", n, len(steps))
		}
	})
	writeConfig(t, configPath(t), fmt.Sprintf(`{"driller":{"host":"%s","token":"test-token"}}`, server.URL))
}

const (
	addJSON = `{"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT"}`
	filter  = `{"matching_condition":"a.example"}`
	active  = `{"id":7,"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":"","sort_num":1,"status":1}`
	zero    = `{"id":7,"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":"","sort_num":0,"status":1}`
	off     = `{"id":7,"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":"","sort_num":1,"status":0}`
	other   = `{"id":8,"rule_type":"DOMAIN","matching_condition":"aa.example","strategy":"DIRECT","param":null,"sort_num":30,"status":0}`
	edited  = `{"id":8,"rule_type":"DOMAIN","matching_condition":"aa.example","strategy":"代理","param":null,"sort_num":0,"status":0}`
)

func list(filter string, rules ...string) apiStep {
	return apiStep{"listRule", filter, "[" + strings.Join(rules, ",") + "]"}
}

func TestRuleWrites(t *testing.T) {
	for _, tc := range []struct {
		action, input, before, after string
		steps                        []apiStep
	}{
		{"add", addJSON, "null", active, []apiStep{
			list(filter, other),
			{"saveRule", `{"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":""}`, "{}"},
			list(filter, active, other),
		}},
		{"add", `{"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","sort_num":0}`, "null", zero, []apiStep{
			list(filter),
			{"saveRule", `{"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":"","sort_num":0}`, "{}"},
			list(filter, zero),
		}},
		{"update", `{"id":7,"sort_num":0}`, active, zero, []apiStep{
			list("{}", active),
			{"saveRule", `{"id":7,"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":"","sort_num":0}`, "{}"},
			list(filter, zero),
		}},
		{"update", `{"id":8,"strategy":"代理"}`, other, edited, []apiStep{
			list("{}", active, other),
			{"saveRule", `{"id":8,"rule_type":"DOMAIN","matching_condition":"aa.example","strategy":"代理","param":null}`, "{}"},
			list(`{"matching_condition":"aa.example"}`, edited),
		}},
		{"disable", "7", active, off, []apiStep{
			list("{}", active), {"updateRuleStatus", `{"id":7,"status":0}`, "{}"}, list(filter, off),
		}},
		{"enable", "7", off, active, []apiStep{
			list("{}", off), {"updateRuleStatus", `{"id":7,"status":1}`, "{}"}, list(filter, active),
		}},
		{"delete", "7", active, "null", []apiStep{
			list("{}", other, active), {"deleteRule", `{"id":7}`, "{}"}, list("{}", other),
		}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			expectRequests(t, tc.steps...)
			out := invoke(t, 0, "driller", "rule", "--"+tc.action, tc.input)
			var result struct {
				Action        string
				Changed       bool
				DryRun        bool `json:"dry_run"`
				Before, After json.RawMessage
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil || !result.Changed || result.DryRun ||
				result.Action != tc.action || string(result.Before) != tc.before || string(result.After) != tc.after {
				t.Fatalf("unexpected result %s", out)
			}
		})
	}
}

func TestPreviewAndNoOp(t *testing.T) {
	for _, tc := range []struct {
		action, value string
		step          apiStep
		preview       bool
	}{
		{"add", addJSON, list(filter, active), false},
		{"update", `{"id":7,"strategy":"DIRECT"}`, list("{}", active), false},
		{"update", `{"id":7,"sort_num":0}`, list("{}", zero), false},
		{"enable", "7", list("{}", active), false},
		{"disable", "7", list("{}", off), false},
		{"add", addJSON, list(filter), true},
		{"update", `{"id":7,"strategy":"REJECT"}`, list("{}", active), true},
		{"delete", "7", list("{}", active), true},
		{"enable", "7", list("{}", off), true},
		{"disable", "7", list("{}", active), true},
	} {
		t.Run(tc.action, func(t *testing.T) {
			expectRequests(t, tc.step)
			args := []string{"driller", "rule", "--" + tc.action, tc.value}
			if tc.preview {
				args = append(args, "--dry-run")
			}
			out := invoke(t, 0, args...)
			if !strings.Contains(out, `"changed":false`) || !strings.Contains(out, fmt.Sprintf(`"dry_run":%t`, tc.preview)) {
				t.Fatal(out)
			}
			if tc.preview && (tc.action == "add" || tc.action == "update") {
				var result struct{ After map[string]json.RawMessage }
				if json.Unmarshal([]byte(out), &result) != nil || result.After == nil || result.After["sort_num"] != nil {
					t.Fatalf("preview must leave server-assigned order unset: %s", out)
				}
			}
		})
	}
}

func TestUpdateStdin(t *testing.T) {
	expectRequests(t, list("{}", other))
	var out, errOut bytes.Buffer
	stdin := strings.NewReader(`{"id":8,"matching_condition":"new.example","param":"","sort_num":25}`)
	code := execute([]string{"driller", "rule", "--update", "-", "--dry-run"}, stdin, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), `"matching_condition":"new.example","strategy":"DIRECT","param":"","sort_num":25`) {
		t.Fatalf("stdout=%s stderr=%s", out.String(), errOut.String())
	}
}

func TestWriteErrors(t *testing.T) {
	for _, tc := range []struct {
		action, value, code string
		steps               []apiStep
	}{
		{"delete", "7", "not_found", []apiStep{list("{}", other)}},
		{"add", addJSON, "conflict", []apiStep{list(filter, off)}},
		{"add", `{"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","sort_num":0}`, "conflict", []apiStep{list(filter, active)}},
		{"update", `{"id":7,"sort_num":0}`, "write_unconfirmed", []apiStep{
			list("{}", active),
			{"saveRule", `{"id":7,"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","param":"","sort_num":0}`, "{}"},
			list(filter, active),
		}},
		{"update", `{"id":8,"matching_condition":"a.example"}`, "conflict", []apiStep{list("{}", active, other)}},
		{"delete", "7", "auth_failed", []apiStep{list("{}", active), {"deleteRule", `{"id":7}`, `{"error":302}`}}},
		{"delete", "7", "write_unconfirmed", []apiStep{list("{}", active), {"deleteRule", `{"id":7}`, "bad"}}},
		{"delete", "7", "write_unconfirmed", []apiStep{list("{}", active), {"deleteRule", `{"id":7}`, "{}"}, list("{}", active)}},
		{"disable", "7", "write_unconfirmed", []apiStep{list("{}", active), {"updateRuleStatus", `{"id":7,"status":0}`, "{}"}, {"listRule", filter, `{"error":302}`}}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			expectRequests(t, tc.steps...)
			var out, errOut bytes.Buffer
			exit := execute([]string{"driller", "rule", "--" + tc.action, tc.value}, strings.NewReader(""), &out, &errOut)
			var failure struct{ Code, Error string }
			if exit != 1 || out.Len() > 0 || json.Unmarshal(errOut.Bytes(), &failure) != nil || failure.Error == "" || failure.Code != tc.code {
				t.Fatalf("exit=%d stdout=%s stderr=%s", exit, out.String(), errOut.String())
			}
		})
	}
}

func TestInvalidRuleInput(t *testing.T) {
	path := configPath(t)
	for _, args := range [][]string{
		{"--delete", "0"}, {"--enable", "-1"}, {"--disable", "9007199254740992"},
		{"--delete", "7", "--delete", "8"}, {"--disable", "7", "--enable", "7"}, {"--search", "a", "--dry-run"},
		{"--add", `{"id":7}`}, {"--add", `{"rule_type":"DOMAIN"}`}, {"--add", `{"rule_type":"INVALID"}`},
		{"--update", `{"id":1,"id":7,"strategy":"DIRECT"}`}, {"--update", `{"id":7,"status":0}`},
		{"--update", `{"id":7,"strategy":" "}`}, {"--update", `{"id":7,"param":null}`},
		{"--add", `{"rule_type":"DOMAIN","matching_condition":"a.example","strategy":"DIRECT","sort_num":1.5}`},
		{"--update", `{"id":7,"sort_num":9007199254740992}`}, {"--update", `{"id":7,"sort_num":"0"}`},
		{"--update", `{"id":7}`}, {"--update", `{"id":"7","strategy":"DIRECT"}`}, {"--update", `{"id":7,"param":""} {}`},
	} {
		invoke(t, 1, append([]string{"driller", "rule"}, args...)...)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid input reached configuration loading")
	}
}
