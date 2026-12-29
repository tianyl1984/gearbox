// Package update manages the installed Gearbox CLI and its companion Skill.
package update

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"go.yaml.in/yaml/v3"
)

const unknown = "unknown"

var releaseTag = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

type Versions struct {
	CLI   string `json:"cli"`
	Skill string `json:"skill"`
}

// A standalone CLI must be able to report its own version before registration.
func Current(version string) Versions {
	_, skill, err := installedSkill()
	if err != nil {
		skill = unknown
	}
	return Versions{version, skill}
}

func installedSkill() (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	record := filepath.Join(home, ".config", "gearbox", "install.json")
	data, err := os.ReadFile(record)
	if err != nil {
		return "", "", err
	}
	var install struct {
		Dir string `json:"skill_dir"`
	}
	if err := json.Unmarshal(data, &install); err != nil {
		return "", "", fmt.Errorf("%s 格式错误: %w", record, err)
	}
	dir := filepath.Clean(install.Dir)
	if !filepath.IsAbs(dir) || filepath.Base(dir) != "gearbox" {
		return "", "", fmt.Errorf("%s 中的 skill_dir 必须是 gearbox 目录的绝对路径", record)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", "", err
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("%s 必须是实际目录", dir)
	}
	for _, reserved := range []string{home, filepath.Dir(record)} {
		if other, err := os.Stat(reserved); err == nil && os.SameFile(info, other) {
			return "", "", fmt.Errorf("不能将用户目录或配置目录作为 Skill 目录")
		}
	}
	version, err := skillVersion(dir)
	return dir, version, err
}

func skillVersion(dir string) (string, error) {
	path := filepath.Join(dir, "SKILL.md")
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return "", fmt.Errorf("%s 不是有效的 Skill 文档", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	header, ok := bytes.CutPrefix(data, []byte("---\n"))
	header, _, closed := bytes.Cut(append(header, '\n'), []byte("\n---\n"))
	if !ok || !closed {
		return "", fmt.Errorf("%s 缺少 YAML 头部", path)
	}
	var doc struct {
		Name     string
		Metadata struct {
			Version string
		}
	}
	if err := yaml.Unmarshal(header, &doc); err != nil {
		return "", fmt.Errorf("%s 格式错误: %w", path, err)
	}
	if doc.Name != "gearbox" {
		return "", fmt.Errorf("%s 的 name 不是 gearbox", path)
	}
	if !releaseTag.MatchString(doc.Metadata.Version) {
		return unknown, nil
	}
	return doc.Metadata.Version, nil
}
