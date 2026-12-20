package eval

import (
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// For each of two participants, emit the index of its current label.
// The table and the ordinary action tape share the same targets.
func processWorker(dispatch bool) *Worker {
	const arms = 13
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"pc"},
		Bounds: []p.Bound{{Domain: 2, Slots: []int{0}}},
		Code: []p.Instr{{Value: value.Int(1)}, {Value: value.Int(2)}, {Op: p.Range, B: 1},
			{Op: p.Current}, {Op: p.Local}, {Op: p.Apply, A: 3, B: 4}},
		Flow: []p.Instr{{Op: p.Each}, {Op: p.Reset}},
	}
	plan := &p.Plan{Program: c}
	targets := make(map[value.Word]int)
	for i := arms - 1; i > 0; i-- {
		c.Flow = append(c.Flow, p.Instr{Op: p.Split, A: 2 + arms - 1 + 4*i})
	}
	for i := range arms {
		label := value.String(uint32(i))
		targets[label] = len(c.Flow)
		at := len(c.Code)
		c.Code = append(c.Code, p.Instr{Value: label}, p.Instr{Op: p.Equal, A: 5, B: at}, p.Instr{Value: value.Int(i)})
		c.Flow = append(c.Flow, p.Instr{Op: p.Reset}, p.Instr{Op: p.Guard, B: at + 1}, p.Instr{Op: p.Bind, B: at + 2}, p.Instr{Op: p.Emit})
	}
	if dispatch {
		plan.Actions = map[int]p.ActionTable{2: {Targets: targets}}
	}
	return NewPlanned(plan)
}

func TestActionDispatch(t *testing.T) {
	for _, dispatch := range []bool{false, true} {
		w := processWorker(dispatch)
		var got []value.Word
		emit := func(_ state.ActionID, v state.View) error {
			got = append(got, v[0])
			return nil
		}
		for _, tc := range []struct {
			first, second uint32
			want          []value.Word
		}{
			{0, 12, []value.Word{value.Int(0), value.Int(12)}},
			{8, 3, []value.Word{value.Int(8), value.Int(3)}},
			{5, 5, []value.Word{value.Int(5), value.Int(5)}},
			{99, 7, []value.Word{value.Int(7)}},
		} {
			got = got[:0]
			row := state.View{w.Pool.Tuple([]value.Word{value.String(tc.first), value.String(tc.second)})}
			stop := errors.New("stop")
			if err := w.Next(t.Context(), row, func(state.ActionID, state.View) error { return stop }); err != stop {
				t.Fatal(err)
			}
			if err := w.Next(t.Context(), row, emit); err != nil || !slices.Equal(got, tc.want) {
				t.Fatal(dispatch, tc, got, err)
			}
		}
	}
}

func BenchmarkActionDispatch(b *testing.B) {
	for _, name := range []string{"scan", "table"} {
		b.Run(name, func(b *testing.B) {
			w := processWorker(name == "table")
			row := state.View{w.Pool.Tuple([]value.Word{value.String(5), value.String(12)})}
			count := 0
			emit := func(state.ActionID, state.View) error { count++; return nil }
			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				if err := w.Next(ctx, row, emit); err != nil {
					b.Fatal(err)
				}
			}
			if count != 2*b.N {
				b.Fatal(count)
			}
		})
	}
}

func TestIndexedActionReset(t *testing.T) {
	w := processWorker(true)
	w.code.PostArgs = true
	w.postSaved = []int{1}
	w.saved[0] = true
	for _, pc := range w.exec.plan.Actions[2].Targets {
		w.code.Flow[pc].B = 1
	}
	row := state.View{w.Pool.Tuple([]value.Word{value.String(3), value.String(12)})}
	count := 0
	err := w.Next(t.Context(), row, func(_ state.ActionID, v state.View) error {
		if w.saved[0] || w.postSaved[0] != 0 {
			t.Fatal("dispatch skipped argument reset")
		}
		w.saved[0] = true
		w.postSaved[0] = 1
		count++
		return nil
	})
	if err != nil || count != 2 {
		t.Fatal(err, count)
	}
}

func TestDirectBindBacktracking(t *testing.T) {
	c := &p.Program{
		Variables: []string{"x"}, Code: []p.Instr{{Op: p.Current}, {Value: value.Int(2)}},
		Flow: []p.Instr{{Op: p.Split, A: 4}, {Op: p.Bind}, {Op: p.Bind, B: 1}, {Op: p.Emit}, {Op: p.Mark, A: 2}, {Op: p.Bind, B: 1}, {Op: p.Emit}},
	}
	w := New(c)
	for _, x := range []int{1, 2} {
		var actions []state.ActionID
		err := w.Next(t.Context(), state.View{value.Int(x)}, func(a state.ActionID, v state.View) error {
			if v[0] != value.Int(2) {
				t.Fatal(v)
			}
			actions = append(actions, a)
			return nil
		})
		want := []state.ActionID{2}
		if x == 2 {
			want = []state.ActionID{1, 2}
		}
		if err != nil || !slices.Equal(actions, want) || w.set[0] || len(w.undo) != 0 {
			t.Fatal(err, x, actions)
		}
	}
}
