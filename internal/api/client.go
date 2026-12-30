// Package api 提供服务地址校验、HTTP 客户端和 Bearer 认证请求。
package api

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gearbox/internal/cli"
	"gearbox/internal/config"
)

type Client struct {
	base  *url.URL
	token string
	http  *http.Client
}

func New(service string) (*Client, error) {
	base, token, err := LoadService(service)
	if err != nil {
		return nil, err
	}
	if token == "" || token == "xxx" {
		return nil, cli.Errorf("config_error", "请在 ~/.config/gearbox/config.json 中填写 %s.host 和 %s.token", service, service)
	}
	return &Client{base, token, NewHTTPClient()}, nil
}

// LoadService 只校验地址，令牌是否必填及其传递方式由服务决定。
func LoadService(service string) (*url.URL, string, error) {
	cfg, err := config.Load(service)
	if err != nil {
		return nil, "", cli.Errorf("config_error", "%v", err)
	}
	host := strings.TrimSpace(cfg.Host)
	if host == "" || host == "https://xxx" {
		return nil, "", cli.Errorf("config_error", "请在 ~/.config/gearbox/config.json 中填写 %s.host", service)
	}
	base, err := url.Parse(host)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Hostname() == "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return nil, "", cli.Errorf("config_error", "%s.host 应为不带账号、查询参数或片段的 HTTP(S) 地址", service)
	}
	return base, strings.TrimSpace(cfg.Token), nil
}

func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (c *Client) Do(method, endpoint string, query url.Values, body io.Reader) (*http.Response, error) {
	u := c.base.JoinPath("api", endpoint)
	u.RawQuery = query.Encode()
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}
