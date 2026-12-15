// Command gotla validates and checks existing TLA+ projects.
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/korya/gotla/internal/app/check"
	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/bind"
	"github.com/korya/gotla/internal/cli"
	"github.com/korya/gotla/internal/compile"
	"github.com/korya/gotla/internal/config"
	"github.com/korya/gotla/internal/eval"
	"github.com/korya/gotla/internal/files"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/report"
	"github.com/korya/gotla/internal/resolve"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/safety"
	"github.com/korya/gotla/internal/search"
	"github.com/korya/gotla/internal/store"
)

func run() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	loader := load.Loader{Read: files.Read, Parse: parser.Parse, Standard: resolve.Standard}
	op := project.Operations{Load: loader.Load, Read: files.Read, Resolve: resolve.Project, ParseConfig: config.Parse, Bind: bind.Model}
	c := cli.CLI{Validate: op.Validate, Check: check.Operations{Bind: op.Check, Lower: compile.Lower, Explore: explore}.Run, Create: files.Create, Write: report.Write}
	return c.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

func main() { os.Exit(run()) }

func explore(ctx context.Context, p *program.Program, limit uint32) (result.Result, error) {
	worker := eval.New(p)
	predicates := safety.Checks{Code: p, Predicate: worker.Predicate}
	if err := predicates.Before(); err != nil {
		return result.Result{}, err
	}
	visited := store.New(ctx, len(p.Variables), limit)
	out, err := search.Explore(ctx, p, worker, visited, search.Checks{State: predicates.State})
	if errors.Is(err, store.ErrCapacity) {
		return result.Result{Outcome: "incomplete", Cause: "state-limit", Pending: p.Checks}, nil
	}
	return out, err
}
