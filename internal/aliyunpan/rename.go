package aliyunpan

import (
	"path"

	"gearbox/internal/cli"
)

func (d *drive) renameFile(source, newName string, dryRun bool) (any, error) {
	dir := path.Dir(source)
	before, err := d.filesByPath(dir)
	if err != nil {
		return nil, err
	}
	target, ok := before[source]
	if !ok {
		return nil, cli.Errorf("not_found", "未找到待重命名的文件或目录 %q", source)
	}
	dest := path.Join(dir, newName)
	if _, exists := before[dest]; exists && dest != source {
		return nil, cli.Errorf("conflict", "同一目录已存在 %q，请选择其他名称", newName)
	}
	result := map[string]any{
		"action": "rename", "dry_run": dryRun, "changed": false,
		"file_id": target.FileID, "is_folder": target.IsFolder,
		"old_name": target.Name, "new_name": newName,
		"old_path": source, "new_path": dest,
	}
	if dryRun || dest == source {
		return result, nil
	}

	payload := map[string]string{"driveId": d.id, "path": source, "newName": newName}
	var ack struct {
		FileID string `json:"fileId"`
		Path   string `json:"path"`
	}
	if err := post(d.client, "files/rename", payload, &ack); err != nil {
		return nil, err
	}
	after, err := d.filesByPath(dir)
	if err != nil {
		return nil, cli.Errorf("write_unconfirmed", "重命名后无法回读目录 %q，请先核对文件 ID %s: %v", dir, target.FileID, err)
	}
	renamed := after[dest]
	if ack.FileID != target.FileID || ack.Path != dest || after[source].FileID != "" ||
		renamed.FileID != target.FileID || renamed.IsFolder != target.IsFolder {
		return nil, cli.Errorf("write_unconfirmed", "重命名结果与预期不一致，请先在目录 %q 核对文件 ID %s", dir, target.FileID)
	}
	result["changed"] = true
	return result, nil
}
