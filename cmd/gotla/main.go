// Command gotla validates and binds existing TLA+ projects.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/bind"
	"github.com/korya/gotla/internal/cli"
	"github.com/korya/gotla/internal/config"
	"github.com/korya/gotla/internal/files"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/report"
	"github.com/korya/gotla/internal/resolve"
)

func run() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	loader := load.Loader{Read: files.Read, Parse: parser.Parse, Standard: resolve.Standard}
	op := project.Operations{Load: loader.Load, Read: files.Read, Resolve: resolve.Project, ParseConfig: config.Parse, Bind: bind.Model}
	c := cli.CLI{Validate: op.Validate, Check: op.Check, Write: report.Write}
	return c.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

func main() { os.Exit(run()) }
