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
	Task  *task
	OK    bool
	Error json.RawMessage
}

func post(c *api.Client, method string, payload map[string]string) (*response, error) {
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
	if method != "taskGet" {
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
	t := result.Task
	if t == nil || t.ID != id || t.Transferred < 0 || t.Total < 0 || (t.Size != nil && *t.Size < 0) {
		return nil, cli.Errorf("invalid_response", "中转服务返回的任务 ID 或字节数无效")
	}
	switch t.Status {
	case "queued", "dispatched", "running", "success", "failed", "canceled":
		return t, nil
	default:
		return nil, cli.Errorf("invalid_response", "中转服务返回的任务状态无效")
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
