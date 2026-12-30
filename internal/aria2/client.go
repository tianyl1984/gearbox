package aria2

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

type client struct {
	endpoint string
	token    string
	http     *http.Client
}

func newClient() (*client, error) {
	u, token, err := api.LoadService("aria2")
	if err != nil {
		return nil, err
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/jsonrpc"
	}
	return &client{u.String(), token, api.NewHTTPClient()}, nil
}

type rpcResponse struct {
	Version string          `json:"jsonrpc"`
	ID      string          `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *client) call(method string, result any, params ...any) error {
	if c.token != "" {
		params = append([]any{"token:" + c.token}, params...)
	}
	const id = "gearbox"
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "aria2." + method, "params": params,
	})
	if err != nil {
		return err
	}
	resp, err := c.http.Post(c.endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return cli.Errorf("request_failed", "请求 aria2 失败，请核对 aria2.host 和网络连接")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return cli.Errorf("auth_failed", "aria2 鉴权失败，请检查 aria2.token")
	case http.StatusOK, http.StatusBadRequest:
		// aria2 在 RPC 失败时也会返回 HTTP 400，需解析 error 才能区分原因。
	default:
		if resp.StatusCode >= 500 {
			return cli.Errorf("request_failed", "aria2.%s 返回 HTTP %d，请核对服务状态", method, resp.StatusCode)
		}
		return cli.Errorf("api_error", "aria2.%s 返回 HTTP %d，请核对 aria2.host 和服务状态", method, resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return cli.Errorf("request_failed", "读取 aria2 响应失败")
	}
	var reply rpcResponse
	if json.Unmarshal(raw, &reply) != nil || reply.Version != "2.0" || reply.ID != id {
		return cli.Errorf("invalid_response", "aria2.%s 响应格式错误，请核对 JSON-RPC 地址", method)
	}
	if e := reply.Error; e != nil {
		// 原始 RPC 错误可能包含链接或密钥，只输出已知原因和错误码。
		switch {
		case strings.EqualFold(e.Message, "Unauthorized"):
			return cli.Errorf("auth_failed", "aria2 鉴权失败，请检查 aria2.token")
		case method == "addTorrent" && e.Message == "Bencode decoding failed":
			return cli.Errorf("invalid_argument", "aria2 无法解析种子，请检查 .torrent 文件是否完整")
		case method == "addUri" && e.Message == "No URI to download.":
			return cli.Errorf("invalid_argument", "aria2 无法识别下载地址，请检查链接是否完整")
		case strings.HasPrefix(e.Message, "GID ") && strings.Contains(e.Message, "not found"):
			return cli.Errorf("not_found", "未找到 aria2 任务，请用 gearbox aria2 --list 核对 GID")
		default:
			return cli.Errorf("api_error", "aria2.%s 请求失败，RPC 错误码 %d", method, e.Code)
		}
	}
	if resp.StatusCode != http.StatusOK || bytes.Equal(reply.Result, []byte("null")) || json.Unmarshal(reply.Result, result) != nil {
		return cli.Errorf("invalid_response", "aria2.%s 响应数据格式错误", method)
	}
	return nil
}

// 写入缺少可靠响应时不自动重试，避免重复提交下载。
func (c *client) write(method string, param any) (string, error) {
	var result string
	err := c.call(method, &result, param)
	var failure *cli.Error
	if errors.As(err, &failure) && (failure.Code == "request_failed" || failure.Code == "invalid_response") {
		return "", cli.Errorf("write_unconfirmed", "无法确认 aria2.%s 的结果，请先用 gearbox aria2 --list 核对任务。%v", method, err)
	}
	return result, err
}
