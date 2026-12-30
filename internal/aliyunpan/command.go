package aliyunpan

import (
	"errors"
	"flag"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

const (
	fileUsage = "gearbox aliyunpan file --list [--path <目录>] | gearbox aliyunpan file --download <云盘绝对路径>" +
		" | gearbox aliyunpan file --rename <云盘绝对路径> --new-name <新名称> [--dry-run]" +
		" | gearbox aliyunpan file --delete <云盘绝对路径> [--delete <云盘绝对路径> ...] [--dry-run]"
	taskUsage = "gearbox aliyunpan task --list | gearbox aliyunpan task --clear [--dry-run]"
	Usage     = fileUsage + " | " + taskUsage
)

func Run(args []string) (any, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return map[string]any{"usage": Usage, "modules": map[string]string{
			"file": "浏览、下载、重命名云盘文件和目录，或移入回收站。运行 gearbox aliyunpan file --help",
			"task": "查看下载任务，清理已结束的上传和下载记录。运行 gearbox aliyunpan task --help",
		}}, nil
	}
	switch args[0] {
	case "file":
		return runFile(args[1:])
	case "task":
		return runTask(args[1:])
	default:
		return nil, cli.Errorf("invalid_argument", "未知 aliyunpan 模块 %q，请运行 gearbox aliyunpan --help", args[0])
	}
}

func fileHelp() any {
	return map[string]any{
		"usage": fileUsage,
		"operations": map[string]string{
			"--list":     "列出当前网盘指定目录下的文件和子目录，自动翻页，不递归",
			"--path":     "仅用于 --list，默认为根目录 /。查看下一级时传入目录的完整 path",
			"--download": "传入一个文件或子目录的云盘绝对路径，后台下载到服务器 " + downloadDir + "，保留目录结构，不强制覆盖已有文件",
			"--rename":   "重命名一个文件或子目录。传入完整云盘路径，并用 --new-name 指定新名称",
			"--new-name": "仅用于 --rename，传入完整新名称（含所需扩展名），省略目录。与 WebUI 一致，去掉首尾空白",
			"--delete":   "将文件或整个子目录移入云盘回收站。每项传一次 --delete 和完整云盘路径，禁止删除根目录",
			"--dry-run":  "预览 --rename 或 --delete，不提交修改。去掉此参数后直接执行",
		},
		"result":          "--list 返回数组，包含 index、file_id、name、path、is_folder、size（字节）和 updated_at。空目录返回 []",
		"index":           "CLI 为本次列表从 1 开始连续编号，跨页累加。浏览、下载、重命名或删除时使用该序号对应的 path",
		"download_result": "返回 job_id、state、path 和 save_to。用 gearbox aliyunpan task --list 按 job_id 核对进度，completed 表示已完成",
		"rename_result":   "返回 file_id、is_folder、old_name、new_name、old_path 和 new_path。预览或名称未变时 changed 为 false",
		"delete_result":   "items 逐项返回 path、file_id、is_folder 和 state。pending 表示预览，trashed 表示已移入回收站，failed 表示失败，unconfirmed 表示需核对",
		"examples": []string{
			"gearbox aliyunpan file --list",
			`gearbox aliyunpan file --list --path "/电影"`,
			`gearbox aliyunpan file --download "/电影/示例.mp4"`,
			`gearbox aliyunpan file --rename "/电影/示例.mp4" --new-name "新版.mp4" --dry-run`,
			`gearbox aliyunpan file --delete "/电影/示例.mp4" --delete "/电影/旧目录" --dry-run`,
		},
	}
}

func runFile(args []string) (any, error) {
	var action, dir, newName string
	var dryRun bool
	var paths []string
	flags := flag.NewFlagSet("gearbox aliyunpan file", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	bindDryRun(flags, &dryRun)
	flags.BoolFunc("list", "", func(s string) error {
		if action != "" || s != "true" {
			return errors.New("--list 只能指定一次，且不能与其他操作同时使用")
		}
		action = "list"
		return nil
	})
	flags.Func("path", "", func(s string) error {
		if dir != "" || strings.TrimSpace(s) == "" || strings.HasPrefix(s, "-") {
			return errors.New("--path 需要一个非空目录路径，且只能指定一次")
		}
		// 网盘允许目录名以空格结尾，保留原始路径。
		dir = s
		return nil
	})
	flags.Func("new-name", "", func(s string) error {
		s = strings.TrimSpace(s)
		if newName != "" || s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\") || !utf8.ValidString(s) {
			return errors.New("--new-name 需要一个有效的新名称，不能包含路径分隔符，且只能指定一次")
		}
		newName = s
		return nil
	})
	for _, name := range []string{"download", "rename", "delete"} {
		flags.Func(name, "", func(s string) error {
			if action != "" && (action != name || name != "delete") {
				return errors.New("一次只能指定一个操作，仅 --delete 可重复")
			}
			p, err := filePath(s)
			if err != nil {
				return err
			}
			action = name
			paths = append(paths, p)
			return nil
		})
	}
	// flag 会把紧跟在 --new-name 后的 --dry-run 当成名称，导致意外提交。
	for i, arg := range args {
		if (arg == "--new-name" || arg == "-new-name") && i+1 < len(args) && strings.HasPrefix(args[i+1], "-") {
			return nil, cli.Errorf("invalid_argument", "缺少新名称。名称以 - 开头时请使用 --new-name=<新名称>")
		}
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return fileHelp(), nil
	} else if err != nil {
		return nil, cli.Errorf("invalid_argument", "%v，请运行 gearbox aliyunpan file --help", err)
	}
	if action == "rename" && newName == "" {
		return nil, cli.Errorf("invalid_argument", "重命名需要用 --new-name 指定新名称，可加 --dry-run 预览")
	}
	if flags.NArg() != 0 || action == "" || (dir != "" && action != "list") ||
		(newName != "" && action != "rename") || (dryRun && action != "delete" && action != "rename") {
		return nil, cli.Errorf("invalid_argument", "用法为 %s", fileUsage)
	}
	if action == "delete" {
		if err := validateDeletePaths(paths); err != nil {
			return nil, err
		}
	}
	c, err := api.New("aliyunpan")
	if err != nil {
		return nil, err
	}
	d := drive{client: c}
	switch action {
	case "download":
		return download(c, paths[0])
	case "rename":
		return d.renameFile(paths[0], newName, dryRun)
	case "delete":
		return d.deleteFiles(paths, dryRun)
	}
	if dir == "" {
		dir = "/"
	}
	return d.listFiles(dir)
}

func filePath(s string) (string, error) {
	s = strings.TrimSuffix(s, "/")
	// 保留文件名首尾空格，但不能让路径规范化后指向根目录或其他条目。
	if !utf8.ValidString(s) || !path.IsAbs(s) || strings.Contains(s, `\`) ||
		path.Clean(s) != s || path.Clean(strings.TrimSpace(s)) == "/" {
		return "", errors.New("请指定文件或子目录的完整云盘路径，不能指定根目录")
	}
	return s, nil
}

func bindDryRun(flags *flag.FlagSet, dryRun *bool) {
	flags.BoolFunc("dry-run", "", func(s string) error {
		if *dryRun || s != "true" {
			return errors.New("--dry-run 只能指定一次，且不能关闭")
		}
		*dryRun = true
		return nil
	})
}

func taskHelp() any {
	return map[string]any{
		"usage": taskUsage,
		"operations": map[string]string{
			"--list":    "仅列出下载任务，最新在前。index 从 1 开始，使用 job_id 跟踪同一任务",
			"--clear":   "与 WebUI 一致，清理所有已完成、失败或已取消的上传和下载记录，保留文件和未结束的任务",
			"--dry-run": "仅与 --clear 一起使用，返回待清理记录 candidates，不提交清理",
		},
		"result": "列表含文件数、字节进度、速度（字节/秒）、保存目录和创建时间（Unix 毫秒）。清理返回 changed 和实际移除条数 removed",
		"examples": []string{
			"gearbox aliyunpan task --list",
			"gearbox aliyunpan task --clear --dry-run",
			"gearbox aliyunpan task --clear",
		},
	}
}

func runTask(args []string) (any, error) {
	var action string
	var dryRun bool
	flags := flag.NewFlagSet("gearbox aliyunpan task", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, name := range []string{"list", "clear"} {
		flags.BoolFunc(name, "", func(s string) error {
			if action != "" || s != "true" {
				return errors.New("请指定一次 --list 或 --clear")
			}
			action = name
			return nil
		})
	}
	bindDryRun(flags, &dryRun)
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return taskHelp(), nil
	} else if err != nil {
		return nil, cli.Errorf("invalid_argument", "%v，请运行 gearbox aliyunpan task --help", err)
	}
	if flags.NArg() != 0 || action == "" || (dryRun && action != "clear") {
		return nil, cli.Errorf("invalid_argument", "用法为 %s", taskUsage)
	}
	c, err := api.New("aliyunpan")
	if err != nil {
		return nil, err
	}
	if action == "clear" {
		return clearTasks(c, dryRun)
	}
	return listDownloads(c)
}
