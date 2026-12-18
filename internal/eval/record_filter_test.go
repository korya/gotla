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

// {r in [a: 0..n, b: 0..n] : r.a+r.b in 1..n}
func initialFilter(n int) *p.Program {
	keys := [2]value.Word{value.String(0), value.String(1)}
	r := p.Interval{ID: 3, Hi: int64(n)}
	return &p.Program{
		Composite: true, Strings: []string{"a", "b"}, Variables: []string{"x"}, Locals: 2, Fixed: 1,
		Bounds: []p.Bound{{Domain: 6, Slots: []int{0}}, {Domain: 14, Slots: []int{1}}},
		Code: []p.Instr{
			{Value: value.Int(0)}, {Value: value.Int(1)}, {Value: value.Int(n)}, {Op: p.Range, B: 2},
			{Value: keys[0]}, {Value: keys[1]}, {Op: p.RecordSpace, B: 4},
			{Op: p.Local}, {Op: p.Apply, A: 7, B: 4}, {Op: p.Apply, A: 7, B: 5}, {Op: p.Add, A: 8, B: 9},
			{Op: p.Range, A: 1, B: 2}, {Op: p.Contains, A: 10, B: 11}, {Op: p.Filter, A: 4, B: 6},
			{Op: p.Fixed, A: 13}, {Op: p.Local, A: 1},
		}, Args: []int{4, 3, 5, 3, 0, 12},
		Flow: []p.Instr{{Op: p.Each, A: 1}, {Op: p.Bind, B: 15}, {Op: p.Emit}}, Next: 3,
		FiniteFilters: map[int]p.FiniteFilter{13: {Space: 6, Slot: 0, Body: 12, Keys: keys, Ranges: [2]p.Interval{r, r}, Sum: p.Interval{ID: 11, Lo: 1, Hi: int64(n)}}},
	}
}

func TestInitialFilter(t *testing.T) {
	for _, n := range []int{0, 1, 2, 5, 32} {
		c := initialFilter(n)
		for _, w := range []*Worker{New(c), NewPlanned(&p.Plan{Program: c})} {
			var got []value.Word
			err := w.Initial(t.Context(), func(_ state.ActionID, row state.View) error {
				if w.Pool.Mark() > 2 {
					t.Fatal("retained scratch", w.Pool.Mark())
				}
				got = append(got, w.Pool.Keep(row[0]))
				return nil
			})
			if err != nil || len(got) != n*(n+3)/2 || w.ready[0] || w.Pool.Mark() != 0 {
				t.Fatal(err, len(got))
			}
			// Compare all promoted records after the same handle has been reused.
			want := w.Pool.Items(w.get(14, nil))
			if !slices.EqualFunc(got, want, w.equal) {
				t.Fatal("different record order", n)
			}
			if _, ok := w.finiteFilter(14); ok || !w.ready[0] {
				t.Fatal("bypassed complete cache")
			}
			for _, v := range got {
				if !w.member(v, 14, nil) {
					t.Fatal("cached membership", v)
				}
			}
		}
	}
}

func TestInitialCleanup(t *testing.T) {
	w := New(initialFilter(32))
	w.locals[0], w.locals[1] = value.Int(8), value.Int(9)
	stop := errors.New("stop")
	for _, mode := range []string{"callback", "panic", "cancel"} {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		err := w.Initial(ctx, func(_ state.ActionID, _ state.View) error {
			calls++
			switch mode {
			case "panic":
				panic(fault{stop})
			case "cancel":
				cancel()
				return nil
			}
			return stop
		})
		cancel()
		if calls != 1 || mode == "cancel" && err != context.Canceled || mode != "cancel" && err != stop || w.set[0] || w.Pool.Mark() != 0 || !slices.Equal(w.locals, []value.Word{value.Int(8), value.Int(9)}) {
			t.Fatal(mode, err, calls, w.locals)
		}
	}
}

func TestFilteredMember(t *testing.T) {
	w := New(initialFilter(3))
	candidates := slices.Clone(w.Pool.Items(w.get(6, nil)))
	candidates = append(candidates, value.False, value.Int(9), w.Pool.Tuple([]value.Word{value.Int(1), value.Int(2)}))
	eager := w.get(13, nil)
	w.locals[0] = value.Int(8)
	for _, x := range candidates {
		if w.member(x, 14, nil) != w.has(w.Pool.Items(eager), x) || w.ready[0] || w.locals[0] != value.Int(8) {
			t.Fatal(x)
		}
	}
}

func BenchmarkInitialFilter(b *testing.B) {
	for _, mode := range []string{"scan", "pruned"} {
		b.Run(mode, func(b *testing.B) {
			w := New(initialFilter(100))
			f := w.code.FiniteFilters[13]
			n := 0
			emit := func() error { n++; return nil }
			for b.Loop() {
				n = 0
				if mode == "pruned" {
					if err := w.records(f, 1, emit); err != nil {
						b.Fatal(err)
					}
				} else {
					for x := int64(0); x <= 100; x++ {
						w.poll()
						for y := int64(0); y <= 100; y++ {
							w.poll()
							if err := w.record(f, 1, x, y, emit); err != nil {
								b.Fatal(err)
							}
						}
					}
				}
				if n != 5150 {
					b.Fatal(n)
				}
			}
		})
	}
}

func BenchmarkFilteredMember(b *testing.B) {
	w := New(initialFilter(3000))
	v, a := w.Pool.Alloc(value.Mapping, 4)
	a[0], a[1], a[2], a[3] = value.String(0), value.Int(1), value.String(1), value.Int(2)
	for b.Loop() {
		if !w.member(v, 14, nil) {
			b.Fatal("miss")
		}
	}
}
