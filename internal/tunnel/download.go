package tunnel

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gearbox/internal/cli"
)

func (t *task) download(urlOnly bool, output string) (any, error) {
	switch t.Status {
	case "failed", "canceled":
		return nil, cli.Errorf("download_failed", "中转任务 %s 状态为 %s，请用 --status 查看详情", t.ID, t.Status)
	case "success":
	default:
		return nil, cli.Errorf("task_not_ready", "中转任务 %s 状态为 %s，请稍后用 --status 查询", t.ID, t.Status)
	}
	u, ok := httpURL(t.DownloadURL)
	if !ok || u.User != nil {
		return nil, cli.Errorf("invalid_response", "中转任务未返回有效的 HTTP(S) 文件地址")
	}
	if urlOnly {
		return map[string]string{"task_id": t.ID, "filename": t.Filename, "download_url": t.DownloadURL}, nil
	}
	if output == "" {
		output = t.Filename
		if output == "" {
			output = path.Base(u.Path)
			if output == "." || output == "/" {
				output = t.ID
			}
		}
		// 远端只可指定当前目录下的单个文件名，包括在 Windows 上。
		if !filepath.IsLocal(output) || output == "." || strings.ContainsAny(output, "/\\:\x00") {
			return nil, cli.Errorf("invalid_argument", "中转文件名无效，请用 --output 指定本地文件路径")
		}
	}

	n, err := save(t.DownloadURL, output, t.Size)
	if err != nil {
		return nil, err
	}
	return map[string]any{"task_id": t.ID, "path": output, "size": n}, nil
}

func save(address, output string, size *int64) (int64, error) {
	if _, err := os.Lstat(output); err == nil {
		return 0, outputConflict()
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, cli.Errorf("download_failed", "无法访问目标路径，请检查目录和权限")
	}
	tmp, err := os.CreateTemp(filepath.Dir(output), ".gearbox-*.part")
	if err != nil {
		return 0, cli.Errorf("download_failed", "无法创建临时文件，请检查目标目录是否存在且可写")
	}
	defer os.Remove(tmp.Name())
	n, err := fetch(address, tmp)
	closeErr := tmp.Close()
	if err != nil {
		return 0, err
	}
	if closeErr != nil {
		return 0, cli.Errorf("download_failed", "保存文件失败，请检查可用空间")
	}
	if size != nil && n != *size {
		return 0, cli.Errorf("download_failed", "下载文件大小不符，预期 %d 字节，实际 %d 字节", *size, n)
	}
	return n, publish(tmp.Name(), output)
}

func publish(tmp, output string) error {
	// 同目录硬链接只在目标不存在时创建，避免覆盖下载期间新建的文件。
	if err := os.Link(tmp, output); err == nil {
		return nil
	} else if errors.Is(err, os.ErrExist) {
		return outputConflict()
	}

	// exFAT 等文件系统不支持硬链接，改用独占创建并复制已校验的内容。
	src, err := os.Open(tmp)
	if err != nil {
		return cli.Errorf("download_failed", "无法读取下载的临时文件")
	}
	defer src.Close()
	dst, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return outputConflict()
	}
	if err != nil {
		return cli.Errorf("download_failed", "无法创建目标文件，请检查路径和权限")
	}
	_, err = io.Copy(dst, src)
	if closeErr := dst.Close(); err != nil || closeErr != nil {
		os.Remove(output)
		return cli.Errorf("download_failed", "保存文件失败，请检查可用空间")
	}
	return nil
}

func outputConflict() error {
	return cli.Errorf("conflict", "目标文件已存在，请用 --output 指定其他路径")
}

// 直链不带 Worker 的 Bearer 令牌。只限制等待响应头的时间，允许大文件长时间传输。
func fetch(address string, dst io.Writer) (int64, error) {
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return 0, cli.Errorf("invalid_response", "中转服务返回的文件地址无效")
	}
	req.Header.Set("Accept-Encoding", "identity")
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	client := &http.Client{Transport: transport}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return 0, cli.Errorf("download_failed", "连接文件下载地址失败，请检查网络和直链有效期")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, cli.Errorf("download_failed", "文件下载失败，HTTP 状态码 %d", resp.StatusCode)
	}
	n, err := io.Copy(dst, resp.Body)
	if err != nil {
		return 0, cli.Errorf("download_failed", "文件传输中断，请检查网络和本地可用空间")
	}
	return n, nil
}
