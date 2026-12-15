package trace

import (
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
	parents := Table{{}, {1, 1}}
	last := state.View{8}
	tr, e := parents.Build(t.Context(), p, states, 2, last, 1)
	states[0][0] = 8
	last[0] = 0
	if e != nil || len(tr.States) != 3 || tr.States[0]["x"] != "0" || tr.States[2]["x"] != "2" || tr.Steps[1].Action != "Advance" {
		t.Fatal(tr, e)
	}
	parents[0].From = 2
	if _, e = parents.Build(t.Context(), p, states, 2, nil, 0); e == nil {
		t.Fatal("cycle")
	}
}

func BenchmarkTrace(b *testing.B) {
	p := &program.Program{Steps: []program.Step{{}}, Variables: []string{"x"}}
	states := make(rows, 32)
	parents := make(Table, 32)
	for i := range states {
		states[i] = state.View{value.Word(i * 4)}
		parents[i].From = state.ID(i)
	}
	ctx := b.Context()
	for b.Loop() {
		tr, e := parents.Build(ctx, p, states, 32, nil, 0)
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
	parents := make(Table, 32)
	for i := range parents {
		v := r.pool.Tuple([]value.Word{value.Int(i), value.True})
		r.rows = append(r.rows, state.View{r.pool.Keep(v)})
		r.pool.Reset(0)
		parents[i].From = state.ID(i)
	}
	ctx := b.Context()
	for b.Loop() {
		tr, err := parents.Build(ctx, p, r, 32, nil, 0)
		if err != nil || tr.States[31]["x"] != "<<31, TRUE>>" {
			b.Fatal(err)
		}
	}
	b.ReportMetric(32, "states/op")
}
