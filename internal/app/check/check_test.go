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
	"github.com/korya/gotla/internal/syntax"
)

func TestOperations(t *testing.T) {
	checks := []string{"OK"}
	var fail error
	calls := 0
	o := Operations{
		Bind: func(context.Context, project.Request) (project.Prepared, *source.Error) {
			return project.Prepared{Model: &model.Model{Checks: checks}}, nil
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

func TestTranslationEvidence(t *testing.T) {
	f, _ := source.New("M.tla", "algorithm")
	for _, stage := range []string{"bind", "lower", "search", "pass", "incomplete"} {
		t.Run(stage, func(t *testing.T) {
			o := Operations{
				Bind: func(context.Context, project.Request) (project.Prepared, *source.Error) {
					p := project.Prepared{Model: &model.Model{}, Translations: []syntax.SavedTranslation{{At: f.At(0, 1), Algorithm: "mismatch", Body: "match"}}}
					if stage == "bind" {
						return p, f.At(0, 1).Error("config-error", "invalid")
					}
					return p, nil
				},
				Lower: func(context.Context, *model.Model) (*program.Program, error) {
					if stage == "lower" {
						return nil, errors.New("lower")
					}
					return &program.Program{}, nil
				},
				Explore: func(context.Context, *program.Program, uint32) (result.Result, error) {
					if stage == "search" {
						return result.Result{}, errors.New("search")
					}
					return result.Result{Outcome: stage}, nil
				},
			}
			got := o.Run(t.Context(), Request{})
			want := "saved-tla"
			if stage == "lower" || stage == "bind" {
				want = "not-run"
			}
			if len(got.Translations) != 1 || got.Translations[0].Source != want || got.Translations[0].Algorithm != "mismatch" {
				t.Fatal(got)
			}
		})
	}
}
