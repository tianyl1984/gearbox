package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	repository  = "tianyl1984/gearbox"
	latestURL   = "https://api.github.com/repos/" + repository + "/releases/latest"
	downloadURL = "https://github.com/" + repository + "/releases/download/"
	maxSize     = 64 << 20
)

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func get(client *http.Client, url string, limit int64) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("下载文件超出大小限制")
	}
	return data, err
}

func latest(client *http.Client) (release, error) {
	var r release
	data, err := get(client, latestURL, 2<<20)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil || !releaseTag.MatchString(r.Tag) {
		return r, fmt.Errorf("无效的 GitHub Release 信息")
	}
	return r, nil
}

// Pin both downloads to the tag from one API response.
func (r release) download(client *http.Client, name string) (*zip.Reader, error) {
	for _, asset := range r.Assets {
		if asset.Name != name {
			continue
		}
		data, err := get(client, downloadURL+r.Tag+"/"+name, maxSize)
		if err != nil {
			return nil, err
		}
		if asset.Digest != "" && asset.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(data)) {
			return nil, fmt.Errorf("%s 的 SHA-256 校验失败", name)
		}
		return zip.NewReader(bytes.NewReader(data), int64(len(data)))
	}
	return nil, fmt.Errorf("Release %s 中找不到 %s", r.Tag, name)
}

func unpackCLI(z *zip.Reader, dir, binary string) error {
	if len(z.File) != 1 || z.File[0].Name != binary {
		return fmt.Errorf("CLI 压缩包应仅包含 %s", binary)
	}
	return extract(z.File[0], filepath.Join(dir, binary), 0755)
}

func unpackSkill(z *zip.Reader, dir string) error {
	remaining := uint64(maxSize)
	for _, file := range z.File {
		name, ok := strings.CutPrefix(file.Name, "gearbox/")
		if !ok || strings.ContainsAny(name, `\:`) {
			return fmt.Errorf("Skill 压缩包包含无效路径 %q", file.Name)
		}
		if name == "" && file.Mode().IsDir() {
			continue
		}
		name = strings.TrimSuffix(name, "/")
		if name == "." || path.Clean(name) != name || !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("Skill 压缩包包含无效路径 %q", file.Name)
		}
		if file.Mode().IsDir() {
			continue
		}
		if file.UncompressedSize64 > remaining {
			return fmt.Errorf("Skill 解压内容过大")
		}
		remaining -= file.UncompressedSize64
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if strings.HasSuffix(name, ".sh") {
			mode = 0755
		}
		if err := extract(file, target, mode); err != nil {
			return err
		}
	}
	return nil
}

func extract(file *zip.File, target string, mode os.FileMode) error {
	if !file.Mode().IsRegular() || file.UncompressedSize64 > maxSize {
		return fmt.Errorf("无效的压缩包文件 %q", file.Name)
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
