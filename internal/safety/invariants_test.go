package safety

import (
	"context"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

func TestInheritedInvariants(t *testing.T) {
	var calls []int
	c := Checks{Predicate: func(id int, row state.View) (bool, error) {
		calls = append(calls, id)
		return id != 3, nil
	}}
	rule := program.Rule{Name: "Safe", Expr: 8}
	clauses := []program.InvariantClause{
		{Expr: 1, Reads: 1}, {Expr: 2}, {Expr: 3, Rule: rule, Reads: 2, Indexed: [2]uint64{0, 2}}, {Expr: 4},
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := c.Successor(ctx, clauses, func(clause program.InvariantClause, a, b state.View) (bool, error) {
		calls = append(calls, clause.Expr)
		return false, nil
	})
	from, to := state.View{0, 0}, state.View{0, 4}
	if k, r, err := run(from, to); k != "invariant" || r != rule || err != nil || !slices.Equal(calls, []int{2, 3}) {
		t.Fatal(k, r, err, calls)
	}
	calls = nil
	if _, r, err := run(from, from); r.Name != "" || err != nil || !slices.Equal(calls, []int{2, 4}) {
		t.Fatal(r, err, calls)
	}
	calls = nil
	if _, r, err := c.Successor(ctx, clauses, nil)(from, to); r != rule || err != nil || !slices.Equal(calls, []int{2, 3}) {
		t.Fatal(r, err, calls)
	}
	cancel()
	if _, _, err := run(from, to); err != context.Canceled {
		t.Fatal(err)
	}
	if c.Successor(ctx, nil, nil) != nil {
		t.Fatal("empty plan must not replace State")
	}
}

func BenchmarkInheritedInvariants(b *testing.B) {
	run := fixture().Successor(b.Context(), []program.InvariantClause{{Reads: 1}, {Reads: 2}, {Reads: 4}}, nil)
	from, to := state.View{0, 0, 0}, state.View{0, 0, 4}
	for b.Loop() {
		if _, r, err := run(from, to); err != nil || r.Name != "" {
			b.Fatal(r, err)
		}
	}
}
