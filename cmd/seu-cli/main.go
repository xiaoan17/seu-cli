package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/xiaoan17/seu-cli/native"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := native.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}
