package aliyunpan

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

func get(c *api.Client, endpoint string, query url.Values, data any) error {
	return request(c, http.MethodGet, endpoint, query, nil, data)
}

func post(c *api.Client, endpoint string, payload, data any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	err = request(c, http.MethodPost, endpoint, nil, bytes.NewReader(body), data)
	var failure *cli.Error
	if errors.As(err, &failure) && (failure.Code == "request_failed" || failure.Code == "invalid_response") {
		return cli.Errorf("write_unconfirmed", "无法确认 /api/%s 的执行结果，请先在 WebUI 核对传输任务: %v", endpoint, err)
	}
	return err
}

func request(c *api.Client, method, endpoint string, query url.Values, body io.Reader, data any) error {
	resp, err := c.Do(method, endpoint, query, body)
	if err != nil {
		return cli.Errorf("request_failed", "请求阿里云盘 WebUI 失败: %v", err)
	}
	defer resp.Body.Close()
	if method == http.MethodPost && resp.StatusCode >= 500 {
		return cli.Errorf("write_unconfirmed", "提交 /api/%s 时服务返回 %d，请先在 WebUI 核对传输任务", endpoint, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return apiError(endpoint, resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return cli.Errorf("request_failed", "读取阿里云盘 WebUI 响应失败: %v", err)
	}
	// WebUI 在云盘账号未登录、上游出错时也返回 HTTP 200。
	var result struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Code == nil {
		return cli.Errorf("invalid_response", "阿里云盘 WebUI 响应格式错误")
	}
	if *result.Code != 0 {
		return apiError(endpoint, *result.Code)
	}
	if json.Unmarshal(result.Data, data) != nil {
		return cli.Errorf("invalid_response", "阿里云盘 /api/%s 响应数据格式错误", endpoint)
	}
	return nil
}

func apiError(endpoint string, code int) error {
	if endpoint == downloadEndpoint {
		switch code {
		case http.StatusForbidden:
			return cli.Errorf("permission_denied", "服务器拒绝下载，请检查 WebUI 允许访问的目录是否包含 %s", downloadDir)
		case http.StatusBadRequest:
			return cli.Errorf("api_error", "服务器拒绝下载请求，请核对云盘路径及服务器目录 %s 的写入权限", downloadDir)
		}
	}
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return cli.Errorf("auth_failed", "阿里云盘 WebUI 鉴权失败，请检查 aliyunpan.token")
	case http.StatusNotFound:
		return cli.Errorf("not_found", "未找到指定路径或 /api/%s 接口，请核对路径和 aliyunpan.host", endpoint)
	case 1001:
		return cli.Errorf("not_logged_in", "请先在 WebUI 中登录阿里云盘账号")
	case 1002:
		return cli.Errorf("api_error", "阿里云盘上游接口调用失败，请核对路径和网盘账号状态（1002）")
	default:
		return cli.Errorf("api_error", "阿里云盘 /api/%s 请求失败，错误码 %d", endpoint, code)
	}
}
