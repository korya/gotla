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
	if k, n, err := c.State(state.View{4}, true); err != nil || k != "initial" || n.Name != "Seed" {
		t.Fatal(k, n, err)
	}
	if _, n, err := c.State(state.View{4}, false); err != nil || n.Name != "" {
		t.Fatal(n, err)
	}
	if k, n, err := c.State(state.View{8}, true); err != nil || k != "invariant" || n.Name != "Safe" {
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
		if _, name, e := c.State(v, true); e != nil || name.Name != "" {
			b.Fatal(name, e)
		}
	}
}

func TestSplit(t *testing.T) {
	c := fixture()
	c.Code.Initial[0].Name = "Ref"
	c.Code.Actions = []program.Rule{{Name: "Ref", Expr: 2}, {Name: "Ref", Expr: 3}}
	c.Code.Constraints = []program.Rule{{Expr: 4}}
	c.Code.ActionConstraints = []program.Rule{{Expr: 5}}
	var calls [6]int
	c.Predicate = func(id int, v state.View) (bool, error) { calls[id]++; return id != 1 || v[0] == 0, nil }
	c.Pair = func(id int, from, to state.View) (bool, error) {
		calls[id]++
		if from[0] != 0 || to[0] != 4 {
			t.Fatal(from, to)
		}
		return id != 3, nil
	}
	a, b := state.View{0}, state.View{4}
	for _, pair := range [][2]state.View{{nil, a}, {a, b}} {
		if ok, err := c.Admit(pair[0], pair[1]); err != nil || !ok {
			t.Fatal(err)
		}
		if kind, _, err := c.State(pair[1], pair[0] == nil); err != nil || kind != "" {
			t.Fatal(err, kind)
		}
	}
	rule, err := c.Edge(a, b)
	if err != nil || rule.Name != "Ref" || rule.Expr != 3 || calls != [6]int{2, 1, 1, 1, 2, 1} {
		t.Fatal(err, rule, calls)
	}
}
