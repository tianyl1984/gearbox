// Package tunnel 通过文件中转 Worker 管理下载任务。
package tunnel

import (
	"errors"
	"flag"
	"io"
	"net/url"
	"regexp"
	"strings"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

const Usage = "gearbox tunnel --add <HTTP(S) 地址> | gearbox tunnel --list | gearbox tunnel --status <任务 ID>" +
	" | gearbox tunnel --url <任务 ID> | gearbox tunnel --download <任务 ID> [--output <本地文件路径>]" +
	" | gearbox tunnel --delete <任务 ID> [--dry-run]"

var taskIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

func help() any {
	return map[string]any{
		"usage": Usage,
		"operations": map[string]string{
			"--add":      "提交一个 HTTP(S) 地址，回读一次并返回 task_id 和状态，不等待任务完成",
			"--list":     "自动翻页列出所有中转任务，最新在前。index 从 1 开始，created_at 为 Unix 毫秒，后续操作使用 task_id",
			"--status":   "按 task_id 查询状态、阶段、字节进度和失败原因",
			"--url":      "获取成功任务的文件直链 download_url",
			"--download": "将成功任务的文件下载到本机，默认保存在当前目录，不覆盖已有文件",
			"--output":   "仅与 --download 一起使用，指定含文件名的本地路径",
			"--delete":   "删除任务记录并回读核对。服务会尝试取消在途任务，保留已上传的文件",
			"--dry-run":  "仅与 --delete 一起使用，预览将删除的任务，不提交删除",
		},
		"config": "tunnel.host 填文件中转 Worker 地址，tunnel.token 填 API 令牌，省略 Bearer 前缀",
		"result": "queued、dispatched、running 时可继续查询。bytes_done 和 bytes_total 表示当前阶段的字节进度。success 后可取直链或下载，failed、canceled 时停止查询",
		"examples": []string{
			`gearbox tunnel --add "https://example.com/file.zip"`,
			"gearbox tunnel --list",
			"gearbox tunnel --status <任务 ID>",
			"gearbox tunnel --url <任务 ID>",
			`gearbox tunnel --download <任务 ID> --output "./示例.zip"`,
			"gearbox tunnel --delete <任务 ID> --dry-run",
		},
	}
}

func Run(args []string) (any, error) {
	var action, value, output string
	var dryRun bool
	flags := flag.NewFlagSet("gearbox tunnel", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, name := range []string{"add", "status", "url", "download", "delete"} {
		flags.Func(name, "", func(s string) error {
			if action != "" {
				return errors.New("一次只能指定一个操作")
			}
			action, value = name, strings.TrimSpace(s)
			return nil
		})
	}
	flags.BoolFunc("list", "", func(s string) error {
		if action != "" || s != "true" {
			return errors.New("--list 只能单独指定一次")
		}
		action = "list"
		return nil
	})
	flags.Func("output", "", func(s string) error {
		if output != "" || strings.TrimSpace(s) == "" || strings.HasPrefix(s, "-") {
			return errors.New("请指定一个本地文件路径")
		}
		output = s
		return nil
	})
	flags.BoolFunc("dry-run", "", func(s string) error {
		if dryRun || s != "true" {
			return errors.New("--dry-run 只能指定一次，且不能关闭")
		}
		dryRun = true
		return nil
	})
	err := flags.Parse(args)
	if len(args) == 0 || errors.Is(err, flag.ErrHelp) {
		return help(), nil
	}
	// 解析错误可能含有带签名的源地址。
	if err != nil || flags.NArg() != 0 || action == "" || (dryRun && action != "delete") || (output != "" && action != "download") {
		return nil, cli.Errorf("invalid_argument", "用法为 %s", Usage)
	}
	if action == "add" {
		if _, ok := httpURL(value); !ok {
			return nil, cli.Errorf("invalid_argument", "请提供有效的 HTTP(S) 下载地址")
		}
	} else if action != "list" && !taskIDPattern.MatchString(value) {
		return nil, cli.Errorf("invalid_argument", "请提供有效的中转任务 ID")
	}

	c, err := api.New("tunnel")
	if err != nil {
		return nil, err
	}
	switch action {
	case "list":
		return listTasks(c)
	case "add":
		return add(c, value)
	}
	t, err := getTask(c, value)
	if err != nil {
		return nil, err
	}
	switch action {
	case "status":
		return t.summary(), nil
	case "delete":
		return deleteTask(c, t, dryRun)
	default:
		return t.download(action == "url", output)
	}
}

func httpURL(s string) (*url.URL, bool) {
	u, err := url.Parse(s)
	return u, err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		!strings.ContainsAny(s, "\r\n\t")
}
