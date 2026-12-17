// Package check coordinates binding, compilation and execution of one model.
package check

import (
	"context"
	"errors"
	"fmt"

	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
)

type Request struct {
	project.Request
	Limit        uint32
	TemporalView bool
}

type Operations struct {
	Bind    func(context.Context, project.Request) (*model.Model, *source.Error)
	Lower   func(context.Context, *model.Model) (*program.Program, error)
	Explore func(context.Context, *program.Program, uint32) (result.Result, error)
}

// prepare keeps the parse graph out of the search stack frame.
func (o Operations) prepare(ctx context.Context, req Request) (*program.Program, result.Result) {
	m, e := o.Bind(ctx, req.Request)
	if e != nil {
		return nil, Diagnostic(e, nil)
	}
	p, err := o.Lower(ctx, m)
	if err != nil {
		return nil, Diagnostic(err, m.Checks)
	}
	return p, result.Result{}
}

func (o Operations) Run(ctx context.Context, req Request) result.Result {
	p, r := o.prepare(ctx, req)
	if p == nil {
		return r
	}
	if req.TemporalView {
		// The lowered program can be shared by different requests.
		run := *p
		run.TemporalView = true
		p = &run
	}
	out, err := o.Explore(ctx, p, req.Limit)
	if err != nil {
		diag := Diagnostic(err, p.Checks)
		diag.Events = out.Events
		return diag
	}
	return out
}

func Diagnostic(err error, pending []string) result.Result {
	r := result.Result{Message: err.Error(), Outcome: "input-error", Pending: pending}
	var e *source.Error
	switch {
	case errors.Is(err, result.ErrOutput):
		r.Outcome = "incomplete"
		r.Cause = "output-limit"
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		r.Outcome = "incomplete"
		r.Cause = "cancelled"
	case errors.As(err, &e):
		at := e.Location
		if e.At.File == nil && at.Line != 0 {
			r.Message = fmt.Sprintf("%s:%d:%d: %s", at.File, at.Line, at.Column, e.Message)
		}
		if e.At.File != nil {
			at = e.At.Location()
		}
		r.File, r.Line, r.Column = at.File, at.Line, at.Column
		r.Kind, r.Property = e.Kind, e.Property
		switch e.Kind {
		case "cancelled":
			r.Outcome = "incomplete"
			r.Cause = "cancelled"
		case "unsupported":
			r.Outcome = "incomplete"
			r.Cause = e.Message
		case "execution-error":
			r.Outcome = "execution-error"
			r.Cause = "read"
		}
	default:
		r.Outcome = "execution-error"
		r.Cause = "explore"
	}
	return r
}
