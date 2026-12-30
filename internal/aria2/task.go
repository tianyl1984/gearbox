package aria2

import (
	"path"
	"regexp"
	"strings"

	"gearbox/internal/cli"
)

var gidPattern = regexp.MustCompile(`^[0-9a-fA-F]{16}$`)

var taskKeys = []string{
	"gid", "status", "totalLength", "completedLength", "downloadSpeed", "dir",
	"files", "bittorrent", "seeder", "followedBy", "errorCode",
}

// aria2 将字节数、速度等作为字符串返回。只提取需要的字段，避免输出下载地址和 tracker。
type rpcTask struct {
	GID        string                  `json:"gid"`
	Status     string                  `json:"status"`
	Total      int64                   `json:"totalLength,string"`
	Done       int64                   `json:"completedLength,string"`
	Speed      int64                   `json:"downloadSpeed,string"`
	Dir        string                  `json:"dir"`
	Seeder     bool                    `json:"seeder,string"`
	Followed   []string                `json:"followedBy"`
	Error      int                     `json:"errorCode,string"`
	Files      []struct{ Path string } `json:"files"`
	BitTorrent struct {
		Info struct{ Name string }
	} `json:"bittorrent"`
}

type task struct {
	Index      int      `json:"index,omitempty"`
	GID        string   `json:"gid"`
	Status     string   `json:"status"`
	Name       string   `json:"name"`
	BytesTotal int64    `json:"bytes_total"`
	BytesDone  int64    `json:"bytes_done"`
	Speed      int64    `json:"speed"`
	SaveTo     string   `json:"save_to"`
	Seeder     bool     `json:"seeder,omitempty"`
	FollowedBy []string `json:"followed_by,omitempty"`
	ErrorCode  int      `json:"error_code,omitempty"`
}

func (r rpcTask) task() (task, error) {
	if !gidPattern.MatchString(r.GID) || r.Total < 0 || r.Done < 0 || r.Speed < 0 {
		return task{}, cli.Errorf("invalid_response", "aria2 任务 ID 或进度无效")
	}
	switch r.Status {
	case "active", "waiting", "paused", "error", "complete", "removed":
	default:
		return task{}, cli.Errorf("invalid_response", "aria2 任务状态无效")
	}
	for _, gid := range r.Followed {
		if !gidPattern.MatchString(gid) {
			return task{}, cli.Errorf("invalid_response", "aria2 后续任务 ID 无效")
		}
	}
	name := r.BitTorrent.Info.Name
	if name == "" && len(r.Files) > 0 && r.Files[0].Path != "" {
		name = path.Base(strings.ReplaceAll(r.Files[0].Path, `\`, "/"))
	}
	return task{
		GID: strings.ToLower(r.GID), Status: r.Status, Name: name,
		BytesTotal: r.Total, BytesDone: r.Done, Speed: r.Speed, SaveTo: r.Dir,
		Seeder: r.Seeder, FollowedBy: r.Followed, ErrorCode: r.Error,
	}, nil
}

func (c *client) status(gid string) (task, error) {
	var raw rpcTask
	if err := c.call("tellStatus", &raw, gid, taskKeys); err != nil {
		return task{}, err
	}
	if !strings.EqualFold(raw.GID, gid) {
		return task{}, cli.Errorf("invalid_response", "aria2 返回的任务 GID 与请求不一致")
	}
	return raw.task()
}

func (c *client) add(method string, param any) (task, error) {
	gid, err := c.write(method, param)
	if err != nil {
		return task{}, err
	}
	if !gidPattern.MatchString(gid) {
		return task{}, cli.Errorf("write_unconfirmed", "aria2 未返回有效的 GID，请先用 gearbox aria2 --list 核对任务")
	}
	t, err := c.status(gid)
	if err != nil {
		return task{}, cli.Errorf("write_unconfirmed", "无法回读 aria2 任务 %s，请先核对任务。%v", gid, err)
	}
	if t.Status == "error" || t.Status == "removed" {
		return task{}, cli.Errorf("download_failed", "aria2 任务 %s 状态为 %s，请用 --status 查看详情", gid, t.Status)
	}
	return t, nil
}

func (c *client) tasks(method string, keys []string) ([]task, error) {
	const pageSize = 100
	var tasks []task
	seen := make(map[string]bool)
	for offset := 0; ; offset += pageSize {
		params := []any{keys}
		if method != "tellActive" {
			params = []any{offset, pageSize, keys}
		}
		var page []rpcTask
		if err := c.call(method, &page, params...); err != nil {
			return nil, err
		}
		for _, raw := range page {
			t, err := raw.task()
			if err != nil {
				return nil, err
			}
			if seen[t.GID] {
				return nil, cli.Errorf("invalid_response", "aria2.%s 返回重复 GID，请重新查询", method)
			}
			tasks = append(tasks, t)
			seen[t.GID] = true
		}
		if method == "tellActive" || len(page) < pageSize {
			return tasks, nil
		}
	}
}

func (c *client) list() ([]task, error) {
	result := []task{}
	indices := make(map[string]int)
	for _, method := range []string{"tellActive", "tellWaiting", "tellStopped"} {
		tasks, err := c.tasks(method, taskKeys)
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			// 查询期间任务可能从活动转为已停止，保留后一次读到的状态。
			if index, ok := indices[t.GID]; ok {
				t.Index = index + 1
				result[index] = t
				continue
			}
			indices[t.GID] = len(result)
			t.Index = len(result) + 1
			result = append(result, t)
		}
	}
	return result, nil
}
