package aliyunpan

import (
	"errors"
	"path"

	"gearbox/internal/cli"
)

func validateDeletePaths(paths []string) error {
	selected := make(map[string]bool, len(paths))
	for _, p := range paths {
		if selected[p] {
			return cli.Errorf("invalid_argument", "重复的删除路径 %q", p)
		}
		selected[p] = true
	}
	for _, p := range paths {
		for parent := path.Dir(p); parent != "/"; parent = path.Dir(parent) {
			if selected[parent] {
				return cli.Errorf("invalid_argument", "删除目录 %q 已包含 %q，请勿同时选择", parent, p)
			}
		}
	}
	return nil
}

type deleteItem struct {
	Path     string `json:"path"`
	FileID   string `json:"file_id"`
	IsFolder bool   `json:"is_folder"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
}

// 每个父目录只列一次。先核对整批目标，避免因某条路径失效而删除其余条目。
func (d *drive) planDelete(paths []string) ([]deleteItem, error) {
	items := make([]deleteItem, len(paths))
	selected := make(map[string]*deleteItem, len(paths))
	for i, p := range paths {
		items[i] = deleteItem{Path: p, State: "pending"}
		selected[p] = &items[i]
	}
	seen := make(map[string]bool)
	for _, p := range paths {
		dir := path.Dir(p)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		entries, err := d.filesByPath(dir)
		if err != nil {
			return nil, err
		}
		for p, f := range entries {
			if item := selected[p]; item != nil {
				item.FileID, item.IsFolder = f.FileID, f.IsFolder
			}
		}
	}
	for _, item := range items {
		if item.FileID == "" {
			return nil, cli.Errorf("not_found", "未找到 %q，未执行删除", item.Path)
		}
	}
	return items, nil
}

func (d *drive) deleteFiles(paths []string, dryRun bool) (any, error) {
	items, err := d.planDelete(paths)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"action": "delete", "dry_run": dryRun, "changed": false, "removed": 0, "items": items}
	if dryRun {
		return result, nil
	}
	var ack struct {
		Items []struct {
			Path    string `json:"path"`
			FileID  string `json:"fileId"`
			Success *bool  `json:"success"`
		} `json:"items"`
	}
	payload := map[string]any{"driveId": d.id, "paths": paths}
	if err := post(d.client, "files/delete", payload, &ack); err != nil {
		var failure *cli.Error
		if errors.As(err, &failure) && failure.Code == "write_unconfirmed" {
			for i := range items {
				items[i].State = "unconfirmed"
			}
			failure.Items = items
		}
		return nil, err
	}

	// WebUI 按请求顺序返回每项结果，整批 HTTP 成功时也可能有单项失败。
	verify := make(map[string][]*deleteItem)
	for i := range items {
		item := &items[i]
		item.State = "unconfirmed"
		if len(ack.Items) != len(items) || ack.Items[i].Path != item.Path || ack.Items[i].Success == nil {
			item.Reason = "服务器返回的删除结果与请求不一致"
			continue
		}
		reply := ack.Items[i]
		if !*reply.Success {
			item.State = "failed"
			// 上游错误可能含敏感信息，按 WebUI 的失败阶段报告。
			if reply.FileID == "" {
				item.Reason = "服务端未能定位目标，请核对云盘路径"
			} else {
				item.Reason = "服务端未能将目标移入回收站，请核对云盘权限和账号状态"
			}
			continue
		}
		if reply.FileID != item.FileID {
			item.Reason = "服务器返回的文件 ID 与删除前不一致"
			continue
		}
		dir := path.Dir(item.Path)
		verify[dir] = append(verify[dir], item)
	}
	for dir, group := range verify {
		d.verifyDelete(dir, group)
	}

	var failed, unknown int
	for _, item := range items {
		switch item.State {
		case "failed":
			failed++
		case "unconfirmed":
			unknown++
		}
	}
	if failed+unknown > 0 {
		code := "delete_failed"
		if unknown > 0 {
			code = "write_unconfirmed"
		}
		failure := cli.Errorf(code, "已移入回收站 %d 项，失败 %d 项，待核对 %d 项。请逐项核对，避免重复提交", len(items)-failed-unknown, failed, unknown)
		failure.Items = items
		return nil, failure
	}
	result["changed"] = true
	result["removed"] = len(items)
	return result, nil
}

// 按路径查询详情可能命中服务端缓存，回读父目录以核对原路径和文件 ID。
func (d *drive) verifyDelete(dir string, items []*deleteItem) {
	files, err := d.filesByPath(dir)
	ids := make(map[string]bool)
	for _, f := range files {
		ids[f.FileID] = true
	}
	for _, item := range items {
		switch {
		case err != nil:
			item.Reason = "无法回读父目录，" + err.Error()
		case files[item.Path].FileID != "" || ids[item.FileID]:
			item.Reason = "回读时原路径或文件 ID 仍存在"
		default:
			item.State = "trashed"
		}
	}
}
