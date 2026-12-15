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
