package main

import (
	"context"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/backup"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/busyoGG/hoyo-center/internal/desktop"
	"github.com/busyoGG/hoyo-center/internal/launch"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
func run(args []string) (int, error) {
	// Help/version never migrate data. All operational entry points share storage.
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "--version") {
		if args[0] == "--version" {
			fmt.Println("Hoyo Center 0.1.0 (Go + MyGo)")
		} else {
			fmt.Println("Hoyo Center — native Go + MyGo desktop\nUsage: hoyo-center [LEGACY_DATA_DIRECTORY]\n       hoyo-center --launch GAME [--profile ID]\n       hoyo-center --shader-prewarm --help\nStorage: ~/.cache/hoyo_center")
		}
		return 0, nil
	}
	legacy := ""
	if len(args) == 1 && !strings.HasPrefix(args[0], "-") {
		legacy = args[0]
	}
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--data-dir" {
			legacy = args[i+1]
		}
	}
	if legacy == "" {
		if exe, e := os.Executable(); e == nil {
			legacy = filepath.Dir(exe)
		}
	}
	root, err := apppaths.Prepare(legacy)
	if err != nil {
		return 1, fmt.Errorf("统一应用存储目录：%w", err)
	}
	lease, err := apppaths.AcquireLease(root)
	if err != nil {
		return 1, err
	}
	defer lease.Close()
	if backup.Pending(root) {
		if err = lease.Exclusive(); err != nil {
			return 1, err
		}
		err = backup.Recover(root)
		lease.Shared()
		if err != nil {
			return 1, err
		}
	}
	args = append([]string(nil), args...)
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--data-dir" {
			args[i+1] = root
		}
	}

	if len(args) > 0 && args[0] == "--shader-prewarm" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := shader.CLI(ctx, args[1:], os.Stdout); err != nil {
			return 1, err
		}
		return 0, nil
	}
	// Internal launch services and shortcuts must branch before initializing MyGo.
	if handled, code, err := launch.HandleArgs(args, root, shader.ConfigureManager); handled {
		return code, err
	}
	if len(args) > 1 {
		return 2, fmt.Errorf("只接受一个旧数据目录；快捷方式请使用 --launch")
	}
	app, err := desktop.New(root)
	if err != nil {
		return 1, err
	}
	app.MaintenanceLease = lease
	desktop.WireFeatures(app)
	if err = app.Run(); err != nil {
		return 1, err
	}
	return 0, nil
}
