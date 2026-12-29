package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"gearbox/internal/cli"
)

type Result struct {
	Changed bool     `json:"changed"`
	Before  Versions `json:"before"`
	After   Versions `json:"after"`
}

func Run(version string) (Result, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return Result{}, cli.Errorf("install_error", "获取 CLI 路径失败: %v", err)
	}
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || len(via) >= 10 {
				return fmt.Errorf("拒绝无效的 GitHub 下载重定向")
			}
			return nil
		},
	}
	return run(client, exe, version)
}

func run(client *http.Client, exe, version string) (Result, error) {
	dir, skill, err := installedSkill()
	if err != nil {
		return Result{}, cli.Errorf("install_error", "请从正式的 Gearbox Skill 目录重新运行安装脚本: %v", err)
	}
	if rel, err := filepath.Rel(dir, exe); err == nil && filepath.IsLocal(rel) {
		return Result{}, cli.Errorf("install_error", "Gearbox CLI 必须安装在 Skill 目录之外")
	}
	before := Versions{version, skill}
	release, err := latest(client)
	if err != nil {
		return Result{}, cli.Errorf("update_error", "查询最新版本失败: %v", err)
	}
	after := Versions{release.Tag, release.Tag}
	if before == after {
		return Result{Before: before, After: before}, nil
	}
	if err := install(client, release, dir, exe); err != nil {
		return Result{}, cli.Errorf("update_error", "更新到 %s 失败: %v", release.Tag, err)
	}
	return Result{Changed: true, Before: before, After: after}, nil
}

func install(client *http.Client, r release, dir, exe string) error {
	// Stage each component beside its target so renames stay on the same volume.
	skill, err := stage(dir, "gearbox")
	if err != nil {
		return err
	}
	defer skill.cleanup()
	binary := "gearbox"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	program, err := stage(exe, binary)
	if err != nil {
		return err
	}
	defer program.cleanup()

	skillZip, err := r.download(client, "gearbox-skill.zip")
	if err != nil {
		return err
	}
	if err := unpackSkill(skillZip, skill.next); err != nil {
		return err
	}
	if v, err := skillVersion(skill.next); err != nil {
		return err
	} else if v != r.Tag {
		return fmt.Errorf("Skill 版本 %s 与目标版本不符", v)
	}
	cliZip, err := r.download(client, fmt.Sprintf("gearbox-%s-%s.zip", runtime.GOOS, runtime.GOARCH))
	if err != nil {
		return err
	}
	if err := unpackCLI(cliZip, program.work, binary); err != nil {
		return err
	}
	if err := verify(program.next, r.Tag, false); err != nil {
		return err
	}

	// A cancelled download should never leave a lock behind.
	lock := filepath.Join(filepath.Dir(dir), ".gearbox-update.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return fmt.Errorf("无法锁定安装目录，请确认没有其他更新任务: %w", err)
	}
	defer os.Remove(lock)
	if err := skill.replace(); err != nil {
		return errors.Join(err, skill.restore())
	}
	if err := program.replace(); err != nil {
		return errors.Join(err, program.restore(), skill.restore())
	}
	if err := verify(exe, r.Tag, true); err != nil {
		return errors.Join(err, program.restore(), skill.restore())
	}
	skill.committed, program.committed = true, true
	return nil
}

func verify(exe, tag string, checkSkill bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, exe, "--version").Output()
	if err != nil {
		return fmt.Errorf("执行 %s --version 失败: %w", exe, err)
	}
	var v Versions
	if json.Unmarshal(data, &v) != nil || v.CLI != tag || (checkSkill && v.Skill != tag) {
		return fmt.Errorf("版本校验失败，期望 %s，实际 CLI %q，Skill %q", tag, v.CLI, v.Skill)
	}
	return nil
}
