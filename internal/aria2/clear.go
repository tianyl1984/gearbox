package aria2

import "gearbox/internal/cli"

type candidate struct {
	GID    string `json:"gid"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (c *client) clear(dryRun bool) (any, error) {
	keys := []string{"gid", "status"}
	if dryRun {
		keys = append(keys, "files", "bittorrent")
	}
	// 先取完全部分页再删除，避免清理时偏移量变化而漏掉任务。
	before, err := c.tasks("tellStopped", keys)
	if err != nil {
		return nil, err
	}
	candidates := []candidate{}
	for _, t := range before {
		if t.Status == "complete" {
			candidates = append(candidates, candidate{t.GID, t.Name, t.Status})
		}
	}
	result := map[string]any{"action": "clear", "dry_run": dryRun, "changed": false, "removed": 0}
	if dryRun {
		result["candidates"] = candidates
		return result, nil
	}
	if len(candidates) == 0 {
		return result, nil
	}

	// purgeDownloadResult 还会清除 error 和 removed，只逐条移除已完成的记录。
	removed := make(map[string]bool)
	var writeErr error
	for _, item := range candidates {
		ack, err := c.write("removeDownloadResult", item.GID)
		if err != nil {
			writeErr = err
			break
		}
		if ack != "OK" {
			writeErr = cli.Errorf("write_unconfirmed", "aria2 未确认清理任务 %s，请先核对记录", item.GID)
			break
		}
		removed[item.GID] = true
	}
	if len(removed) == 0 {
		return nil, writeErr
	}
	after, err := c.tasks("tellStopped", keys)
	if err != nil {
		return nil, cli.Errorf("write_unconfirmed", "清理后无法回读 aria2 记录，请先核对。%v", err)
	}
	for _, t := range after {
		if removed[t.GID] {
			return nil, cli.Errorf("write_unconfirmed", "回读时仍有待清理记录 %s，请先核对", t.GID)
		}
	}
	if writeErr != nil {
		return nil, cli.Errorf("write_unconfirmed", "已确认清理 %d 条记录，清理 %s 时中断，请重新预览。%v", len(removed), candidates[len(removed)].GID, writeErr)
	}
	result["removed"] = len(removed)
	result["changed"] = true
	return result, nil
}
