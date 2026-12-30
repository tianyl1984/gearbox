package driller

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

type client struct {
	*api.Client
}

func newClient() (*client, error) {
	c, err := api.New("driller")
	if err != nil {
		return nil, err
	}
	return &client{c}, nil
}

func (c *client) post(method string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(http.MethodPost, method, nil, bytes.NewReader(body))
	if err != nil {
		return nil, cli.Errorf("request_failed", "请求 Driller 失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, apiError(method, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, cli.Errorf("request_failed", "读取 Driller 响应失败: %v", err)
	}
	// Worker 鉴权失败时也返回 HTTP 200，响应体为 {"error":302,"location":...}。
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '{' {
		var failure struct {
			Error int `json:"error"`
		}
		if json.Unmarshal(data, &failure) == nil && failure.Error != 0 {
			return nil, apiError(method, failure.Error)
		}
	}
	return data, nil
}

func apiError(method string, code int) error {
	switch code {
	case http.StatusFound, http.StatusUnauthorized, http.StatusForbidden:
		return cli.Errorf("auth_failed", "Driller 鉴权失败，请检查 driller.token")
	case http.StatusNotFound:
		return cli.Errorf("api_error", "找不到 /api/%s 接口，请检查 driller.host", method)
	default:
		return cli.Errorf("api_error", "Driller %s 失败，错误码 %d", method, code)
	}
}

// 写接口只返回 {}，既没有新增的 ID，也没有受影响的行数。
func (c *client) write(method string, payload any) error {
	data, err := c.post(method, payload)
	if err != nil {
		var failure *cli.Error
		if errors.As(err, &failure) && failure.Code == "auth_failed" {
			return err
		}
		return unconfirmed(err)
	}
	var ack map[string]json.RawMessage
	if json.Unmarshal(data, &ack) != nil || ack == nil || len(ack) != 0 {
		return unconfirmed(errors.New("写入响应格式错误"))
	}
	return nil
}

// 搜索保留原始字段，写入前后的校验使用结构化记录。
func listRules[T any](c *client, keyword string) ([]T, error) {
	filter := map[string]string{}
	if keyword != "" {
		filter["matching_condition"] = keyword
	}
	return listRows[T](c, "listRule", filter, "分流规则")
}

func listRows[T any](c *client, method string, filter any, label string) ([]T, error) {
	data, err := c.post(method, filter)
	if err != nil {
		return nil, err
	}
	var rows []T
	if json.Unmarshal(data, &rows) != nil || rows == nil {
		return nil, cli.Errorf("invalid_response", "Driller 响应格式错误，预期为%s数组", label)
	}
	return rows, nil
}
