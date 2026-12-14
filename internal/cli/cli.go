// Package cli translates arguments into requests and selects process status.
package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
)

type CLI struct {
	Validate func(context.Context, string) (*resolved.Project, *source.Error)
	Check    func(context.Context, project.Request) (*model.Model, *source.Error)
	Write    func(io.Writer, result.Result, bool) error
}

const usage = "usage: gotla validate MODULE.tla [--json]\n       gotla check MODULE.tla [--config MODEL.cfg] [--json] [--workers 1] [--no-deadlock]"

func parse(args []string) (req project.Request, err string) {
	if len(args) < 2 || args[0] != "validate" && args[0] != "check" {
		return req, usage
	}
	seen := map[string]bool{}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			if seen[arg] || args[0] == "validate" && arg != "--json" {
				return req, usage
			}
			seen[arg] = true
			switch arg {
			case "--json":
			case "--no-deadlock":
				req.DisableDeadlock = true
			case "--config", "--workers":
				i++
				if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
					return req, usage
				}
				if arg == "--config" {
					req.Config = args[i]
				} else if args[i] != "1" {
					return req, "only --workers 1 is supported"
				}
			default:
				return req, usage
			}
		} else if req.Root == "" {
			req.Root = arg
		} else {
			return req, usage
		}
	}
	if req.Root == "" {
		return req, usage
	}
	return req, ""
}

func (c CLI) Run(ctx context.Context, args []string, out, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		fmt.Fprintln(out, usage)
		return 0
	}
	machine := slices.Contains(args, "--json")
	req, msg := parse(args)
	r := result.Result{Version: 1, Completed: []string{}, Pending: []string{}}
	var e *source.Error
	status := 0
	switch {
	case msg != "":
		e = &source.Error{Kind: "arguments", Message: msg}
	case args[0] == "validate":
		_, e = c.Validate(ctx, req.Root)
		r.Outcome = "validated"
		r.File = filepath.Base(req.Root)
	default:
		var m *model.Model
		m, e = c.Check(ctx, req)
		if e == nil {
			status = 2
			r.Outcome = "incomplete"
			r.Cause = "exploration unavailable"
			r.Pending = append(r.Pending, m.Checks...)
		}
	}
	if ctx.Err() != nil {
		e = &source.Error{Kind: "cancelled", Message: "cancelled"}
	}
	if e != nil {
		r.Message = e.Error()
		r.Kind = e.Kind
		r.Property = e.Property
		r.File = ""
		if e.At.File != nil {
			r.File = filepath.Base(e.At.File.Path)
			r.Line, r.Column = e.At.Position()
		}
		switch e.Kind {
		case "unsupported", "cancelled":
			r.Outcome = "incomplete"
			status = 2
			r.Cause = e.Message
		case "execution-error":
			r.Outcome = "execution-error"
			status = 4
			r.Cause = "read"
		default:
			r.Outcome = "input-error"
			status = 3
		}
	}
	if !machine && status >= 3 {
		out = stderr
	}
	if err := c.Write(out, r, machine); err != nil {
		fmt.Fprintln(stderr, "write result:", err)
		return 4
	}
	return status
}
