package driller

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/dlclark/regexp2"

	"gearbox/internal/cli"
)

var groupTypes = []string{"select", "url-test", "fallback", "load-balance"}

func groupHelp() any {
	return map[string]any{
		"usage": groupUsage,
		"operations": map[string]string{
			"--list":    "列出所有分组，包括已禁用的分组",
			"--search":  "按名称包含的关键词查询，忽略大小写",
			"--add":     "传入 name、type，可选 config、filter_rule、sort_num、default_rule_sort_num。默认启用",
			"--update":  "传入 id 和至少一个要修改的字段，未指定的字段保持原值",
			"--delete":  "按正整数 ID 删除一个分组",
			"--enable":  "按正整数 ID 启用一个分组",
			"--disable": "按正整数 ID 禁用一个分组",
		},
		"types":                 groupTypes,
		"config":                "JSON 对象或包含对象的 JSON 字符串，整体替换，返回值为字符串。传空字符串清空",
		"filter_rule":           "按节点名过滤的 JavaScript 正则表达式，传空字符串清空",
		"sort_num":              "分组排序号，可选整数，允许 0，null 清空",
		"default_rule_sort_num": "规则默认排序号，可选整数，允许 0，null 恢复服务端默认值，不重排已有规则",
		"references":            "规则通过分组名称引用策略。改名、禁用、删除不会同步修改已有规则",
		"stdin":                 "--add - 或 --update - 从标准输入读取单个 JSON 对象",
		"dry_run":               "写操作可加 --dry-run，读取现有分组并预览，不提交",
		"result":                "写操作返回 action、dry_run、changed、before、after。新增后从 after.id 读取 ID",
		"failure":               "退出码为 1 时从标准错误读取 code 和 error，遇到 write_unconfirmed 先查询核对",
		"examples": []string{
			`gearbox driller group --list`,
			`gearbox driller group --search 香港`,
			`gearbox driller group --add '{"name":"香港","type":"select","filter_rule":"香港|HK"}' --dry-run`,
			`gearbox driller group --update '{"id":7,"default_rule_sort_num":50}' --dry-run`,
		},
	}
}

type group struct {
	ID         int64   `json:"id,omitempty"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Config     *string `json:"config"`
	FilterRule *string `json:"filter_rule"`
	// 网页清空分组排序号时可能存入 ""。未修改排序号时需原样写回，包括 null。
	SortNum            *json.RawMessage `json:"sort_num"`
	DefaultRuleSortNum *int64           `json:"default_rule_sort_num"`
	Status             int              `json:"status"`
}

type groupInput struct {
	group
	// 省略表示保留，显式 null 表示清空分组排序或重置规则默认排序。
	sortSet, defaultSet bool
}

func (in *groupInput) set(key string, value any) error {
	switch key {
	case "name", "type", "filter_rule":
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s 必须是字符串", key)
		}
		switch key {
		case "name":
			in.Name = strings.TrimSpace(s)
			if in.Name == "" {
				return errors.New("name 不能为空")
			}
		case "type":
			in.Type = strings.ToLower(strings.TrimSpace(s))
			if !slices.Contains(groupTypes, in.Type) {
				return fmt.Errorf("type 必须是 %s 之一", strings.Join(groupTypes, "、"))
			}
		case "filter_rule":
			// Worker 用 new RegExp 匹配节点名，允许前瞻等 Go regexp 不支持的语法。
			if _, err := regexp2.Compile(s, regexp2.ECMAScript); err != nil {
				return fmt.Errorf("filter_rule 不是有效的正则表达式: %w", err)
			}
			in.FilterRule = &s
		}
	case "config":
		// Worker 把 config 存成文本，在生成订阅时才调用 JSON.parse。
		var config string
		switch v := value.(type) {
		case string:
			config = strings.TrimSpace(v)
			if config != "" && (config[0] != '{' || !json.Valid([]byte(config))) {
				return errors.New("config 需要 JSON 对象或空字符串")
			}
		case map[string]any:
			data, err := json.Marshal(v)
			if err != nil {
				return err
			}
			config = string(data)
		default:
			return errors.New("config 需要 JSON 对象或包含对象的字符串")
		}
		in.Config = &config
	case "sort_num":
		in.sortSet = true
		if value != nil {
			n, err := sortNumber(key, value)
			if err != nil {
				return err
			}
			raw := json.RawMessage(strconv.FormatInt(*n, 10))
			in.SortNum = &raw
		}
	case "default_rule_sort_num":
		in.defaultSet = true
		if value != nil {
			n, err := sortNumber(key, value)
			if err != nil {
				return err
			}
			in.DefaultRuleSortNum = n
		}
	default:
		return fmt.Errorf("分组不支持字段 %q", key)
	}
	return nil
}

func (in *groupInput) prepareAdd() error {
	if in.Name == "" || in.Type == "" {
		return errors.New("--add 需要 name 和 type")
	}
	in.Config = cmp.Or(in.Config, new(string))
	in.FilterRule = cmp.Or(in.FilterRule, new(string))
	in.Status = 1
	return nil
}

func (c *client) runGroup(cmd command) (any, error) {
	if cmd.action == "list" || cmd.action == "search" {
		// listProxyGroup 不支持服务端过滤。保留 Worker 的顺序和全部字段。
		rows, err := listRows[json.RawMessage](c, "listProxyGroup", struct{}{}, "代理分组")
		if err != nil || cmd.action == "list" {
			return rows, err
		}
		keyword := strings.ToLower(cmd.keyword)
		found := rows[:0]
		for _, data := range rows {
			var row struct{ Name string }
			if err := json.Unmarshal(data, &row); err != nil {
				return nil, cli.Errorf("invalid_response", "Driller 分组响应格式错误")
			}
			if strings.Contains(strings.ToLower(row.Name), keyword) {
				found = append(found, data)
			}
		}
		return found, nil
	}

	load := func() ([]group, error) {
		return listRows[group](c, "listProxyGroup", struct{}{}, "代理分组")
	}
	rows, err := load()
	if err != nil {
		return nil, err
	}
	ch, err := planChange(cmd, rows, "分组", cmd.editGroup)
	if err != nil {
		return nil, err
	}
	err = ch.commit(c, "ProxyGroup", cmd.group.savePayload, load)
	return ch, err
}

func (cmd command) editGroup(current group) group {
	in := cmd.group
	switch cmd.action {
	case "add":
		return in.group
	case "disable":
		current.Status = 0
	case "enable":
		current.Status = 1
	case "update":
		current.Name = cmp.Or(in.Name, current.Name)
		current.Type = cmp.Or(in.Type, current.Type)
		current.Config = cmp.Or(in.Config, current.Config)
		current.FilterRule = cmp.Or(in.FilterRule, current.FilterRule)
		if in.sortSet {
			current.SortNum = in.SortNum
		}
		if in.defaultSet {
			current.DefaultRuleSortNum = in.DefaultRuleSortNum
		}
	}
	return current
}

func (in groupInput) savePayload(g group) any {
	// 除 default_rule_sort_num 之外，saveProxyGroup 需要完整的可编辑字段。
	body := map[string]any{
		"name": g.Name, "type": g.Type, "config": g.Config,
		"filter_rule": g.FilterRule, "sort_num": g.SortNum,
	}
	if g.ID != 0 {
		body["id"] = g.ID
	}
	if in.defaultSet {
		body["default_rule_sort_num"] = g.DefaultRuleSortNum
	}
	return body
}

func (g group) recordID() int64 { return g.ID }

func (g group) sameKey(other group) bool { return g.Name == other.Name }

func (stored group) matches(proposed group) bool {
	if proposed.ID == 0 {
		proposed.ID = stored.ID
	}
	// 新增时省略或修改时重置默认排序号，实际数值由 Worker 决定。
	if proposed.DefaultRuleSortNum == nil {
		proposed.DefaultRuleSortNum = stored.DefaultRuleSortNum
	}
	return stored.ID > 0 && reflect.DeepEqual(stored, proposed)
}
