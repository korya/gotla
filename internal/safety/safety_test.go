package safety

import (
	"testing"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

func fixture() Checks {
	return Checks{Code: &program.Program{Initial: []program.Rule{{Name: "Seed", Expr: 1}}, Invariants: []program.Rule{{Name: "Safe", Expr: 0}}, Locations: []source.Location{{Line: 4}, {Line: 5}}},
		Predicate: func(id int, v state.View) (bool, error) { return id == 0 && v[0] < 8 || id == 1 && v[0] == 0, nil }}
}

func TestChecks(t *testing.T) {
	c := fixture()
	if k, n, err := c.State(state.View{4}, true); err != nil || k != "initial" || n != "Seed" {
		t.Fatal(k, n, err)
	}
	if _, n, err := c.State(state.View{4}, false); err != nil || n != "" {
		t.Fatal(n, err)
	}
	if k, n, err := c.State(state.View{8}, true); err != nil || k != "invariant" || n != "Safe" {
		t.Fatal(k, n, err)
	}
	c.Code.Assumptions = []program.Rule{{Expr: 0}}
	c.Code.Constants = []program.Rule{{Name: "P", Expr: 1}}
	for fail := 0; fail <= 2; fail++ {
		calls := 0
		c.Predicate = func(i int, v state.View) (bool, error) { calls++; return i != fail, nil }
		e := c.Before()
		if fail == 2 {
			if e != nil {
				t.Fatal(e)
			}
			continue
		}
		if a, ok := e.(*source.Error); !ok || a.Location.Line != 4+fail || calls != 1+fail {
			t.Fatal(e, calls)
		}
	}
}

func BenchmarkCheck(b *testing.B) {
	c := fixture()
	v := state.View{0}
	for b.Loop() {
		if _, name, e := c.State(v, true); e != nil || name != "" {
			b.Fatal(name, e)
		}
	}
}
