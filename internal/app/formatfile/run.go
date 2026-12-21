// Package formatfile authorizes output only after both runtime checks succeed.
package formatfile

import (
	"bytes"
	"context"
	"fmt"

	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

type Operations struct {
	Open      func(context.Context, string, bool) (*source.File, func(context.Context, []byte) error, *source.Error)
	Parse     func(context.Context, *source.File) (*syntax.Tree, *source.Error)
	Preflight func(*syntax.Tree) error
	Render    func(context.Context, *syntax.Tree) ([]byte, error)
	Compare   func(*syntax.Tree, *syntax.Tree) error
}

func (op Operations) Run(ctx context.Context, r authoring.Request) (authoring.Result, *source.Error) {
	fail := func(kind string, err error) (authoring.Result, *source.Error) {
		if ctx.Err() != nil {
			kind = "cancelled"
			err = ctx.Err()
		}
		return authoring.Result{}, &source.Error{Kind: kind, Message: err.Error()}
	}
	if r.Mode > authoring.Write {
		return fail("arguments", fmt.Errorf("unknown formatting mode"))
	}
	original, save, e := op.Open(ctx, r.Path, r.Mode == authoring.Write)
	if e != nil {
		return authoring.Result{}, e
	}
	tree, e := op.Parse(ctx, original)
	if e != nil {
		return authoring.Result{}, e
	}
	if err := op.Preflight(tree); err != nil {
		return fail("unsupported", err)
	}
	candidate, err := op.Render(ctx, tree)
	if err != nil {
		return fail("execution-error", err)
	}
	f, e := source.New(r.Path, string(candidate))
	if e != nil {
		return fail("execution-error", e)
	}
	after, e := op.Parse(ctx, f)
	if e != nil {
		return fail("execution-error", fmt.Errorf("cannot parse formatted source: %w", e))
	}
	if err = op.Compare(tree, after); err != nil {
		return fail("execution-error", err)
	}
	again, err := op.Render(ctx, after)
	if err != nil {
		return fail("execution-error", err)
	}
	if !bytes.Equal(again, []byte(f.Text)) {
		return fail("execution-error", fmt.Errorf("formatting changed on the second pass"))
	}
	if ctx.Err() != nil {
		return fail("cancelled", ctx.Err())
	}
	result := authoring.Result{Changed: original.Text != f.Text}
	switch r.Mode {
	case authoring.Preview:
		result.Preview = []byte(f.Text)
	case authoring.Write:
		if result.Changed {
			if err := save(ctx, []byte(f.Text)); err != nil {
				return fail("execution-error", err)
			}
		}
	}
	return result, nil
}
