package check

import (
	"context"
	"errors"
	"testing"

	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
)

func TestOperations(t *testing.T) {
	checks := []string{"OK"}
	var fail error
	calls := 0
	o := Operations{
		Bind: func(context.Context, project.Request) (*model.Model, *source.Error) {
			return &model.Model{Checks: checks}, nil
		},
		Lower: func(_ context.Context, m *model.Model) (*program.Program, error) {
			return &program.Program{Checks: m.Checks}, fail
		},
		Explore: func(_ context.Context, p *program.Program, limit uint32) (result.Result, error) {
			calls++
			if limit != 2 || p.Checks[0] != "OK" {
				t.Fatal(p)
			}
			return result.Result{Outcome: "pass", Exhaustive: true, Completed: p.Checks}, nil
		},
	}
	req := Request{Limit: 2}
	for _, tc := range []struct {
		err     error
		outcome string
	}{
		{context.Canceled, "incomplete"}, {&source.Error{Kind: "unsupported", Message: "unsupported:domain"}, "incomplete"},
		{&source.Error{Kind: "semantic-error"}, "input-error"}, {errors.New("failure"), "execution-error"},
	} {
		fail = tc.err
		if got := o.Run(t.Context(), req); got.Outcome != tc.outcome || calls != 0 || len(got.Pending) != 1 {
			t.Fatal(got)
		}
	}
	fail = nil
	if got := o.Run(t.Context(), req); !got.Exhaustive || calls != 1 {
		t.Fatal(got)
	}
}

func TestCompletion(t *testing.T) {
	p := &program.Program{Checks: []string{"OK", "A", "B", "@deadlock"}, Temporal: &program.Temporal{Goals: []program.Goal{{Name: "A"}, {Name: "B"}, {Name: "A"}}}}
	r, err := Complete(t.Context(), p, 5, func(g program.Goal) (*result.Trace, error) {
		if g.Name == "B" {
			return &result.Trace{Loop: 1}, nil
		}
		return nil, nil
	})
	if err != nil || r.Property != "B" || r.Exhaustive || len(r.Completed) != 3 || len(r.Pending) != 1 || r.Pending[0] != "A" {
		t.Fatal(r, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	_, err = Complete(ctx, p, 5, func(program.Goal) (*result.Trace, error) { cancel(); return nil, nil })
	if err != context.Canceled {
		t.Fatal(err)
	}
	_, err = Complete(t.Context(), p, 5, func(program.Goal) (*result.Trace, error) { return nil, result.ErrOutput })
	if err != result.ErrOutput {
		t.Fatal(err)
	}
}
