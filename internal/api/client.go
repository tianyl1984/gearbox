// Package api 为使用 Bearer 令牌的业务提供 HTTP 请求，响应由各业务解析。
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
	cfg, err := config.Load(service)
	if err != nil {
		return nil, cli.Errorf("config_error", "%v", err)
	}
	host := strings.TrimSpace(cfg.Host)
	token := strings.TrimSpace(cfg.Token)
	if host == "" || host == "https://xxx" || token == "" || token == "xxx" {
		return nil, cli.Errorf("config_error", "请在 ~/.config/gearbox/config.json 中填写 %s.host 和 %s.token", service, service)
	}
	base, err := url.Parse(host)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Hostname() == "" ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return nil, cli.Errorf("config_error", "%s.host 应为不带账号、查询参数或片段的 HTTP(S) 地址", service)
	}
	return &Client{base, token, &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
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
