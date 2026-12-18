package trace

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type rows []state.View

func (r rows) Lookup(id state.ID) (state.View, error) { return r[id-1], nil }
func TestTrace(t *testing.T) {
	p := &program.Program{Steps: []program.Step{{Name: "Init"}, {Name: "Advance"}}, Variables: []string{"x"}}
	states := rows{{0}, {4}}
	var parents Table
	parents.Append(Parent{})
	parents.Append(Parent{From: 1, Action: 1})
	last := state.View{8}
	tr, e := parents.Build(t.Context(), p, states, 2, last, 1, nil)
	states[0][0] = 8
	last[0] = 0
	if e != nil || len(tr.States) != 3 || tr.States[0]["x"] != "0" || tr.States[2]["x"] != "2" || tr.Steps[1].Action != "Advance" {
		t.Fatal(tr, e)
	}
	parents.rows.At(0).From = 2
	if _, e = parents.Build(t.Context(), p, states, 2, nil, 0, nil); e == nil {
		t.Fatal("cycle")
	}
}

func BenchmarkTrace(b *testing.B) {
	p := &program.Program{Steps: []program.Step{{}}, Variables: []string{"x"}}
	states := make(rows, 32)
	var parents Table
	for i := range states {
		states[i] = state.View{value.Word(i * 4)}
		parents.Append(Parent{From: state.ID(i)})
	}
	ctx := b.Context()
	for b.Loop() {
		tr, e := parents.Build(ctx, p, states, 32, nil, 0, nil)
		if e != nil || len(tr.States) != 32 {
			b.Fatal(e)
		}
	}
}

type collectionRows struct {
	rows
	pool value.Pool
}

func (r *collectionRows) Text(row state.View, i int) string { return r.pool.Text(row[i]) }
func BenchmarkCompositeTrace(b *testing.B) {
	r := &collectionRows{}
	p := &program.Program{Steps: []program.Step{{}}, Variables: []string{"x"}}
	var parents Table
	for i := range 32 {
		v := r.pool.Tuple([]value.Word{value.Int(i), value.True})
		r.rows = append(r.rows, state.View{r.pool.Keep(v)})
		r.pool.Reset(0)
		parents.Append(Parent{From: state.ID(i)})
	}
	ctx := b.Context()
	for b.Loop() {
		tr, err := parents.Build(ctx, p, r, 32, nil, 0, nil)
		if err != nil || tr.States[31]["x"] != "<<31, TRUE>>" {
			b.Fatal(err)
		}
	}
	b.ReportMetric(32, "states/op")
}

func TestLoop(t *testing.T) {
	p := &program.Program{Variables: []string{"x"}, Steps: []program.Step{{Name: "Init"}, {Name: "Forward"}, {Name: "Return"}}}
	r := rows{{0}, {4}, {8}}
	ids := []state.ID{1, 2, 3, 2}
	actions := []state.ActionID{1, 1, 2, 1}
	tr, err := Loop(t.Context(), p, r, ids, actions, 3, nil, nil)
	r[1][0] = 0
	if err != nil || tr.Loop != 3 || tr.Steps[3].Action != "Return" || tr.States[3]["x"] != "1" {
		t.Fatal(tr, err)
	}
	for _, bad := range []int{0, 5} {
		if _, err = Loop(t.Context(), p, r, ids, actions, bad, nil, nil); err == nil {
			t.Fatal(bad)
		}
	}
}
func BenchmarkLoop(b *testing.B) {
	p := &program.Program{Variables: []string{"x"}, Steps: []program.Step{{Name: "Init"}, {Name: "Step"}}}
	r := rows{{0}, {4}}
	ids := make([]state.ID, 32)
	actions := make([]state.ActionID, 32)
	for j := range ids {
		ids[j] = state.ID(j%2 + 1)
		actions[j] = 1
	}
	for b.Loop() {
		if tr, err := Loop(b.Context(), p, r, ids, actions, 3, nil, nil); err != nil || tr.Loop != 3 || len(tr.States) != 32 {
			b.Fatal(err)
		}
	}
}

// Stop after a known number of parent visits without relying on a timer.
type cancelAfter struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (c *cancelAfter) Err() error {
	if c.remaining == 0 {
		c.cancel()
	}
	c.remaining--
	return c.Context.Err()
}

func TestTraceBoundsAndCancellation(t *testing.T) {
	const n = 4097
	var parents Table
	states := make(rows, n)
	for i := range states {
		parents.Append(Parent{From: state.ID(i)})
	}
	p := &program.Program{Steps: []program.Step{{Name: "Move"}}}
	if tr, err := parents.Build(t.Context(), p, states, n+1, nil, 0, nil); err == nil || tr != nil {
		t.Fatal("accepted missing parent")
	}
	for _, visits := range []int{257, n + 257} {
		ctx, cancel := context.WithCancel(t.Context())
		c := &cancelAfter{ctx, cancel, visits}
		tr, err := parents.Build(c, p, states, n, nil, 0, nil)
		cancel()
		if err != context.Canceled || tr != nil {
			t.Fatalf("after %d visits: %v", visits, err)
		}
	}
}
