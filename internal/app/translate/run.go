// Package translate verifies an in-memory translation before preview or save.
package translate

import (
	"context"
	"fmt"
	"strings"

	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/translation"
)

type Operations struct {
	Open      func(context.Context, string, bool) (*source.File, func(context.Context, []byte) error, *source.Error)
	Parse     func(context.Context, *source.File) (*syntax.Tree, *source.Error)
	Preflight func(*syntax.Tree) error
	Generate  func(context.Context, *source.File) (*translation.Generation, *source.Error)
}

type edit struct {
	region     translation.Region
	body, text string
	generation *translation.Generation
}

func (op Operations) prepare(ctx context.Context, t *syntax.Tree) (*edit, *source.Error) {
	if err := op.Preflight(t); err != nil {
		return nil, &source.Error{Kind: "unsupported", Message: err.Error()}
	}
	g, e := op.Generate(ctx, t.File)
	if e != nil {
		return nil, e
	}
	r, e := translation.Locate(t, g.Comment)
	if e != nil {
		return nil, e
	}
	if g.Body == "" || !strings.HasSuffix(g.Body, "\n") || g.Checksum == "" {
		return nil, g.Comment.Error("execution-error", "incomplete translation")
	}
	body := strings.ReplaceAll(g.Body, "\n", r.EOL)
	return &edit{region: r, body: body, generation: g, text: t.File.Text[:r.Edit.Start] + r.Replacement(body, g.Checksum) + t.File.Text[r.Edit.End:]}, nil
}

func (op Operations) Run(ctx context.Context, r authoring.TranslationRequest) (result authoring.Result, err *source.Error) {
	fail := func(kind string, e error) (authoring.Result, *source.Error) {
		if ctx.Err() != nil {
			kind = "cancelled"
			e = ctx.Err()
		}
		return authoring.Result{}, &source.Error{Kind: kind, Message: e.Error()}
	}
	if r.Mode > authoring.Write || r.Replace && r.Mode != authoring.Write {
		return fail("arguments", fmt.Errorf("--replace requires --write"))
	}
	f, save, e := op.Open(ctx, r.Path, r.Mode == authoring.Write)
	if e != nil {
		return result, e
	}
	before, e := op.Parse(ctx, f)
	if e != nil {
		return result, e
	}
	candidate, e := op.prepare(ctx, before)
	if e != nil {
		return result, e
	}
	input, e := source.New(f.Path, candidate.text)
	if e != nil {
		return fail("execution-error", e)
	}
	after, e := op.Parse(ctx, input)
	if e != nil {
		return fail("execution-error", fmt.Errorf("cannot parse translated source: %w", e))
	}
	again, e := op.prepare(ctx, after)
	if e != nil {
		return fail("execution-error", e)
	}
	if !again.region.Present() || candidate.text != again.text || again.region.Body.Text() != candidate.body {
		return fail("execution-error", fmt.Errorf("translation changed on the second pass"))
	}
	old := candidate.region
	if !strings.HasPrefix(input.Text, f.Text[:old.Edit.Start]) || !strings.HasSuffix(input.Text, f.Text[old.Edit.End:]) {
		return fail("execution-error", fmt.Errorf("translation changed protected source"))
	}
	if e := op.verify(ctx, after, again.region.Body, candidate); e != nil {
		return result, e
	}
	if ctx.Err() != nil {
		return fail("cancelled", ctx.Err())
	}
	result.Changed = input.Text != f.Text
	switch r.Mode {
	case authoring.Preview:
		result.Preview = []byte(input.Text)
	case authoring.Write:
		if old.Present() && old.Body.Text() != candidate.body && !r.Replace {
			return authoring.Result{}, old.Body.Error("unsupported", "saved translation would change; preview first, then use --write --replace")
		}
		if result.Changed {
			if err := save(ctx, []byte(input.Text)); err != nil {
				return fail("execution-error", err)
			}
		}
	}
	return result, nil
}
