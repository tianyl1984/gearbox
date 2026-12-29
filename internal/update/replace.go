package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
)

type replacement struct {
	target, work, next, backup    string
	original                      os.FileInfo
	backedUp, replaced, committed bool
}

func stage(target, name string) (*replacement, error) {
	original, err := os.Lstat(target)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(filepath.Dir(target), ".gearbox-")
	if err != nil {
		return nil, err
	}
	return &replacement{
		target: target, work: work, original: original,
		next: filepath.Join(work, name), backup: filepath.Join(work, "previous"),
	}, nil
}

func (r *replacement) replace() error {
	if current, err := os.Lstat(r.target); err != nil || !os.SameFile(r.original, current) {
		return fmt.Errorf("下载期间安装目标已变更: %s", r.target)
	}
	// Rename the running Windows executable out of the way before installing.
	if err := os.Rename(r.target, r.backup); err != nil {
		return err
	}
	r.backedUp = true
	if err := os.Rename(r.next, r.target); err != nil {
		return err
	}
	r.replaced = true
	return nil
}

func (r *replacement) restore() error {
	if !r.backedUp {
		return nil
	}
	if r.replaced {
		if err := os.Rename(r.target, r.next); err != nil {
			return fmt.Errorf("回滚失败，已保留备份 %s: %w", r.backup, err)
		}
	}
	if err := os.Rename(r.backup, r.target); err != nil {
		return fmt.Errorf("回滚失败，已保留备份 %s: %w", r.backup, err)
	}
	r.backedUp = false
	return nil
}

func (r *replacement) cleanup() {
	if r.backedUp && !r.committed {
		return // Never delete the only backup after a failed rollback.
	}
	if err := os.RemoveAll(r.work); err == nil || runtime.GOOS != "windows" || !r.committed {
		return
	}
	// Windows may keep the old executable mapped until this process exits.
	// Only cleanup is asynchronous. The new CLI has already verified both versions.
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command",
		"Wait-Process -Id "+strconv.Itoa(os.Getpid())+" -ErrorAction SilentlyContinue; Remove-Item -LiteralPath $env:GEARBOX_OLD_DIR -Recurse -Force")
	cmd.Env = append(os.Environ(), "GEARBOX_OLD_DIR="+r.work)
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}
