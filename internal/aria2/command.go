package aria2

import (
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gearbox/internal/cli"
)

const Usage = "gearbox aria2 --add <下载地址> | gearbox aria2 --torrent <本地种子文件>" +
	" | gearbox aria2 --list | gearbox aria2 --status <GID> | gearbox aria2 --clear [--dry-run]"

func help() any {
	return map[string]any{
		"usage": Usage,
		"operations": map[string]string{
			"--add":     "提交一个 HTTP、HTTPS、FTP 或磁力链接，在 aria2 服务器的默认目录下载",
			"--torrent": "上传一个本地 .torrent 文件，在 aria2 服务器的默认目录下载",
			"--list":    "列出活动、等待（含暂停）和已停止的任务。index 从 1 开始，用 gid 跟踪同一任务",
			"--status":  "用完整的 16 位十六进制 GID 查询单个任务",
			"--clear":   "只清理状态为 complete 的记录，保留下载文件、做种中、失败和已移除等其他任务",
			"--dry-run": "仅与 --clear 一起使用，返回待清理的 candidates，不提交清理",
		},
		"config": "aria2.host 填 HTTP(S) JSON-RPC 地址，例如 http://127.0.0.1:6800/jsonrpc。aria2.token 填 RPC 密钥，未启用时留空",
		"result": "新增后回读任务。gid 为任务 ID，status 为状态，bytes_done 和 bytes_total 表示字节进度，speed 单位为字节/秒。磁力链接可用 followed_by 追踪后续任务",
		"examples": []string{
			`gearbox aria2 --add "https://example.com/file.zip"`,
			`gearbox aria2 --torrent "./示例.torrent"`,
			"gearbox aria2 --list",
			"gearbox aria2 --status 0123456789abcdef",
			"gearbox aria2 --clear --dry-run",
			"gearbox aria2 --clear",
		},
	}
}

func Run(args []string) (any, error) {
	var action, value string
	var dryRun bool
	flags := flag.NewFlagSet("gearbox aria2", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, name := range []string{"add", "torrent", "status"} {
		flags.Func(name, "", func(s string) error {
			if action != "" || strings.TrimSpace(s) == "" || strings.HasPrefix(s, "-") {
				return errors.New("请指定一个操作和对应的参数")
			}
			action, value = name, s
			return nil
		})
	}
	for _, name := range []string{"list", "clear"} {
		flags.BoolFunc(name, "", func(s string) error {
			if action != "" || s != "true" {
				return errors.New("一次只能指定一个操作")
			}
			action = name
			return nil
		})
	}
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
	// flag 的原始错误可能包含签名下载地址。
	if err != nil || flags.NArg() != 0 || action == "" || (dryRun && action != "clear") {
		return nil, cli.Errorf("invalid_argument", "用法为 %s", Usage)
	}

	var torrent []byte
	switch action {
	case "add":
		value = strings.TrimSpace(value)
		if !validURI(value) {
			return nil, cli.Errorf("invalid_argument", "请提供 HTTP、HTTPS、FTP 或磁力链接")
		}
	case "torrent":
		info, err := os.Stat(value)
		if !strings.EqualFold(filepath.Ext(value), ".torrent") || err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, cli.Errorf("invalid_argument", "请指定非空的本地 .torrent 文件")
		}
		torrent, err = os.ReadFile(value)
		if err != nil {
			return nil, cli.Errorf("invalid_argument", "无法读取本地种子文件，请检查路径和权限")
		}
	case "status":
		value = strings.ToLower(strings.TrimSpace(value))
		if !gidPattern.MatchString(value) {
			return nil, cli.Errorf("invalid_argument", "请提供完整的 16 位十六进制 GID")
		}
	}

	c, err := newClient()
	if err != nil {
		return nil, err
	}
	switch action {
	case "add":
		return c.add("addUri", []string{value})
	case "torrent":
		// encoding/json 会将 []byte 编码为 addTorrent 所需的 Base64 字符串。
		return c.add("addTorrent", torrent)
	case "status":
		return c.status(value)
	case "clear":
		return c.clear(dryRun)
	default:
		return c.list()
	}
}

func validURI(s string) bool {
	u, err := url.Parse(s)
	if err != nil || strings.ContainsAny(s, "\r\n\t") {
		return false
	}
	switch u.Scheme {
	case "http", "https", "ftp":
		return u.Hostname() != ""
	case "magnet":
		return u.Opaque == "" && u.Host == "" && u.Path == "" && u.Query().Get("xt") != ""
	}
	return false
}
