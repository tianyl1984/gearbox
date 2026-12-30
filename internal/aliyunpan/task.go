package aliyunpan

import (
	"net/url"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

const jobsEndpoint = "transfer/jobs"

type transferJob struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	State       string `json:"state"`
	SaveTo      string `json:"saveTo"`
	FilesTotal  int    `json:"filesTotal"`
	FilesDone   int    `json:"filesDone"`
	FilesFailed int    `json:"filesFailed"`
	BytesTotal  int64  `json:"bytesTotal"`
	BytesDone   int64  `json:"bytesDone"`
	Speed       int64  `json:"speed"`
	CreatedAt   int64  `json:"createdAt"`
}

func listJobs(c *api.Client, query url.Values) ([]transferJob, error) {
	var data struct {
		Jobs []transferJob `json:"jobs"`
	}
	if err := get(c, jobsEndpoint, query, &data); err != nil {
		return nil, err
	}
	if data.Jobs == nil {
		return nil, cli.Errorf("invalid_response", "阿里云盘传输任务列表格式错误")
	}
	for _, job := range data.Jobs {
		if job.ID == "" || job.State == "" || (job.Type != "download" && job.Type != "upload") {
			return nil, cli.Errorf("invalid_response", "阿里云盘传输任务缺少有效的 ID、类型或状态")
		}
	}
	return data.Jobs, nil
}

type downloadTask struct {
	Index       int    `json:"index"`
	JobID       string `json:"job_id"`
	Title       string `json:"title"`
	State       string `json:"state"`
	SaveTo      string `json:"save_to"`
	FilesTotal  int    `json:"files_total"`
	FilesDone   int    `json:"files_done"`
	FilesFailed int    `json:"files_failed"`
	BytesTotal  int64  `json:"bytes_total"`
	BytesDone   int64  `json:"bytes_done"`
	Speed       int64  `json:"speed"`
	CreatedAt   int64  `json:"created_at"`
}

func listDownloads(c *api.Client) ([]downloadTask, error) {
	jobs, err := listJobs(c, url.Values{"type": {"download"}})
	if err != nil {
		return nil, err
	}
	tasks := make([]downloadTask, 0, len(jobs))
	for _, job := range jobs {
		if job.Type != "download" {
			continue
		}
		tasks = append(tasks, downloadTask{
			Index: len(tasks) + 1, JobID: job.ID, Title: job.Title,
			State: job.State, SaveTo: job.SaveTo, CreatedAt: job.CreatedAt,
			FilesTotal: job.FilesTotal, FilesDone: job.FilesDone, FilesFailed: job.FilesFailed,
			BytesTotal: job.BytesTotal, BytesDone: job.BytesDone, Speed: job.Speed,
		})
	}
	return tasks, nil
}

type clearCandidate struct {
	JobID string `json:"job_id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	State string `json:"state"`
}

func clearTasks(c *api.Client, dryRun bool) (any, error) {
	// WebUI 批量清理涵盖上传和下载，预览与回读都需要完整的任务列表。
	before, err := listJobs(c, nil)
	if err != nil {
		return nil, err
	}
	candidates := []clearCandidate{}
	ids := make(map[string]bool)
	for _, job := range before {
		switch job.State {
		case "completed", "failed", "canceled":
			candidates = append(candidates, clearCandidate{job.ID, job.Type, job.Title, job.State})
			ids[job.ID] = true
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
	var ack struct {
		Removed *int `json:"removed"`
	}
	if err := post(c, "transfer/clear", struct{}{}, &ack); err != nil {
		return nil, err
	}
	if ack.Removed == nil || *ack.Removed < 0 {
		return nil, cli.Errorf("write_unconfirmed", "服务器未返回有效的清理数量，请先在 WebUI 核对传输任务")
	}
	after, err := listJobs(c, nil)
	if err != nil {
		return nil, cli.Errorf("write_unconfirmed", "清理后无法回读传输任务，请先在 WebUI 核对: %v", err)
	}
	// 清理期间可能有其他任务结束，仅核验清理前已结束的记录。
	for _, job := range after {
		if ids[job.ID] {
			return nil, cli.Errorf("write_unconfirmed", "回读时仍有待清理记录，请先在 WebUI 核对传输任务")
		}
	}
	result["removed"] = *ack.Removed
	result["changed"] = *ack.Removed > 0
	return result, nil
}
