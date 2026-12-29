package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

const (
	groupInput = `{"name":"香港 HK","type":"select","filter_rule":"香港|HK","sort_num":3,"default_rule_sort_num":70}`
	groupOn    = `{"id":7,"name":"香港 HK","type":"select","config":"","filter_rule":"香港|HK","sort_num":3,"default_rule_sort_num":70,"status":1}`
	groupOff   = `{"id":7,"name":"香港 HK","type":"select","config":"","filter_rule":"香港|HK","sort_num":3,"default_rule_sort_num":70,"status":0}`
	groupOther = `{"id":8,"name":"其他","type":"fallback","config":null,"filter_rule":null,"sort_num":null,"default_rule_sort_num":2000,"status":1}`
)

func groups(rows ...string) apiStep {
	return apiStep{"listProxyGroup", "{}", "[" + strings.Join(rows, ",") + "]"}
}

func TestGroupRead(t *testing.T) {
	const extra = `{"id":10,"name":"HK 2","extra":true}`
	all := groups(groupOther, groupOff, extra)
	expectRequests(t, all, all, all, all)
	if got := invoke(t, 0, "driller", "group", "--list"); got != all.response {
		t.Fatal(got)
	}
	for keyword, expected := range map[string]string{
		" hk ": groups(groupOff, extra).response, "香港": groups(groupOff).response, "fallback": "[]",
	} {
		if got := invoke(t, 0, "driller", "group", "--search", keyword); got != expected {
			t.Fatalf("search %q returned %s", keyword, got)
		}
	}
}

func TestGroupWrites(t *testing.T) {
	const (
		added   = `{"id":9,"name":"测速","type":"url-test","config":"{\"interval\":60}","filter_rule":"","sort_num":null,"default_rule_sort_num":2000,"status":1}`
		ordered = `{"id":7,"name":"香港 HK","type":"select","config":"","filter_rule":"香港|HK","sort_num":0,"default_rule_sort_num":0,"status":0}`
		reset   = `{"id":7,"name":"香港 HK","type":"select","config":"","filter_rule":"","sort_num":null,"default_rule_sort_num":2000,"status":1}`
	)
	renamed := strings.Replace(groupOff, "香港 HK", "新组", 1)
	blankOrder := strings.Replace(groupOn, `"sort_num":3`, `"sort_num":""`, 1)
	for _, tc := range []struct {
		action, input, before, after string
		write                        apiStep
	}{
		{"add", `{"name":"测速","type":"url-test","config":{"interval":60}}`, "", added,
			apiStep{"saveProxyGroup", `{"name":"测速","type":"url-test","config":"{\"interval\":60}","filter_rule":"","sort_num":null}`, "{}"}},
		{"add", groupInput, "", groupOn,
			apiStep{"saveProxyGroup", `{"name":"香港 HK","type":"select","config":"","filter_rule":"香港|HK","sort_num":3,"default_rule_sort_num":70}`, "{}"}},
		{"update", `{"id":7,"name":"新组"}`, groupOff, renamed,
			apiStep{"saveProxyGroup", `{"id":7,"name":"新组","type":"select","config":"","filter_rule":"香港|HK","sort_num":3}`, "{}"}},
		{"update", `{"id":7,"type":"fallback"}`, blankOrder, strings.Replace(blankOrder, "select", "fallback", 1),
			apiStep{"saveProxyGroup", `{"id":7,"name":"香港 HK","type":"fallback","config":"","filter_rule":"香港|HK","sort_num":""}`, "{}"}},
		{"update", `{"id":7,"sort_num":0,"default_rule_sort_num":0}`, groupOff, ordered,
			apiStep{"saveProxyGroup", `{"id":7,"name":"香港 HK","type":"select","config":"","filter_rule":"香港|HK","sort_num":0,"default_rule_sort_num":0}`, "{}"}},
		{"update", `{"id":7,"filter_rule":"","sort_num":null,"default_rule_sort_num":null}`, groupOn, reset,
			apiStep{"saveProxyGroup", `{"id":7,"name":"香港 HK","type":"select","config":"","filter_rule":"","sort_num":null,"default_rule_sort_num":null}`, "{}"}},
		{"disable", "7", groupOn, groupOff, apiStep{"updateProxyGroupStatus", `{"id":7,"status":0}`, "{}"}},
		{"enable", "7", groupOff, groupOn, apiStep{"updateProxyGroupStatus", `{"id":7,"status":1}`, "{}"}},
		{"delete", "7", groupOn, "", apiStep{"deleteProxyGroup", `{"id":7}`, "{}"}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			before, after := groups(groupOther), groups(groupOther)
			if tc.before != "" {
				before = groups(groupOther, tc.before)
			} else {
				tc.before = "null"
			}
			if tc.after != "" {
				after = groups(tc.after, groupOther)
			} else {
				tc.after = "null"
			}
			expectRequests(t, before, before, tc.write, after)
			args := []string{"driller", "group", "--" + tc.action, tc.input}
			preview := invoke(t, 0, append(args, "--dry-run")...)
			if !strings.Contains(preview, `"dry_run":true,"changed":false`) {
				t.Fatal(preview)
			}
			got := invoke(t, 0, args...)
			want := fmt.Sprintf(`{"action":%q,"dry_run":false,"changed":true,"before":%s,"after":%s}`, tc.action, tc.before, tc.after)
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		})
	}
}

func TestGroupStdin(t *testing.T) {
	expectRequests(t, groups(groupOn))
	var out, errOut bytes.Buffer
	data := `{"id":7,"type":"load-balance","config":"{\"strategy\":\"round-robin\"}","filter_rule":"^(?!.*测试).*HK"}`
	code := execute([]string{"driller", "group", "--update", "-", "--dry-run"}, strings.NewReader(data), &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), `"type":"load-balance","config":"{\"strategy\":\"round-robin\"}","filter_rule":"^(?!.*测试).*HK","sort_num":3`) {
		t.Fatalf("stdout=%s stderr=%s", out.String(), errOut.String())
	}
}

func TestGroupNoOpAndErrors(t *testing.T) {
	for _, tc := range []struct {
		action, input, code string
		steps               []apiStep
	}{
		{"add", groupInput, "", []apiStep{groups(groupOn)}},
		{"enable", "7", "", []apiStep{groups(groupOn)}},
		{"disable", "7", "", []apiStep{groups(groupOff)}},
		{"update", `{"id":7,"sort_num":3}`, "", []apiStep{groups(groupOn)}},
		{"update", `{"id":8,"default_rule_sort_num":null}`, "", []apiStep{
			groups(groupOther),
			{"saveProxyGroup", `{"id":8,"name":"其他","type":"fallback","config":null,"filter_rule":null,"sort_num":null,"default_rule_sort_num":null}`, "{}"},
			groups(groupOther),
		}},
		{"add", groupInput, "conflict", []apiStep{groups(groupOff)}},
		{"update", `{"id":7,"name":"其他"}`, "conflict", []apiStep{groups(groupOn, groupOther)}},
		{"delete", "7", "not_found", []apiStep{groups(groupOther)}},
		{"disable", "7", "write_unconfirmed", []apiStep{groups(groupOn), {"updateProxyGroupStatus", `{"id":7,"status":0}`, "{}"}, groups(groupOn)}},
		{"delete", "7", "auth_failed", []apiStep{groups(groupOn), {"deleteProxyGroup", `{"id":7}`, `{"error":302}`}}},
		{"search", "HK", "invalid_response", []apiStep{{"listProxyGroup", "{}", "null"}}},
	} {
		t.Run(tc.action+tc.code, func(t *testing.T) {
			expectRequests(t, tc.steps...)
			var out, errOut bytes.Buffer
			code := execute([]string{"driller", "group", "--" + tc.action, tc.input}, strings.NewReader(""), &out, &errOut)
			if tc.code == "" {
				if code != 0 || !strings.Contains(out.String(), `"changed":false`) {
					t.Fatalf("unexpected result %s %s", out.String(), errOut.String())
				}
			} else if code != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), `"code":"`+tc.code+`"`) {
				t.Fatalf("unexpected failure %s %s", out.String(), errOut.String())
			}
		})
	}
}

func TestGroupValidation(t *testing.T) {
	path := configPath(t)
	for _, args := range [][]string{{"--help"}, {"driller", "--help"}, {"driller", "group", "--help"}} {
		if !strings.Contains(invoke(t, 0, args...), "gearbox driller group") {
			t.Fatalf("missing group usage: %v", args)
		}
	}
	for _, args := range [][]string{
		{"--list", "extra"}, {"--list", "--search", "x"}, {"--list", "--dry-run"}, {"--list", "--list"}, {"--search", " "}, {"--enable", "0"},
		{"--add", `{"name":"组"}`}, {"--add", `{"type":"select"}`}, {"--add", `{"name":" ","type":"select"}`},
		{"--add", `{"name":"x","type":"bad"}`}, {"--add", `{"id":1,"name":"x","type":"select"}`},
		{"--update", `{"id":1}`}, {"--update", `{"id":1,"id":2,"name":"bad"}`}, {"--update", `{"id":1,"status":1}`},
		{"--update", `{"id":1,"config":[] }`}, {"--update", `{"id":1,"config":"{"}`}, {"--update", `{"id":1,"filter_rule":"["}`},
		{"--update", `{"id":1,"sort_num":1.5}`}, {"--update", `{"id":1,"default_rule_sort_num":9007199254740992}`},
		{"--update", `{"id":1,"strategy":"DIRECT"}`},
	} {
		invoke(t, 1, append([]string{"driller", "group"}, args...)...)
	}
	invoke(t, 1, "driller", "rule", "--list")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid input initialized Driller configuration")
	}
}
