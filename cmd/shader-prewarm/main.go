// Opt-in entry; never initializes a GUI or edits launch settings.
package main

import (
	"context"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "--shader-prewarm" {
		args = args[1:]
	}
	if e := shader.CLI(ctx, args, os.Stdout); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
