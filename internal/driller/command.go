package driller

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"gearbox/internal/cli"
)

const Usage = "gearbox driller rule (--search <关键词> | --add <JSON> | --update <JSON> | --delete <ID> | --enable <ID> | --disable <ID>) [--dry-run]"

var ruleTypes = []string{"DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN", "IP-CIDR", "PROCESS-NAME", "PROCESS-PATH"}

func ruleHelp() any {
	return map[string]any{
		"usage": Usage,
		"operations": map[string]string{
			"--search":  "按匹配条件模糊查询，返回规则数组",
			"--add":     "传入 rule_type、matching_condition、strategy，可选 param、sort_num。默认启用",
			"--update":  "传入 id 和至少一个要修改的字段。可单独修改 sort_num，param 传空字符串可清空",
			"--delete":  "按正整数 ID 删除一条规则",
			"--enable":  "按正整数 ID 启用一条规则",
			"--disable": "按正整数 ID 禁用一条规则",
		},
		"rule_types": ruleTypes,
		"strategy":   "DIRECT、REJECT 或 Driller 中的代理组名",
		"sort_num":   "可选整数，允许 0。省略时由服务端在保存时按策略设置",
		"stdin":      "--add - 或 --update - 从标准输入读取单个 JSON 对象",
		"dry_run":    "写操作可加 --dry-run，读取现有规则并预览，不提交",
		"result":     "写操作返回 action、dry_run、changed、before、after。新增后从 after.id 读取 ID，删除后 after 为 null",
		"failure":    "退出码为 1 时从标准错误读取 code 和 error，遇到 write_unconfirmed 先查询核对",
		"examples": []string{
			`gearbox driller rule --add '{"rule_type":"DOMAIN-SUFFIX","matching_condition":"example.com","strategy":"DIRECT"}' --dry-run`,
			`gearbox driller rule --update '{"id":42,"sort_num":0}' --dry-run`,
			`gearbox driller rule --disable 42 --dry-run`,
		},
	}
}

func Run(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return ruleHelp(), nil
	}
	if args[0] != "rule" {
		return nil, cli.Errorf("invalid_argument", "未知 driller 模块 %q，请运行 gearbox driller --help", args[0])
	}
	cmd, err := parseCommand(args[1:], stdin)
	if errors.Is(err, flag.ErrHelp) {
		return ruleHelp(), nil
	}
	if err != nil {
		return nil, cli.Errorf("invalid_argument", "%v，请运行 gearbox driller rule --help", err)
	}
	c, err := newClient()
	if err != nil {
		return nil, err
	}
	if cmd.action == "search" {
		return listRules[json.RawMessage](c, cmd.keyword)
	}
	return c.changeRule(cmd)
}

type command struct {
	action  string
	keyword string
	dryRun  bool
	input   ruleValues
}

func parseCommand(args []string, stdin io.Reader) (command, error) {
	var cmd command
	var value string
	flags := flag.NewFlagSet("gearbox driller rule", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "预览变更")
	for _, name := range []string{"search", "add", "update", "delete", "enable", "disable"} {
		flags.Func(name, "", func(s string) error {
			if cmd.action != "" {
				return errors.New("一次只能指定一个操作")
			}
			cmd.action, value = name, strings.TrimSpace(s)
			return nil
		})
	}
	if err := flags.Parse(args); err != nil {
		return cmd, err
	}
	if value == "" || flags.NArg() != 0 {
		return cmd, errors.New("请提供一个操作和一个非空参数")
	}
	var err error
	switch cmd.action {
	case "search":
		if cmd.dryRun {
			return cmd, errors.New("--dry-run 只用于写操作")
		}
		cmd.keyword = value
	case "add", "update":
		data := []byte(value)
		if value == "-" {
			data, err = io.ReadAll(stdin)
			if err != nil {
				return cmd, fmt.Errorf("读取标准输入失败: %w", err)
			}
		}
		err = cmd.parseInput(data)
	default:
		cmd.input.ID, err = positiveID(value)
	}
	return cmd, err
}

// Worker 以 JavaScript Number 处理 ID 和排序号。
const maxSafeInt = 1<<53 - 1

func positiveID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 || id > maxSafeInt {
		return 0, errors.New("id 必须是正的安全整数")
	}
	return id, nil
}

func (cmd *command) parseInput(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') || !json.Valid(data) {
		return fmt.Errorf("--%s 需要单个 JSON 对象", cmd.action)
	}

	// 逐个读取简单字段，避免重复 id 等键被静默覆盖。
	in := &cmd.input
	seen := make(map[string]bool)
	for dec.More() {
		name, _ := dec.Token()
		key := name.(string)
		if seen[key] {
			return fmt.Errorf("字段 %q 重复", key)
		}
		seen[key] = true
		value, _ := dec.Token()
		switch key {
		case "id":
			if cmd.action != "update" {
				return errors.New("--add 不能指定 id")
			}
			n, _ := value.(json.Number)
			in.ID, err = positiveID(n.String())
			if err != nil {
				return err
			}
		case "sort_num":
			num, _ := value.(json.Number)
			n, err := num.Int64()
			if err != nil || n < -maxSafeInt || n > maxSafeInt {
				return errors.New("sort_num 必须是安全整数")
			}
			in.SortNum = &n
		case "rule_type", "matching_condition", "strategy", "param":
			s, ok := value.(string)
			if !ok {
				return fmt.Errorf("%s 必须是字符串", key)
			}
			s = strings.TrimSpace(s)
			if key != "param" && s == "" {
				return fmt.Errorf("%s 不能为空", key)
			}
			switch key {
			case "rule_type":
				in.Type = strings.ToUpper(s)
				if !slices.Contains(ruleTypes, in.Type) {
					return fmt.Errorf("rule_type 必须是 %s 之一", strings.Join(ruleTypes, "、"))
				}
			case "matching_condition":
				in.Condition = s
			case "strategy":
				in.Strategy = s
			case "param":
				in.Param = &s
			}
		default:
			return fmt.Errorf("--%s 不支持字段 %q", cmd.action, key)
		}
	}
	if cmd.action == "update" {
		if in.ID == 0 || len(seen) == 1 {
			return errors.New("--update 需要 id 和至少一个变更字段")
		}
		return nil
	}
	if in.Type == "" || in.Condition == "" || in.Strategy == "" {
		return errors.New("--add 需要 rule_type、matching_condition 和 strategy")
	}
	if in.Param == nil {
		in.Param = new(string)
	}
	return nil
}
