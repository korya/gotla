package main

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/bind"
	"github.com/korya/gotla/internal/compile"
	"github.com/korya/gotla/internal/config"
	"github.com/korya/gotla/internal/eval"
	"github.com/korya/gotla/internal/files"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/resolve"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/safety"
	"github.com/korya/gotla/internal/search"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/store"
	"github.com/korya/gotla/internal/value"
)

func counterModel(tb testing.TB, name string) *program.Program {
	tb.Helper()
	return compileModel(tb, "../../testdata/models/Counter.tla", "../../testdata/models/"+name+".cfg")
}
func compileModel(tb testing.TB, root, configPath string) *program.Program {
	tb.Helper()
	loader := load.Loader{Read: files.Read, Parse: parser.Parse, Standard: resolve.Standard}
	op := project.Operations{Load: loader.Load, Read: files.Read, Resolve: resolve.Project, ParseConfig: config.Parse, Bind: bind.Model}
	m, e := op.Check(tb.Context(), project.Request{Root: root, Config: configPath})
	if e != nil {
		tb.Fatal(e)
	}
	code, err := compile.Lower(tb.Context(), m)
	if err != nil {
		tb.Fatal(err)
	}
	return code
}

// An exact test double for one small scalar slot. Reject any row that
// cannot be packed losslessly. A lookup borrows a dedicated decode buffer.
type packed struct {
	rows    []byte
	current [1]value.Word
}

func (s *packed) Intern(v state.View) (state.ID, bool, error) {
	if len(v) != 1 || v[0] > 255 {
		return 0, false, fmt.Errorf("outside packed domain")
	}
	for i, x := range s.rows {
		if value.Word(x) == v[0] {
			return state.ID(i + 1), false, nil
		}
	}
	s.rows = append(s.rows, byte(v[0]))
	return state.ID(len(s.rows)), true, nil
}

func (s *packed) Lookup(id state.ID) (state.View, error) {
	if id == 0 || int(id) > len(s.rows) {
		return nil, fmt.Errorf("bad id")
	}
	s.current[0] = value.Word(s.rows[id-1])
	return s.current[:], nil
}

func counterRun(ctx context.Context, p *program.Program, storage search.Visited) (result.Result, error) {
	w := eval.New(p)
	checks := safety.Checks{Code: p, Predicate: w.Predicate}
	if err := checks.Before(); err != nil {
		return result.Result{}, err
	}
	return search.Explore(ctx, p, w, storage, search.Checks{State: checks.State})
}

func TestCounterStores(t *testing.T) {
	for _, cfg := range []string{"Bounded", "BelowTwo"} {
		p := counterModel(t, cfg)
		a, err := counterRun(t.Context(), p, store.New(t.Context(), 1, 0))
		if err != nil {
			t.Fatal(err)
		}
		b, err := counterRun(t.Context(), p, &packed{})
		if err != nil || !reflect.DeepEqual(a, b) {
			t.Fatal(a, b, err)
		}
		if cfg == "Bounded" && (!a.Exhaustive || a.Count != 3) || cfg == "BelowTwo" && (a.Property != "BelowTwo" || len(a.Trace.States) != 3) {
			t.Fatal(a)
		}
	}
}

func BenchmarkCounter(b *testing.B) {
	p := counterModel(b, "Bounded")
	ctx := b.Context()
	for _, name := range []string{"rows", "packed"} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				var st search.Visited
				if name == "rows" {
					st = store.New(ctx, 1, 0)
				} else {
					st = &packed{}
				}
				r, err := counterRun(ctx, p, st)
				if err != nil || r.Count != 3 {
					b.Fatal(err)
				}
			}
		})
	}
}
