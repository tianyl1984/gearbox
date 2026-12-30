package aliyunpan

import (
	"net/url"
	"regexp"
	"strings"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

const (
	downloadDir      = "/data/a1550caff46f42c2847572695905039b"
	downloadEndpoint = "transfer/download"
)

var jobIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type downloadResult struct {
	JobID  string `json:"job_id"`
	State  string `json:"state"`
	Path   string `json:"path"`
	SaveTo string `json:"save_to"`
}

func download(c *api.Client, source string) (*downloadResult, error) {
	// WebUI 找不到同名条目时会展开通配符，先核对含这些字符的实际路径。
	if strings.ContainsAny(source, "*?") {
		var info struct {
			Path string `json:"path"`
		}
		if err := get(c, "files/info", url.Values{"path": {source}}, &info); err != nil {
			return nil, err
		}
		if info.Path != source {
			return nil, cli.Errorf("not_found", "未找到与下载路径完全匹配的文件或目录")
		}
	}

	payload := map[string]any{
		"panPaths": []string{source}, "saveTo": downloadDir, "isOverwrite": false,
	}
	var submitted struct {
		ID string `json:"id"`
	}
	if err := post(c, downloadEndpoint, payload, &submitted); err != nil {
		return nil, err
	}
	if !jobIDPattern.MatchString(submitted.ID) {
		return nil, cli.Errorf("write_unconfirmed", "服务器未返回有效的下载任务 ID，请先在 WebUI 核对任务")
	}

	var job transferJob
	if err := get(c, jobsEndpoint+"/"+submitted.ID, nil, &job); err != nil {
		return nil, cli.Errorf("write_unconfirmed", "无法回读下载任务 %s，请先在 WebUI 核对: %v", submitted.ID, err)
	}
	if job.ID != submitted.ID || job.Type != "download" || job.SaveTo != downloadDir || job.State == "" {
		return nil, cli.Errorf("write_unconfirmed", "下载任务 %s 回读结果与预期不一致，请先在 WebUI 核对", submitted.ID)
	}
	if job.State == "failed" || job.State == "canceled" {
		return nil, cli.Errorf("download_failed", "下载任务 %s 状态为 %s，请在 WebUI 查看详情", job.ID, job.State)
	}
	return &downloadResult{JobID: job.ID, State: job.State, Path: source, SaveTo: job.SaveTo}, nil
}
