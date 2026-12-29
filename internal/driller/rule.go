package driller

import (
	"cmp"
	"encoding/json"
	"errors"
	"reflect"

	"gearbox/internal/cli"
)

// saveRule 会覆盖所有可编辑字段，状态由 updateRuleStatus 单独维护。
type ruleValues struct {
	ID        int64   `json:"id,omitempty"`
	Type      string  `json:"rule_type"`
	Condition string  `json:"matching_condition"`
	Strategy  string  `json:"strategy"`
	Param     *string `json:"param"`
	SortNum   *int64  `json:"sort_num,omitempty"`
}

type rule struct {
	ruleValues
	Status int `json:"status"`
}

type change struct {
	Action  string `json:"action"`
	DryRun  bool   `json:"dry_run"`
	Changed bool   `json:"changed"`
	Before  *rule  `json:"before"`
	After   *rule  `json:"after"`
}

func (c *client) changeRule(cmd command) (*change, error) {
	// listRule 仅支持条件模糊匹配和策略查询。按 ID 操作时必须从完整列表精确定位。
	filter := ""
	if cmd.action == "add" {
		filter = cmd.input.Condition
	}
	rows, err := listRules[rule](c, filter)
	if err != nil {
		return nil, err
	}
	ch, err := planChange(cmd, rows)
	if err != nil {
		return nil, err
	}
	if ch.DryRun || reflect.DeepEqual(ch.Before, ch.After) {
		return ch, nil
	}
	method, payload := ch.request()
	data, err := c.post(method, payload)
	if err != nil {
		var failure *cli.Error
		if errors.As(err, &failure) && failure.Code == "auth_failed" {
			return nil, err
		}
		return nil, unconfirmed(err)
	}
	// 写接口只返回 {}，既没有新增的 ID，也没有受影响的行数。
	var ack map[string]json.RawMessage
	if json.Unmarshal(data, &ack) != nil || ack == nil || len(ack) != 0 {
		return nil, unconfirmed(errors.New("写入响应格式错误"))
	}
	if ch.After != nil {
		filter = ch.After.Condition
	}
	rows, err = listRules[rule](c, filter)
	if err != nil {
		return nil, unconfirmed(err)
	}
	if !ch.verify(rows) {
		return nil, unconfirmed(errors.New("回读结果与预期不一致"))
	}
	ch.Changed = true
	return ch, nil
}

func planChange(cmd command, rows []rule) (*change, error) {
	ch := &change{Action: cmd.action, DryRun: cmd.dryRun}
	in := cmd.input
	if cmd.action == "add" {
		ch.After = &rule{ruleValues: in, Status: 1}
	} else {
		ch.Before = findID(rows, in.ID)
		if ch.Before == nil {
			return nil, cli.Errorf("not_found", "未找到 ID 为 %d 的规则", in.ID)
		}
		next := *ch.Before
		switch cmd.action {
		case "delete":
			return ch, nil
		case "disable":
			next.Status = 0
		case "enable":
			next.Status = 1
		case "update":
			next.Type = cmp.Or(in.Type, next.Type)
			next.Condition = cmp.Or(in.Condition, next.Condition)
			next.Strategy = cmp.Or(in.Strategy, next.Strategy)
			next.Param = cmp.Or(in.Param, next.Param)
			// 省略排序号时交给服务端计算，不把原排序号写回去。
			next.SortNum = in.SortNum
			if matchesRule(*ch.Before, next) {
				ch.After = ch.Before
				return ch, nil
			}
		}
		ch.After = &next
		if sameKey(*ch.Before, next) {
			return ch, nil
		}
	}

	// 新增或修改匹配条件时检查同类型的精确匹配，避免重试产生重复规则。
	for i := range rows {
		if !sameKey(rows[i], *ch.After) {
			continue
		}
		if cmd.action == "add" && ch.Before == nil && matchesRule(rows[i], *ch.After) {
			ch.Before, ch.After = &rows[i], &rows[i]
			continue
		}
		return nil, cli.Errorf("conflict", "规则类型和匹配条件与 ID %d 重复，请先搜索并核对", rows[i].ID)
	}
	return ch, nil
}

func findID(rows []rule, id int64) *rule {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

func sameKey(a, b rule) bool {
	return a.Type == b.Type && a.Condition == b.Condition
}

func matchesRule(stored, proposed rule) bool {
	if proposed.ID == 0 {
		proposed.ID = stored.ID
	}
	if proposed.SortNum == nil {
		stored.SortNum = nil
	}
	return stored.ID > 0 && stored.Status == proposed.Status && reflect.DeepEqual(stored.ruleValues, proposed.ruleValues)
}

func (ch *change) request() (string, any) {
	switch ch.Action {
	case "delete":
		return "deleteRule", map[string]int64{"id": ch.Before.ID}
	case "enable", "disable":
		return "updateRuleStatus", map[string]any{"id": ch.After.ID, "status": ch.After.Status}
	default:
		return "saveRule", ch.After.ruleValues
	}
}

func (ch *change) verify(rows []rule) bool {
	switch ch.Action {
	case "delete":
		return findID(rows, ch.Before.ID) == nil
	case "add":
		var created *rule
		for i := range rows {
			if sameKey(rows[i], *ch.After) {
				if created != nil || !matchesRule(rows[i], *ch.After) {
					return false
				}
				created = &rows[i]
			}
		}
		ch.After = created
		return created != nil
	default:
		stored := findID(rows, ch.After.ID)
		if stored == nil || !matchesRule(*stored, *ch.After) {
			return false
		}
		ch.After = stored
		return true
	}
}

func unconfirmed(err error) error {
	return cli.Errorf("write_unconfirmed", "无法确认写入结果，请先搜索核对再决定是否重试: %v", err)
}
