package main

import (
	"fmt"
	"os"
	"path/filepath"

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
	// Internal launch services and shortcuts must branch before initializing MyGo.
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	if handled, code, err := launch.HandleArgs(args, filepath.Dir(exe)); handled {
		return code, err
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(`Hoyo Center — native Go + MyGo desktop
Usage: hoyo-center [DATA_DIRECTORY]
       hoyo-center --launch GAME [--profile ID] [--data-dir DIRECTORY]`)
		return 0, nil
	}
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("Hoyo Center 0.1.0 (Go + MyGo)")
		return 0, nil
	}
	root := ""
	if len(args) > 1 {
		return 2, fmt.Errorf("只接受一个应用数据目录；快捷方式请使用 --launch")
	}
	if len(args) == 1 {
		root = args[0]
	} else {
		exe, err := os.Executable()
		if err != nil {
			return 1, err
		}
		root = filepath.Dir(exe)
	}
	app, err := desktop.New(root)
	if err != nil {
		return 1, err
	}
	desktop.WireFeatures(app)
	if err = app.Run(); err != nil {
		return 1, err
	}
	return 0, nil
}
