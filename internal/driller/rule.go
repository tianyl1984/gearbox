package driller

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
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

func (in *ruleValues) set(key string, value any) error {
	switch key {
	case "sort_num":
		n, err := sortNumber(key, value)
		if err != nil {
			return err
		}
		in.SortNum = n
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
		return fmt.Errorf("规则不支持字段 %q", key)
	}
	return nil
}

func (in *ruleValues) prepareAdd() error {
	if in.Type == "" || in.Condition == "" || in.Strategy == "" {
		return errors.New("--add 需要 rule_type、matching_condition 和 strategy")
	}
	if in.Param == nil {
		in.Param = new(string)
	}
	return nil
}

func (c *client) changeRule(cmd command) (*change[rule], error) {
	// listRule 仅支持条件模糊匹配和策略查询。按 ID 操作时必须从完整列表精确定位。
	filter := ""
	if cmd.action == "add" {
		filter = cmd.rule.Condition
	}
	rows, err := listRules[rule](c, filter)
	if err != nil {
		return nil, err
	}
	ch, err := planChange(cmd, rows, "规则", cmd.editRule)
	if err != nil {
		return nil, err
	}
	err = ch.commit(c, "Rule", func(r rule) any { return r.ruleValues }, func() ([]rule, error) {
		if ch.After != nil {
			filter = ch.After.Condition
		}
		return listRules[rule](c, filter)
	})
	return ch, err
}

func (cmd command) editRule(current rule) rule {
	next, in := current, cmd.rule
	switch cmd.action {
	case "add":
		return rule{ruleValues: in, Status: 1}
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
		if current.matches(next) {
			return current
		}
	}
	return next
}

func (r rule) recordID() int64 { return r.ID }

func (r rule) sameKey(other rule) bool {
	return r.Type == other.Type && r.Condition == other.Condition
}

func (stored rule) matches(proposed rule) bool {
	if proposed.ID == 0 {
		proposed.ID = stored.ID
	}
	if proposed.SortNum == nil {
		stored.SortNum = nil
	}
	return stored.ID > 0 && stored.Status == proposed.Status && reflect.DeepEqual(stored.ruleValues, proposed.ruleValues)
}
