// Command reposcope inspects GitHub repositories from the terminal.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/iAbasekeme/RepoScope/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
