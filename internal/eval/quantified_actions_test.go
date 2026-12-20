package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// For i,j in 1..n with i <= x, emit x'=j.
func witnessWorker(n int) *Worker {
	code := &p.Program{Variables: []string{"x"}, Locals: 2, Composite: true,
		Bounds: []p.Bound{{Domain: 2, Slots: []int{0, 1}}},
		Code:   []p.Instr{{Value: value.Int(1)}, {Value: value.Int(n)}, {Op: p.Range, B: 1}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Current}, {Op: p.LessEqual, A: 3, B: 5}},
		Flow:   []p.Instr{{Op: p.Each}, {Op: p.Guard, B: 6}, {Op: p.Bind, B: 4}, {Op: p.Emit}},
	}
	return NewPlanned(&p.Plan{Program: code, Witnesses: map[int]int{0: 2}})
}

func TestWitnessOrder(t *testing.T) {
	for n := 0; n <= 8; n++ {
		w := witnessWorker(n)
		for x := 0; x <= n+1; x++ {
			row := state.View{value.Int(x)}
			for _, reduce := range []bool{true, false} {
				next := w.Next
				if reduce {
					next = SearchSteps{w}.Next
				}
				var got, want state.View
				err := next(t.Context(), row, func(action state.ActionID, v state.View) error {
					if action != 1 {
						t.Fatal(action)
					}
					got = append(got, v[0])
					return nil
				})
				copies := min(x, n)
				if reduce {
					copies = min(copies, 1)
				}
				for range copies {
					for j := 1; j <= n; j++ {
						want = append(want, value.Int(j))
					}
				}
				if err != nil || !slices.Equal(got, want) {
					t.Fatal(n, x, reduce, got, want, err)
				}
			}
		}
	}
}

func TestWitnessStop(t *testing.T) {
	w := witnessWorker(3)
	row := state.View{value.Int(3)}
	for _, stop := range []error{context.Canceled, errors.New("callback")} {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		err := (SearchSteps{w}).Next(ctx, row, func(state.ActionID, state.View) error {
			calls++
			if stop == context.Canceled {
				cancel()
				return nil
			}
			return stop
		})
		cancel()
		if !errors.Is(err, stop) || calls != 1 || w.reduce || w.set[0] || len(w.undo) != 0 {
			t.Fatal(err, calls, w.set)
		}
		calls = 0
		if err := w.Next(t.Context(), row, func(state.ActionID, state.View) error { calls++; return nil }); err != nil || calls != 9 {
			t.Fatal(calls, err)
		}
	}
}

func BenchmarkWitnesses(b *testing.B) {
	w := witnessWorker(11)
	row := state.View{value.Int(7)}
	for _, name := range []string{"all", "first"} {
		b.Run(name, func(b *testing.B) {
			next := w.Next
			if name == "first" {
				next = SearchSteps{w}.Next
			}
			calls := 0
			emit := func(state.ActionID, state.View) error { calls++; return nil }
			for b.Loop() {
				if err := next(b.Context(), row, emit); err != nil {
					b.Fatal(err)
				}
			}
			want := 77
			if name == "first" {
				want = 11
			}
			if calls != b.N*want {
				b.Fatal(calls)
			}
		})
	}
}

// The instance reads slot zero, which is caller slot two. Only that
// slot affects whether changing TRUE to FALSE is enabled.
func projectedLabels() (*EdgeBatch, *p.Temporal) {
	w := New(&p.Program{Variables: []string{"a", "b", "c"},
		Code:      []p.Instr{{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.Current, A: 2}, {Value: value.False}},
		Locations: make([]source.Location, 4),
		Flow:      []p.Instr{{Op: p.Guard, B: 0}, {Op: p.Bind, B: 3}, {Op: p.TestEnabled}},
	})
	a := p.FairAction{Projection: []int{2, 0, 1}, Changed: []int{0}}
	return NewEdgeBatch(w), &p.Temporal{Actions: []p.FairAction{a, a}}
}

func TestProjectedLabels(t *testing.T) {
	b, m := projectedLabels()
	if !b.PrepareLabels(m, 256) {
		t.Fatal("permutation rejected")
	}
	row := state.View{value.False, value.False, value.True}
	if ok, err := b.stateLabel(enabledBase, row); !ok || err != nil {
		t.Fatal(ok, err)
	}
	row[0] = value.True
	if result, hit := b.labels.lookup(enabledBase, row); !hit || !result {
		t.Fatal("lost projected key", b.labels.masks[enabledBase])
	}
	row[2] = value.False
	if _, hit := b.labels.lookup(enabledBase, row); hit {
		t.Fatal("missed dependency")
	}
	if ok, err := b.stateLabel(enabledBase, row); ok || err != nil {
		t.Fatal(ok, err)
	}
	w := b.worker
	w.reads = 1 | 1<<labelWidth
	if _, err := w.enabled(m.Actions[0], row, true); err != nil || w.reads != 5|1<<labelWidth {
		t.Fatal(err, w.reads)
	}
	row[2] = value.Int(3)
	if _, err := b.stateLabel(enabledBase, row); err == nil {
		t.Fatal("invalid guard accepted")
	}
	if _, hit := b.labels.lookup(enabledBase, row); hit {
		t.Fatal("cached failure")
	}
	f := w.fair.frame
	if !slices.Equal(f.from, make(state.View, 3)) || !slices.Equal(f.row, make(state.View, 3)) || slices.Contains(f.set, true) || &w.row[0] == &f.row[0] {
		t.Fatal(f)
	}
	// An ordinary probe with a narrower, computed frame must not
	// borrow a stale row or mask from the earlier permutation.
	a := m.Actions[0]
	a.Projection = []int{3}
	if ok, err := w.Enabled(a, row); err != nil || ok {
		t.Fatal(ok, err)
	}
	row[2] = value.True
	if ok, err := w.Enabled(m.Actions[0], row); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, projection := range [][]int{{2, 0, 0}, {2, 0, 3}, {2, 0}} {
		m.Actions[0].Projection = projection
		if b.PrepareLabels(m, 256) {
			t.Fatal(projection)
		}
	}
}

func BenchmarkProjectedLabels(b *testing.B) {
	batch, m := projectedLabels()
	if !batch.PrepareLabels(m, 256) {
		b.Fatal("missing cache")
	}
	row := state.View{value.False, value.False, value.True}
	for b.Loop() {
		if ok, err := batch.stateLabel(enabledBase, row); !ok || err != nil {
			b.Fatal(ok, err)
		}
	}
}

func identityWorker(planned bool) *Worker {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"key"},
		Bounds:    []p.Bound{{Domain: 2, Slots: []int{0}}},
		Indexed:   []p.IndexedFunction{{Groups: []int{0}, Width: 1, Frame: p.Frame{Body: 3}}},
		Code:      []p.Instr{{Value: value.Int(1)}, {Value: value.Int(3)}, {Op: p.Range, B: 1}, {Op: p.Local}, {Op: p.Current}, {Op: p.IndexCall, B: 4}},
		Locations: make([]source.Location, 6)}
	if !planned {
		return New(c)
	}
	return NewPlanned(&p.Plan{Program: c, Identity: []bool{true}})
}

func TestCheckedIdentity(t *testing.T) {
	for _, planned := range []bool{false, true} {
		w := identityWorker(planned)
		for _, n := range []int{1, 2, 3, 0, 4, 1} {
			row := state.View{value.Int(n)}
			var got value.Word
			err := func() (err error) { defer catch(&err); got = w.get(5, row); return nil }()
			if n >= 1 && n <= 3 {
				if err != nil || got != row[0] || (planned && w.locals[0] != 0) {
					t.Fatal(n, got, err)
				}
			} else if err == nil || err.(*source.Error).Message != "key outside function domain" {
				t.Fatal(n, err)
			}
		}
	}
}

func BenchmarkCheckedIdentity(b *testing.B) {
	w := identityWorker(true)
	row := state.View{value.Int(2)}
	for b.Loop() {
		if w.get(5, row) != row[0] {
			b.Fatal("unexpected identity")
		}
	}
}
