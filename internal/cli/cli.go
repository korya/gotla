// Package cli translates arguments into requests and selects process status.
package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/app/check"
	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
)

type CLI struct {
	Translate   func(context.Context, authoring.TranslationRequest) (authoring.Result, *source.Error)
	Format      func(context.Context, authoring.Request) (authoring.Result, *source.Error)
	WriteEvents func(io.Writer, *result.Events) error
	Validate    func(context.Context, string) (*resolved.Project, *source.Error)
	Check       func(context.Context, check.Request) result.Result
	Create      func(string, func(io.Writer) error) error
	Write       func(io.Writer, result.Result, bool) error
}

const usage = "usage: gotla validate MODULE.tla [--json]\n       gotla check MODULE.tla [--config MODEL.cfg] [--json] [--workers 1] [--no-deadlock] [--temporal-view] [--max-states N] [--output NEW-FILE]"

type options struct {
	check.Request
	output string
}

func parse(args []string) (req options, err string) {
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
			case "--temporal-view":
				req.TemporalView = true
			case "--no-deadlock":
				req.DisableDeadlock = true
			case "--config", "--workers", "--max-states", "--output":
				i++
				if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
					return req, usage
				}
				switch arg {
				case "--output":
					req.output = args[i]
				case "--max-states":
					v, e := strconv.ParseUint(args[i], 10, 32)
					if e != nil || v == 0 {
						return req, "--max-states requires a positive 32-bit integer"
					}
					req.Limit = uint32(v)
				case "--config":
					req.Config = args[i]
				case "--workers":
					if args[i] != "1" {
						return req, "only --workers 1 is supported"
					}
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
		fmt.Fprintln(out, usage+"\n       "+fmtUsage+"\n       "+translateUsage)
		return 0
	}
	if len(args) > 0 && (args[0] == "fmt" || args[0] == "translate") {
		return c.author(ctx, args[0], args[1:], out, stderr)
	}
	machine := slices.Contains(args, "--json")
	req, msg := parse(args)
	var r result.Result
	switch {
	case msg != "":
		r = check.Diagnostic(&source.Error{Kind: "arguments", Message: msg}, nil)
	case args[0] == "validate":
		if _, e := c.Validate(ctx, req.Root); e != nil {
			r = check.Diagnostic(e, nil)
		} else {
			r = result.Result{Outcome: "validated", File: filepath.Base(req.Root)}
		}
	default:
		r = c.Check(ctx, req.Request)
	}
	r.Version = 1
	status := exitCode(r.Outcome)
	if req.output != "" && msg == "" {
		err := c.Create(req.output, func(w io.Writer) error { return c.Write(w, r, machine) })
		if err == nil {
			return status
		}
		r = result.Result{Version: 1, Outcome: "execution-error", Translations: r.Translations, Cause: "write", Message: fmt.Sprintf("write %s: %v", req.output, err)}
		status = 4
	}
	if !machine && status >= 3 {
		if !r.Events.Empty() {
			if err := c.WriteEvents(out, r.Events); err != nil {
				fmt.Fprintln(stderr, "write model output:", err)
				return 4
			}
			r.Events = nil
		}
		out = stderr
	}
	if err := c.Write(out, r, machine); err != nil {
		if r.Cause == "write" {
			fmt.Fprintln(stderr, r.Message)
		}
		fmt.Fprintln(stderr, "write result:", err)
		return 4
	}
	return status
}

func exitCode(outcome string) int {
	switch outcome {
	case "validated", "pass":
		return 0
	case "violation":
		return 1
	case "incomplete":
		return 2
	case "input-error":
		return 3
	default:
		return 4
	}
}
