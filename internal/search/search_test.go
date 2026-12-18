package search

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type graph struct {
	seeds []int
	edges [][]int
	after error
}

func (g graph) Initial(ctx context.Context, emit state.Emit) error {
	return send(ctx, 0, g.seeds, emit)
}

func (g graph) Next(ctx context.Context, row state.View, emit state.Emit) error {
	if err := send(ctx, 1, g.edges[row[0]>>2], emit); err != nil {
		return err
	}
	return g.after
}

func send(ctx context.Context, a state.ActionID, ids []int, emit state.Emit) error {
	v := state.View{0}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		v[0] = value.Word(id * 4)
		err := emit(a, v)
		v[0] = 9999
		if err != nil {
			return err
		}
	}
	return nil
}

type dictionary struct {
	ids  map[value.Word]state.ID
	rows []state.View
}

func newDictionary() *dictionary { return &dictionary{ids: map[value.Word]state.ID{}} }
func (d *dictionary) Intern(v state.View) (state.ID, bool, error) {
	if id, ok := d.ids[v[0]]; ok {
		return id, false, nil
	}
	d.rows = append(d.rows, slices.Clone(v))
	id := state.ID(len(d.rows))
	d.ids[v[0]] = id
	return id, true, nil
}

func (d *dictionary) Lookup(id state.ID) (state.View, error) { return d.rows[id-1], nil }
func valid(state.View, bool) (string, program.Rule, error)   { return "", program.Rule{}, nil }
func machine() *program.Program {
	return &program.Program{Variables: []string{"x"}, Checks: []string{"OK", "deadlock"}, Deadlock: "deadlock", Steps: []program.Step{{Name: "Init"}, {Name: "Move"}}}
}

func TestSearch(t *testing.T) {
	g := graph{seeds: []int{0, 0}, edges: [][]int{{1, 2}, {3}, {3}, {3}}}
	states, edges := 0, 0
	checks := Checks{State: func(row state.View, seed bool) (string, program.Rule, error) { states++; return valid(row, seed) }, Edge: func(a, b state.View) (program.Rule, error) { edges++; return program.Rule{}, nil }}
	p := machine()
	run := func() {
		t.Helper()
		r, e := Explore(t.Context(), p, g, newDictionary(), checks)
		if e != nil || !r.Exhaustive || r.Count != 4 || states != 4 || edges != 5 {
			t.Fatal(r, e, states, edges)
		}
	}
	run()
	checks.Edge = func(a, b state.View) (program.Rule, error) {
		if a[0] == 8 && b[0] == 12 {
			return program.Rule{Name: "Edge"}, nil
		}
		return program.Rule{}, nil
	}
	r, e := Explore(t.Context(), p, g, newDictionary(), checks)
	if e != nil || r.Kind != "action" || len(r.Trace.States) != 3 || r.Trace.States[1]["x"] != "2" || r.Trace.States[2]["x"] != "3" {
		t.Fatal(r, e)
	}
	g.edges[3] = nil
	r, e = Explore(t.Context(), p, g, newDictionary(), Checks{State: valid})
	if e != nil || r.Kind != "deadlock" || len(r.Trace.States) != 3 || r.Trace.States[1]["x"] != "1" {
		t.Fatal(r, e)
	}
	stop := errors.New("enumeration stopped")
	g.after = stop
	if r, e := Explore(t.Context(), p, g, newDictionary(), Checks{State: valid}); e != stop || r.Outcome != "" {
		t.Fatal(r, e)
	}
}

func TestAdmission(t *testing.T) {
	p := machine()
	for _, seed := range []bool{false, true} {
		g := graph{seeds: []int{0}, edges: [][]int{{1}}}
		test := Checks{Admit: func(from, to state.View) (bool, error) { return from == nil && !seed, nil }, State: valid}
		r, e := Explore(t.Context(), p, g, newDictionary(), test)
		if e != nil || !r.Exhaustive || seed && r.Count != 0 || !seed && r.Count != 1 {
			t.Fatal(r, e)
		}
		test.State = func(v state.View, initial bool) (string, program.Rule, error) {
			if initial == seed {
				return "invariant", program.Rule{Name: "OK"}, nil
			}
			return valid(v, initial)
		}
		test.Edge = func(state.View, state.View) (program.Rule, error) {
			t.Fatal("checked edge before invariant")
			return program.Rule{}, nil
		}
		r, e = Explore(t.Context(), p, g, newDictionary(), test)
		if e != nil || r.Property != "OK" || len(r.Trace.States) != 2-boolInt(seed) {
			t.Fatal(r, e)
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func BenchmarkExplore(b *testing.B) {
	ctx := b.Context()
	p := machine()
	g := graph{seeds: []int{0}, edges: make([][]int, 128)}
	for i := range g.edges {
		g.edges[i] = []int{(i + 1) % 128, i}
	}
	for b.Loop() {
		r, e := Explore(ctx, p, g, newDictionary(), Checks{State: valid})
		if e != nil || r.Count != 128 {
			b.Fatal(r, e)
		}
	}
	b.ReportMetric(float64(b.N)*256/b.Elapsed().Seconds(), "edges/s")
}

func TestTemporalRecording(t *testing.T) {
	p := machine()
	p.Temporal = &program.Temporal{}
	g := graph{seeds: []int{0, 0, 1}, edges: [][]int{{1, 1, 2}, {0, 1}}}
	var edges [][3]int
	checks := Checks{State: valid, Admit: func(_, v state.View) (bool, error) { return v[0] != 8, nil }}
	run := func() (result.Result, error) { return Explore(t.Context(), p, g, newDictionary(), checks) }
	if _, err := run(); err == nil {
		t.Fatal("unchecked temporal pass")
	}
	checks.Record = func(from, to state.ID, via state.ActionID, fresh bool) error {
		flag := 0
		if fresh {
			flag = 1
		}
		edges = append(edges, [3]int{int(from), int(to), flag})
		return nil
	}
	if _, err := run(); err == nil {
		t.Fatal("missing completion")
	}
	checks.Complete = func(_ context.Context, n int) (result.Result, error) {
		if n != 2 {
			t.Fatal(n)
		}
		return result.Result{Outcome: "violation", Kind: "temporal"}, nil
	}
	r, err := run()
	want := [][3]int{{0, 1, 1}, {0, 1, 0}, {0, 2, 1}, {1, 2, 0}, {1, 2, 0}, {2, 1, 0}, {2, 2, 0}}
	if err != nil || r.Kind != "temporal" || !slices.Equal(edges, want) {
		t.Fatal(r, err, edges)
	}
	checks.Record = func(state.ID, state.ID, state.ActionID, bool) error { return context.Canceled }
	if _, err = run(); err != context.Canceled {
		t.Fatal(err)
	}
}

// Two seeds reach the last state by different actions, after several batches.
type converging struct{}

func (converging) Initial(ctx context.Context, emit state.Emit) error {
	return send(ctx, state.Initial, []int{0, 1}, emit)
}

func (converging) Next(ctx context.Context, row state.View, emit state.Emit) error {
	switch row[0] >> 2 {
	case 0:
		for i := 2; i <= 3840; i++ {
			if err := emit(1, state.View{value.Int(i)}); err != nil {
				return err
			}
		}
	case 1:
		return emit(2, state.View{value.Int(3840)})
	case 3840:
		return nil
	default:
		return emit(1, row)
	}
	return nil
}

func TestParentDiscovery(t *testing.T) {
	p := machine()
	p.Steps = append(p.Steps, program.Step{Name: "Return"})
	p.Steps[2].At.Line = 42
	checks := Checks{State: valid}
	checks.Project = func(from, to state.View) (map[string]string, error) {
		return map[string]string{"next": to[0].Text(nil)}, nil
	}
	// An existing row without a parent makes the first fresh ID invalid.
	broken := newDictionary()
	broken.rows = append(broken.rows, nil)
	if r, err := Explore(t.Context(), p, converging{}, broken, checks); err == nil || err.Error() != "nonconsecutive state ID" || r.Outcome != "" {
		t.Fatal("accepted a gap in state IDs", r, err)
	}
	witness := func(kind, seed, action string) *result.Trace {
		t.Helper()
		r, err := Explore(t.Context(), p, converging{}, newDictionary(), checks)
		if err != nil || r.Kind != kind || r.Trace == nil {
			t.Fatalf("expected %s, got %v, %v", kind, r, err)
		}
		tr := r.Trace
		if len(tr.States) != 2 || len(tr.Steps) != 2 || len(tr.Aliases) != 2 ||
			tr.States[0]["x"] != seed || tr.States[1]["x"] != "3840" ||
			tr.Steps[1].Action != action || tr.Aliases[0]["next"] != "3840" {
			t.Fatalf("wrong %s path: %+v", kind, tr)
		}
		return tr
	}
	witness("deadlock", "0", "Move")
	checks.Edge = func(from, to state.View) (program.Rule, error) {
		if from[0] == value.Int(1) {
			return program.Rule{Name: "NoReturn"}, nil
		}
		return program.Rule{}, nil
	}
	if tr := witness("action", "1", "Return"); tr.Steps[1].Line != 42 {
		t.Fatalf("wrong source for repeated edge: %+v", tr.Steps[1])
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	checks.State = func(v state.View, seed bool) (string, program.Rule, error) {
		if v[0] == value.Int(3840) {
			cancel()
		}
		return valid(v, seed)
	}
	if r, err := Explore(ctx, p, converging{}, newDictionary(), checks); err != context.Canceled || r.Outcome != "" {
		t.Fatal(r, err)
	}
}
