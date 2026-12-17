package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func aliasWorker() *Worker {
	code := &p.Program{Variables: []string{"x"}, Strings: []string{"next"}, Composite: true,
		Code: []p.Instr{{Value: value.String(0)}, {Op: p.After}, {Op: p.Record, B: 2}}, Args: []int{0, 1}}
	return New(&p.Program{Composite: true, Strings: code.Strings, Alias: &p.Alias{Code: code, Expr: 2}})
}

func TestAlias(t *testing.T) {
	w := aliasWorker()
	before := w.Pool.Mark()
	for i := range 3 {
		to := state.View{value.Int(i)}
		a, err := w.Project(state.View{0}, to)
		if err != nil || a["next"] != to[0].Text(nil) || before != w.Pool.Mark() {
			t.Fatal(a, err)
		}
	}
	w.code.Alias.Error = "unsupported display"
	if _, err := w.Project(nil, nil); err == nil {
		t.Fatal("lost error")
	}
}
func BenchmarkAlias(b *testing.B) {
	w := aliasWorker()
	from, to := state.View{0}, state.View{4}
	for b.Loop() {
		if a, err := w.Project(from, to); err != nil || a["next"] != "1" {
			b.Fatal(a, err)
		}
	}
}
