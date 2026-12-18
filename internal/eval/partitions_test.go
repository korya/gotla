package eval

import (
	"context"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

func partitionFilter(total, width int) p.FiniteFilter {
	return p.FiniteFilter{Ordered: true, Space: 1, Body: 0, Ranges: [2]p.Interval{{Lo: 1, Hi: int64(width)}, {Lo: 1, Hi: int64(total)}}}
}

// Enumerate the entire Cartesian product independently of the bounds.
func TestPartitions(t *testing.T) {
	w := New(&p.Program{})
	for n := 1; n <= 9; n++ {
		for width := 1; width <= 4; width++ {
			var want, got []int
			row := make([]int, width)
			var scan func(int, int)
			scan = func(j, sum int) {
				if j == width {
					if sum == n && slices.IsSorted(row) {
						want = append(want, row...)
					}
					return
				}
				for d := 1; d <= n; d++ {
					row[j] = d
					scan(j+1, sum+d)
				}
			}
			scan(0, 0)
			w.partitions(partitionFilter(n, width), maxElements, func(v []int) { got = append(got, v...) })
			if !slices.Equal(got, want) {
				t.Fatal(n, width, want, got)
			}
		}
	}
	for _, tc := range []struct{ n, k, prefixes, leaves int }{{40, 4, 1034, 478}, {121, 5, 166755, 80631}} {
		f := partitionFilter(tc.n, tc.k)
		for _, work := range []int{tc.prefixes - 1, tc.prefixes} {
			leaves := 0
			w.code.Locations = make([]source.Location, 2)
			err := func() (err error) {
				defer catch(&err)
				w.partitions(f, work, func([]int) { leaves++ })
				return nil
			}()
			if work < tc.prefixes && err == nil || work == tc.prefixes && (err != nil || leaves != tc.leaves) {
				t.Fatal(tc, work, err, leaves)
			}
		}
	}
}

// Use a true leaf predicate to isolate work, retention and cleanup.
func partitionWorker() *Worker {
	return New(&p.Program{Composite: true, Locals: 1, Fixed: 2,
		Code:      []p.Instr{{Value: value.True}, {Op: p.FunctionSpace}, {Op: p.Filter}},
		Locations: []source.Location{{}, {Line: 5}, {Line: 7}}})
}

func TestPartitionLimits(t *testing.T) {
	f := partitionFilter(4, 2)
	for _, tc := range []struct {
		work, retain, line int
		cause              string
	}{
		{4, 4, 5, "unsupported:function space size"}, {5, 3, 7, "unsupported:collection size"},
		{5, 4, 0, ""}, {6, 4, 0, ""}, {5, 5, 0, ""},
	} {
		w := partitionWorker()
		w.locals[0] = value.Int(8)
		var set value.Word
		err := func() (err error) {
			defer catch(&err)
			set = w.orderedSet(2, f, nil, tc.work, tc.retain)
			return nil
		}()
		if tc.line == 0 {
			if err != nil || len(w.Pool.Items(set)) != 2 {
				t.Fatal(tc, err)
			}
		} else if e, ok := err.(*source.Error); !ok || e.Message != tc.cause || e.Location.Line != tc.line || set != 0 {
			t.Fatal(tc, err)
		}
		if w.locals[0] != value.Int(8) {
			t.Fatal("binding leaked")
		}
	}
	w := partitionWorker()
	for _, width := range []int{255, 256} {
		f := partitionFilter(width, width)
		w.depth = 256 - width
		v, ok := w.orderedSpace(2, f, nil)
		if !ok || len(w.Pool.Items(v)) != 1 {
			t.Fatal(width)
		}
		a := w.Pool.Items(w.Pool.Items(v)[0])
		for j := range width {
			if a[2*j+1] != value.Int(1) {
				t.Fatal(width, j)
			}
		}
		w.depth++
		if _, ok := w.orderedSpace(2, f, nil); ok {
			t.Fatal("depth")
		}
	}
	w.depth = 0
	w.post = true
	if _, ok := w.orderedSpace(2, partitionFilter(40, 4), nil); ok {
		t.Fatal("primed demand")
	}
	w.post = false
	if _, ok := w.orderedSpace(2, f, nil); ok {
		t.Fatal("small domain")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	w.untilPoll = 0
	err := func() (err error) {
		defer catch(&err)
		w.partitions(f, 5, func([]int) { t.Fatal("unexpected leaf") })
		return nil
	}()
	if err != context.Canceled {
		t.Fatal(err)
	}
	// A cancelled demand must leave the enclosing constant unforced. Keep
	// another already cached value and retry the same computation.
	w = partitionWorker()
	w.code.Code[2] = p.Instr{Op: p.Filter, B: 2}
	w.code.Code = append(w.code.Code, p.Instr{Op: p.Fixed, A: 2}, p.Instr{Op: p.Print, A: 3}, p.Instr{Op: p.Fixed, A: 0, B: 1})
	w.code.Args = []int{0, 0}
	w.code.FiniteFilters = map[int]p.FiniteFilter{2: partitionFilter(40, 4)}
	if w.get(5, nil) != value.True {
		t.Fatal("dependency")
	}
	events := 0
	w.Print = func(v value.Word) error {
		events++
		if len(w.Pool.Items(v)) != 478 {
			t.Fatal("partial result")
		}
		return nil
	}
	w.Context = ctx
	err = func() (err error) {
		defer catch(&err)
		w.get(4, nil)
		return nil
	}()
	if err != context.Canceled || w.ready[0] || !w.ready[1] || events != 0 {
		t.Fatal(err, w.ready, events)
	}
	w.Context = t.Context()
	if w.get(4, nil) != value.True || !w.ready[0] || events != 1 {
		t.Fatal("failed retry")
	}
}

func BenchmarkPartitions(b *testing.B) {
	w := partitionWorker()
	f := partitionFilter(121, 5)
	for b.Loop() {
		count := 0
		w.partitions(f, maxElements, func([]int) { count++ })
		if count != 80631 {
			b.Fatal(count)
		}
	}
}
