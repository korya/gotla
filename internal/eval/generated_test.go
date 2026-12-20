package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
	"testing"
)

func generatedFixture(n int) (*Worker, *p.Temporal) {
	c := &p.Program{Variables: []string{"x"}, Locals: 1, Generators: map[int]p.Generator{2: {Group: 1, Slot: 0}, 3: {Group: 2, Slot: -1}}}
	w := NewPlanned(&p.Plan{Program: c, Generation: true})
	t := &p.Temporal{Actions: make([]p.FairAction, n)}
	for k := range t.Actions {
		t.Actions[k] = p.FairAction{Generation: 1, Values: []value.Word{value.True}}
	}
	return w, t
}
func TestGenerated(t *testing.T) {
	for _, n := range []int{1, 2, 32, 33} {
		w, code := generatedFixture(n)
		observe := w.Generated(code)
		if n == 1 || n == 33 {
			if observe != nil {
				t.Fatal("invalid width", n)
			}
			continue
		}
		if m, ok := observe(true); !ok || m != 0 {
			t.Fatal("seed")
		}
		w.firstBind = 2
		w.locals[0] = value.True
		if m, ok := observe(false); !ok || m != uint32(1<<n-1) {
			t.Fatal("duplicate bindings", m)
		}
		w.locals[0] = value.False
		if _, ok := observe(false); ok {
			t.Fatal("missing binding")
		}
		w.firstBind = 3
		if m, ok := observe(false); !ok || m != 0 {
			t.Fatal("unrelated branch")
		}
		w.row[0] = value.True
		if _, ok := observe(false); ok {
			t.Fatal("mixed assignment types")
		}
	}
}
func BenchmarkGenerated(b *testing.B) {
	w, code := generatedFixture(20)
	w.firstBind = 2
	w.locals[0] = value.True
	observe := w.Generated(code)
	for b.Loop() {
		if m, ok := observe(false); !ok || m != 1<<20-1 {
			b.Fatal(m)
		}
	}
}
