package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

func symmetryWorker(sizes ...int) *Worker {
	code := &p.Program{Composite: true, Strings: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}}
	for _, n := range sizes {
		start := len(code.Args)
		for range n {
			atom := value.Model(uint32(len(code.Args)))
			code.Args = append(code.Args, len(code.Code))
			code.Code = append(code.Code, p.Instr{Value: atom})
		}
		code.Symmetry = append(code.Symmetry, len(code.Code))
		code.Code = append(code.Code, p.Instr{Op: p.Set, A: start, B: len(code.Args)})
	}
	code.Locations = make([]source.Location, len(code.Code))
	return New(code)
}

func TestSymmetryDomains(t *testing.T) {
	w := symmetryWorker(0, 1, 3, 4)
	groups, err := w.PrepareSymmetry()
	if err != nil || len(groups) != 2 || w.Pool.Mark() != 0 {
		t.Fatal(groups, err)
	}
	// The returned sets must outlive evaluator scratch.
	w.Pool.Set([]value.Word{value.True, value.False})
	if !slices.Equal(groups[0], []value.Word{value.Model(1), value.Model(2), value.Model(3)}) || len(groups[1]) != 4 {
		t.Fatal(groups)
	}
	if _, err := symmetryWorker(7).PrepareSymmetry(); err != nil {
		t.Fatal(err)
	}
	for _, sizes := range [][]int{{8}, {7, 2}} {
		w := symmetryWorker(sizes...)
		var e *source.Error
		if _, err := w.PrepareSymmetry(); !errors.As(err, &e) || e.Kind != "unsupported" || w.Pool.Mark() != 0 {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.PrepareSymmetry(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func BenchmarkSymmetryDomains(b *testing.B) {
	w := symmetryWorker(3, 4)
	for b.Loop() {
		if groups, err := w.PrepareSymmetry(); err != nil || len(groups) != 2 {
			b.Fatal(groups, err)
		}
	}
}
