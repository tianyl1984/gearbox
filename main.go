package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"

	"gearbox/internal/aliyunpan"
	"gearbox/internal/aria2"
	"gearbox/internal/cli"
	"gearbox/internal/driller"
	"gearbox/internal/tunnel"
	"gearbox/internal/update"
)

// 发布时由 Go 链接器写入 Tag。
var version = "dev"

func main() {
	os.Exit(execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func execute(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	result, err := run(args, stdin)
	if err == nil {
		err = writeJSON(stdout, result)
	}
	if err != nil {
		var failure *cli.Error
		if !errors.As(err, &failure) {
			failure = cli.Errorf("internal_error", "%v", err)
		}
		_ = writeJSON(stderr, failure)
		return 1
	}
	return 0
}

func writeJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(value)
}

func run(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return map[string]string{"usage": "gearbox --version | gearbox update | " + driller.Usage + " | " + aliyunpan.Usage + " | " + aria2.Usage + " | " + tunnel.Usage}, nil
	}

	// 每个业务自行解析剩余参数，模块层级由业务决定。
	switch args[0] {
	case "--version", "update":
		if len(args) != 1 {
			return nil, cli.Errorf("invalid_argument", "gearbox %s 不接受其他参数", args[0])
		}
		if args[0] == "--version" {
			return update.Current(version), nil
		}
		return update.Run(version)
	case "driller":
		return driller.Run(args[1:], stdin)
	case "aliyunpan":
		return aliyunpan.Run(args[1:])
	case "aria2":
		return aria2.Run(args[1:])
	case "tunnel":
		return tunnel.Run(args[1:])
	default:
		return nil, cli.Errorf("invalid_argument", "未知业务 %q，请运行 gearbox --help", args[0])
	}
}
