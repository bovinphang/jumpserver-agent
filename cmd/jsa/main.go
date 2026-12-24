package main

import (
	"context"
	"github.com/bovinphang/jumpserver-agent-cli/internal/cli"
	"os"
	"os/signal"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	n := cli.Run(ctx, os.Args[1:], version, os.Stdout, os.Stderr)
	stop()
	os.Exit(n)
}
