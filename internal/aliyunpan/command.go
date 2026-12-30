package aliyunpan

import (
	"errors"
	"flag"
	"io"
	"path"
	"strings"

	"gearbox/internal/api"
	"gearbox/internal/cli"
)

const (
	fileUsage = "gearbox aliyunpan file --list [--path <目录>] | gearbox aliyunpan file --download <云盘绝对路径>"
	taskUsage = "gearbox aliyunpan task --list | gearbox aliyunpan task --clear [--dry-run]"
	Usage     = fileUsage + " | " + taskUsage
)

func Run(args []string) (any, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return map[string]any{"usage": Usage, "modules": map[string]string{
			"file": "浏览云盘文件和目录，提交服务器下载任务。运行 gearbox aliyunpan file --help",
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
		},
		"result":          "--list 返回数组，包含 index、file_id、name、path、is_folder、size（字节）和 updated_at。空目录返回 []",
		"index":           "CLI 为本次列表从 1 开始连续编号，跨页累加。浏览或下载时使用该序号对应的 path",
		"download_result": "返回 job_id、state、path 和 save_to。用 gearbox aliyunpan task --list 按 job_id 核对进度，completed 表示已完成",
		"examples": []string{
			"gearbox aliyunpan file --list",
			`gearbox aliyunpan file --list --path "/电影"`,
			`gearbox aliyunpan file --download "/电影/示例.mp4"`,
		},
	}
}

func runFile(args []string) (any, error) {
	var list bool
	var dir, source string
	flags := flag.NewFlagSet("gearbox aliyunpan file", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolFunc("list", "", func(s string) error {
		if list || s != "true" {
			return errors.New("请指定一次 --list")
		}
		list = true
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
	flags.Func("download", "", func(s string) error {
		if source != "" {
			return errors.New("一次只能下载一个文件或目录")
		}
		s = strings.TrimSuffix(s, "/")
		if !path.IsAbs(s) || strings.Contains(s, `\`) || path.Clean(s) != s {
			return errors.New("--download 需要一个文件或子目录的完整云盘路径")
		}
		// 服务端会将尾部只有空格的根路径也识别为整盘下载。
		if path.Clean(strings.TrimSpace(s)) == "/" {
			return errors.New("--download 请指定具体文件或子目录")
		}
		source = s
		return nil
	})
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return fileHelp(), nil
	} else if err != nil {
		return nil, cli.Errorf("invalid_argument", "%v，请运行 gearbox aliyunpan file --help", err)
	}
	listOnly := list && source == ""
	downloadOnly := source != "" && !list && dir == ""
	if flags.NArg() != 0 || (!listOnly && !downloadOnly) {
		return nil, cli.Errorf("invalid_argument", "用法为 %s", fileUsage)
	}
	c, err := api.New("aliyunpan")
	if err != nil {
		return nil, err
	}
	if source != "" {
		return download(c, source)
	}
	if dir == "" {
		dir = "/"
	}
	return listFiles(c, dir)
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
	flags.BoolFunc("dry-run", "", func(s string) error {
		if dryRun || s != "true" {
			return errors.New("--dry-run 只能指定一次，且不能关闭")
		}
		dryRun = true
		return nil
	})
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
