package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

func renderWorker() *Worker {
	return New(&p.Program{Composite: true, Rendering: &p.Rendering{Retain: true}, Fixed: 1, Code: []p.Instr{
		{Value: value.Int(1)}, {Value: value.Int(3)}, {Op: p.Range, A: 0, B: 1}, {Op: p.Fixed, A: 2}, {Op: p.ToString, A: 3}, {Op: p.Literal, Value: value.String(0)}, {Op: p.Equal, A: 4, B: 5},
	}, Strings: []string{"1..3"}})
}
func TestRenderWorker(t *testing.T) {
	w := renderWorker()
	for range 3 {
		ok, err := w.Predicate(6, nil)
		if !ok || err != nil || w.Pool.Mark() != 0 {
			t.Fatal(ok, err)
		}
	}
	if w.Pool.Form(w.fixed[0]) != value.Interval {
		t.Fatal("lost fixed interval")
	}
	second := renderWorker()
	if second.ready[0] || second.Pool == w.Pool {
		t.Fatal("worker leak")
	}
}

func BenchmarkRenderFixed(b *testing.B) {
	w := renderWorker()
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(6, nil); !ok || err != nil {
			b.Fatal(ok, err)
		}
	}
}
