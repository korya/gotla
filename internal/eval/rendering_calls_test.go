package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Site 2 returns a fresh singleton containing its lazy argument. The saved
// flag distinguishes a body evaluation from a hit with the same value.
func trackedSetPlan() *p.Plan {
	plan := nestedPlan()
	c := plan.Program
	c.Rendering = &p.Rendering{Retain: true, Ordered: true}
	c.Code[2].Value = 5
	c.Code = append(c.Code, p.Instr{Op: p.Set, B: 1})
	c.Args = []int{1}
	return plan
}

func TestRenderingCallReplay(t *testing.T) {
	for _, tc := range []struct {
		name               string
		recursive, collide bool
	}{
		{"primary", false, false}, {"fallback", false, true}, {"recursive", true, false}, {"overflow", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := trackedSetPlan()
			w := NewPlanned(plan)
			row := state.View{value.Int(4)}
			if tc.recursive {
				w.depth = 1
			}
			if tc.collide {
				w.get(2, row)
				row[0] = value.Int(345)
			}
			first := w.get(2, row)
			if !first.Temporary() || !w.saved[0] {
				t.Fatal("miss replaced the original set")
			}
			clear(w.saved)
			second := w.get(2, row)
			if !second.Temporary() || second == first || w.saved[0] || !slices.Equal(w.Pool.Items(second), []value.Word(row)) {
				t.Fatal("expected fresh set on hit", first, second, w.saved)
			}
			if _, ok := w.peek(2, row, 16, true); ok {
				t.Fatal("nested probe exposed a cached set")
			}
			w.Pool.Reset(0)
			w.Pool.Set([]value.Word{value.Int(99)})
			if x := w.get(2, row); !slices.Equal(w.Pool.Items(x), []value.Word(row)) || w.saved[0] {
				t.Fatal("borrowed scratch escaped")
			}
			other := NewPlanned(plan)
			other.get(2, row)
			if !other.saved[0] {
				t.Fatal("shared worker state")
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			w.Context = ctx
			w.untilPoll = 0
			err := func() (err error) { defer catch(&err); w.get(2, row); return }()
			if !errors.Is(err, context.Canceled) {
				t.Fatal("warm call ignored cancellation", err)
			}
		})
	}
}

func TestRenderingCallLimits(t *testing.T) {
	w := NewPlanned(trackedSetPlan())
	for _, n := range []int{0, 1, maxCallWords, maxCallWords + 1} {
		x, a := w.Pool.Alloc(value.Set, n)
		for j := range a {
			a[j] = value.Int(j)
		}
		if w.cacheable(x) != (n <= maxCallWords) {
			t.Fatal(n)
		}
		if w.cacheable(w.Pool.Keep(x)) {
			t.Fatal("accepted stable set")
		}
		if w.cacheable(w.Pool.MarkForm(x, value.Interval, nil)) {
			t.Fatal("accepted interval")
		}
	}
	tuple := w.Pool.Tuple([]value.Word{value.Int(1)})
	if w.cacheable(tuple) || w.cacheable(w.Pool.Set([]value.Word{tuple})) {
		t.Fatal("accepted a mapping or nested set")
	}
	if w.exec.positions != nil || w.exec.constants != nil || w.simpleBounds(nil) {
		t.Fatal("unrelated fast path enabled")
	}
	if plain := NewPlanned(&p.Plan{Program: renderWorker().code}); plain.exec != nil {
		t.Fatal("unexpected plan allocation")
	}
}

func TestRenderingCallLifetime(t *testing.T) {
	w := NewPlanned(trackedSetPlan())
	row := state.View{value.Int(4)}
	w.get(2, row)
	w.Pool.Reset(0)
	w.Pool.Rollback(0)
	w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(99)}))
	for range 2 {
		clear(w.saved)
		if got := w.get(2, row); !w.saved[0] || !slices.Equal(w.Pool.Items(got), []value.Word(row)) {
			t.Fatal("reused invalid handle")
		}
		w.Pool = New(w.code).Pool
	}
}

func TestRenderingCallIdentity(t *testing.T) {
	plan := nestedPlan()
	plan.Program.Rendering = &p.Rendering{Ordered: true}
	plan.Program.Calls[1].Definition = plan.Program.Calls[0].Definition
	w := NewPlanned(plan)
	if w.exec.unary[2].def != 3 || w.exec.unary[4].def != 5 {
		t.Fatal("sites share a cache key")
	}
	row := state.View{value.Int(5)}
	for i := range 3 {
		clear(w.saved)
		if w.get(4, row) != row[0] || w.saved[0] != (i == 0) || w.saved[1] != (i < 2) {
			t.Fatal("unexpected nested evaluation", i, w.saved)
		}
	}
}

func BenchmarkRenderingCall(b *testing.B) {
	w := NewPlanned(trackedSetPlan())
	row := state.View{value.Int(7)}
	w.get(2, row)
	b.ReportAllocs()
	for b.Loop() {
		w.Pool.Reset(0)
		if x := w.get(2, row); !x.Temporary() || w.Pool.Items(x)[0] != row[0] {
			b.Fatal(x)
		}
	}
}

func TestRenderingCallArguments(t *testing.T) {
	// The second argument alone determines the set. Vary each argument
	// independently to catch accidental reuse of a partial key.
	c := &p.Program{
		Composite: true, Locals: 4, Rendering: &p.Rendering{Retain: true},
		Code: []p.Instr{
			{Op: p.Local}, {Op: p.Local, A: 1},
			{Op: p.Save, A: 3, B: 1}, {Op: p.Set, B: 1},
			{Op: p.CachedCall, A: 2, B: 4, Value: 3},
		},
		Args: []int{2},
	}
	plan := &p.Plan{Program: c, Calls: map[int][]int{4: {0, 1}}}
	for range 2 {
		t.Run("worker", func(t *testing.T) {
			t.Parallel()
			w := NewPlanned(plan)
			for _, tc := range []struct {
				first, second int
				hit           bool
			}{
				{1, 2, false}, {1, 2, true}, {2, 2, false}, {2, 3, false}, {1, 2, true},
			} {
				clear(w.saved)
				w.locals[0], w.locals[1] = value.Int(tc.first), value.Int(tc.second)
				out := w.get(4, nil)
				if !out.Temporary() || w.saved[3] == tc.hit || !slices.Equal(w.Pool.Items(out), []value.Word{w.locals[1]}) {
					t.Fatal(tc, w.saved, w.Pool.Items(out))
				}
				w.Pool.Reset(0)
			}
			w.locals[0] = w.Pool.Set([]value.Word{value.Int(7)})
			for range 2 {
				clear(w.saved)
				w.get(4, nil)
				if !w.saved[3] {
					t.Fatal("composite argument used as a scalar key")
				}
			}
		})
	}
}

func TestRenderingCallUnknownEvidence(t *testing.T) {
	w := NewPlanned(trackedSetPlan())
	src := new(value.Pool)
	set := src.Set([]value.Word{value.Int(1)})
	row, _, err := w.Pool.CopyDisplay(src, []value.Word{set}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !w.Pool.Unknown(row[0]) || w.cacheable(row[0]) {
		t.Fatal("unknown spelling admitted")
	}
}
