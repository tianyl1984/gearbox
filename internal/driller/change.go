package driller

import (
	"errors"
	"reflect"

	"gearbox/internal/cli"
)

// A key identifies duplicates. A saved record must also match the requested values.
type record[T any] interface {
	recordID() int64
	sameKey(T) bool
	matches(T) bool
}

type change[T record[T]] struct {
	Action  string `json:"action"`
	DryRun  bool   `json:"dry_run"`
	Changed bool   `json:"changed"`
	Before  *T     `json:"before"`
	After   *T     `json:"after"`
}

func findID[T record[T]](rows []T, id int64) *T {
	for i := range rows {
		if rows[i].recordID() == id {
			return &rows[i]
		}
	}
	return nil
}

func planChange[T record[T]](cmd command, rows []T, label string, edit func(T) T) (*change[T], error) {
	ch := &change[T]{Action: cmd.action, DryRun: cmd.dryRun}
	var current T
	if cmd.action != "add" {
		ch.Before = findID(rows, cmd.id)
		if ch.Before == nil {
			return nil, cli.Errorf("not_found", "未找到 ID 为 %d 的%s", cmd.id, label)
		}
		if cmd.action == "delete" {
			return ch, nil
		}
		current = *ch.Before
	}
	next := edit(current)
	ch.After = &next
	if ch.Before != nil && current.sameKey(next) {
		return ch, nil
	}
	for i := range rows {
		if !rows[i].sameKey(next) {
			continue
		}
		// 重复提交完全相同的新增请求时返回已存在的记录。
		if cmd.action == "add" && ch.Before == nil && rows[i].matches(next) {
			ch.Before, ch.After = &rows[i], &rows[i]
			continue
		}
		return nil, cli.Errorf("conflict", "%s与 ID %d 重复，请先搜索并核对", label, rows[i].recordID())
	}
	return ch, nil
}

// Both Driller resources use separate endpoints for saving, deleting and toggling.
func (ch *change[T]) commit(c *client, resource string, values func(T) any, reload func() ([]T, error)) error {
	if ch.DryRun || reflect.DeepEqual(ch.Before, ch.After) {
		return nil
	}
	var method string
	var payload any
	switch ch.Action {
	case "delete":
		method = "delete" + resource
		payload = map[string]int64{"id": (*ch.Before).recordID()}
	case "enable", "disable":
		status := 0
		if ch.Action == "enable" {
			status = 1
		}
		method = "update" + resource + "Status"
		payload = map[string]any{"id": (*ch.After).recordID(), "status": status}
	default:
		method, payload = "save"+resource, values(*ch.After)
	}
	if err := c.write(method, payload); err != nil {
		return err
	}
	rows, err := reload()
	if err != nil {
		return unconfirmed(err)
	}
	if !ch.verify(rows) {
		return unconfirmed(errors.New("回读结果与预期不一致"))
	}
	// 恢复服务端默认值后，回读的实际值可能和修改前相同。
	ch.Changed = !reflect.DeepEqual(ch.Before, ch.After)
	return nil
}

func (ch *change[T]) verify(rows []T) bool {
	switch ch.Action {
	case "delete":
		return findID(rows, (*ch.Before).recordID()) == nil
	case "add":
		var created *T
		for i := range rows {
			if rows[i].sameKey(*ch.After) {
				if created != nil || !rows[i].matches(*ch.After) {
					return false
				}
				created = &rows[i]
			}
		}
		ch.After = created
		return created != nil
	default:
		stored := findID(rows, (*ch.After).recordID())
		if stored == nil || !(*stored).matches(*ch.After) {
			return false
		}
		ch.After = stored
		return true
	}
}

func unconfirmed(err error) error {
	return cli.Errorf("write_unconfirmed", "无法确认写入结果，请先搜索核对再决定是否重试: %v", err)
}
