package tunnel

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

// Worker 的源地址和下载地址可能带签名，只有 --url 显式输出下载地址。
type task struct {
	ID, Status, Filename, Stage string
	Type, URL, DownloadURL      string
	Transferred, Total          int64
	CreatedAt                   int64
	Size                        *int64
	Error                       string
}

var errorURL = regexp.MustCompile(`(?i)https?://[^\s"']+`)

func (t *task) summary() map[string]any {
	result := map[string]any{
		"task_id": t.ID, "status": t.Status, "filename": t.Filename, "stage": t.Stage,
		"bytes_done": t.Transferred, "bytes_total": t.Total,
	}
	if t.Size != nil && t.Status == "success" {
		result["size"] = *t.Size
	}
	if t.Error != "" {
		result["error"] = errorURL.ReplaceAllString(t.Error, "[地址已省略]")
	}
	return result
}

type response struct {
	Task       *task
	List       []task
	NextCursor *string
	OK         bool
	Error      json.RawMessage
}

func post(c *api.Client, method string, payload any) (*response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(http.MethodPost, method, nil, bytes.NewReader(body))
	if err != nil {
		return nil, requestError(method, "request_failed", "请求文件中转服务失败，请检查服务地址和网络")
	}
	defer resp.Body.Close()
	code := resp.StatusCode
	if code == http.StatusOK {
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, requestError(method, "request_failed", "读取中转服务响应失败")
		}
		var result response
		if json.Unmarshal(data, &result) != nil {
			return nil, requestError(method, "invalid_response", "中转服务响应格式错误")
		}
		// Worker 在 HTTP 200 下也可能返回数字错误码或中文业务错误。
		if len(result.Error) == 0 {
			return &result, nil
		}
		var message string
		if json.Unmarshal(result.Error, &message) == nil && message == "任务不存在" {
			return nil, cli.Errorf("not_found", "中转任务不存在")
		}
		if json.Unmarshal(result.Error, &code) != nil {
			return nil, cli.Errorf("api_error", "中转服务拒绝 /api/%s 请求，请核对参数", method)
		}
	}
	switch code {
	case http.StatusFound, http.StatusUnauthorized, http.StatusForbidden:
		return nil, cli.Errorf("auth_failed", "文件中转服务鉴权失败，请检查 tunnel.token")
	case http.StatusNotFound:
		return nil, cli.Errorf("api_error", "找不到 /api/%s 接口，请检查 tunnel.host 和 Worker 版本", method)
	default:
		return nil, requestError(method, "api_error", "中转服务 /api/%s 请求失败，错误码 %d", method, code)
	}
}

func requestError(method, code, format string, args ...any) error {
	if method == "taskSubmit" || method == "taskDelete" {
		code = "write_unconfirmed"
		format += "，操作可能已生效，请先核对中转任务"
	}
	return cli.Errorf(code, format, args...)
}

func getTask(c *api.Client, id string) (*task, error) {
	result, err := post(c, "taskGet", map[string]string{"taskId": id})
	if err != nil {
		return nil, err
	}
	if result.Task == nil || result.Task.ID != id {
		return nil, cli.Errorf("invalid_response", "中转服务返回的任务 ID 与请求不一致")
	}
	if err := result.Task.validate(); err != nil {
		return nil, err
	}
	return result.Task, nil
}

func (t *task) validate() error {
	if !taskIDPattern.MatchString(t.ID) || t.Transferred < 0 || t.Total < 0 || (t.Size != nil && *t.Size < 0) {
		return cli.Errorf("invalid_response", "中转服务返回的任务 ID 或字节数无效")
	}
	switch t.Status {
	case "queued", "dispatched", "running", "success", "failed", "canceled":
		return nil
	default:
		return cli.Errorf("invalid_response", "中转服务返回的任务状态无效")
	}
}

func listTasks(c *api.Client) ([]map[string]any, error) {
	query := struct {
		Limit  int    `json:"limit"`
		Cursor string `json:"cursor,omitempty"`
	}{Limit: 200}
	tasks := []map[string]any{}
	seen := make(map[string]bool)
	for {
		page, err := post(c, "taskList", query)
		if err != nil {
			return nil, err
		}
		if page.List == nil || len(page.List) > query.Limit || (query.Cursor != "" && page.NextCursor == nil) {
			return nil, cli.Errorf("invalid_response", "中转任务列表格式错误")
		}
		for _, t := range page.List {
			if err := t.validate(); err != nil {
				return nil, err
			}
			if seen[t.ID] {
				return nil, cli.Errorf("invalid_response", "中转任务列表包含重复 ID，请重新查询")
			}
			seen[t.ID] = true
			item := t.summary()
			item["index"] = len(tasks) + 1
			item["type"] = t.Type
			item["created_at"] = t.CreatedAt
			tasks = append(tasks, item)
		}
		// 旧版 Worker 仅返回最近 200 条，没有 nextCursor，满页时无法判断是否还有历史任务。
		if page.NextCursor == nil {
			if len(page.List) == query.Limit {
				return nil, cli.Errorf("api_error", "中转服务返回了 200 条任务，无法确认列表是否完整，请升级 Worker 以支持分页")
			}
			return tasks, nil
		}
		if *page.NextCursor == "" {
			return tasks, nil
		}
		if len(page.List) == 0 || *page.NextCursor == query.Cursor {
			return nil, cli.Errorf("invalid_response", "中转任务列表的分页游标无效")
		}
		query.Cursor = *page.NextCursor
	}
}

func add(c *api.Client, source string) (any, error) {
	result, err := post(c, "taskSubmit", map[string]string{"type": "url", "url": source})
	if err != nil {
		return nil, err
	}
	if result.Task == nil || !taskIDPattern.MatchString(result.Task.ID) {
		return nil, cli.Errorf("write_unconfirmed", "未返回有效的中转任务 ID，请先在中转服务中核对")
	}
	id := result.Task.ID
	t, err := getTask(c, id)
	if err != nil {
		return nil, cli.Errorf("write_unconfirmed", "无法回读中转任务 %s，请先用 --status 核对。%v", id, err)
	}
	if (t.Type != "" && t.Type != "url") || (t.URL != "" && t.URL != source) {
		return nil, cli.Errorf("write_unconfirmed", "回读的中转任务 %s 与提交内容不一致，请先核对", id)
	}
	return t.summary(), nil
}

func deleteTask(c *api.Client, t *task, dryRun bool) (any, error) {
	result := map[string]any{
		"action": "delete", "task_id": t.ID, "filename": t.Filename, "status": t.Status,
		"dry_run": dryRun, "changed": false,
	}
	if dryRun {
		return result, nil
	}
	ack, err := post(c, "taskDelete", map[string]string{"taskId": t.ID})
	if err != nil {
		return nil, err
	}
	if !ack.OK {
		return nil, cli.Errorf("write_unconfirmed", "中转服务未确认删除任务 %s，请先用 --status 核对", t.ID)
	}
	_, err = getTask(c, t.ID)
	var failure *cli.Error
	if !errors.As(err, &failure) || failure.Code != "not_found" {
		return nil, cli.Errorf("write_unconfirmed", "无法确认中转任务 %s 已删除，请先用 --status 核对", t.ID)
	}
	result["changed"] = true
	return result, nil
}
