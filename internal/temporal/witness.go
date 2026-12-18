package temporal

import (
	"context"
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

// Edges are outgoing adjacency indices, including the final edge to
// the one-based Loop. Two edges can share an action and destination
// but have distinct concrete successors and fairness labels under VIEW.
type Witness struct {
	States []state.ID
	Edges  []int
	Loop   int
}

func (x *product) walk(ctx context.Context, required []link, member []bool) (*Witness, error) {
	first := required[0].from
	w := &Witness{States: []state.ID{first}}
	// Recover the finite phases before projecting to model IDs. Do not duplicate
	// the trigger at the boundary between the two predecessor tables.
	for _, parents := range [][]route{x.pending, x.triggered, x.prefix} {
		if parents == nil {
			continue
		}
		v := w.States[len(w.States)-1]
		for parents[v].from != v {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			w.Edges = append(w.Edges, int(parents[v].edge))
			v = parents[v].from
			w.States = append(w.States, v)
		}
	}
	slices.Reverse(w.States)
	slices.Reverse(w.Edges)
	w.Loop = len(w.States)
	for j, l := range required {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		edge := x.g.Edge(l.from, l.index)
		w.Edges = append(w.Edges, l.index)
		w.States = append(w.States, edge.To)
		target := required[(j+1)%len(required)].from
		if edge.To != target {
			if err := x.connect(ctx, w, edge.To, target, member); err != nil {
				return nil, err
			}
		}
	}
	w.States = w.States[:len(w.States)-1]
	return w, nil
}

func (x *product) connect(ctx context.Context, w *Witness, start, target state.ID, member []bool) error {
	parents := make([]route, len(member))
	parents[start] = route{from: start}
	queue := make([]state.ID, 1, len(member))
	queue[0] = start
	for head := 0; head < len(queue) && parents[target].from == 0; head++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		v := queue[head]
		for i := range x.g.OutDegree(v) {
			e := x.g.Edge(v, i)
			if member[e.To] && parents[e.To].from == 0 && x.permitted(e) {
				parents[e.To] = route{v, uint32(i)}
				queue = append(queue, e.To)
			}
		}
	}
	if parents[target].from == 0 {
		return invalid
	}
	i, j := len(w.States), len(w.Edges)
	for v := target; v != start; v = parents[v].from {
		if err := ctx.Err(); err != nil {
			return err
		}
		w.States = append(w.States, v)
		w.Edges = append(w.Edges, int(parents[v].edge))
	}
	slices.Reverse(w.States[i:])
	slices.Reverse(w.Edges[j:])
	return nil
}

// Replay uses the semantics of infinite repetition directly, independent
// of component membership, monitor branches and acceptance marks.
func validate(ctx context.Context, g Reader, m Monitor, w *Witness) error {
	if w.Loop < 1 || w.Loop > len(w.States) || len(w.States) != len(w.Edges) || !slices.Contains(g.Initial(), w.States[0]) {
		return invalid
	}
	type status struct{ taken, enabled, disabled bool }
	fair := make([]status, len(m.Assumptions)+1)
	pending, loopTarget := false, false
	goal := m.Goal
	triggered, failed := false, false
	seenFalse := make([]bool, goal.Alternatives)
	if goal.Kind == p.InitialAlways || goal.Kind == p.InitialEventually {
		if !g.Facts(w.States[0]).True[goal.Trigger] {
			return invalid
		}
		triggered = true
	}
	for i, v := range w.States {
		if err := ctx.Err(); err != nil {
			return err
		}
		j := i + 1
		if j == len(w.States) {
			j = w.Loop - 1
		}
		k := w.Edges[i]
		if k < 0 || k >= g.OutDegree(v) {
			return invalid
		}
		edge := g.Edge(v, k)
		if edge.To != w.States[j] || i >= w.Loop-1 && !m.satisfiesSuffix(edge) {
			return invalid
		}
		f := g.Facts(v)
		switch goal.Kind {
		case p.Eventually, p.InitialEventually:
			if f.True[goal.Target] {
				return invalid
			}
		case p.LeadsTo:
			q := f.True[goal.Target]
			pending = (pending || f.True[goal.Trigger]) && !q
			loopTarget = loopTarget || i >= w.Loop-1 && q
		case p.Recurs:
			if i >= w.Loop-1 && f.True[goal.Target] {
				return invalid
			}
		case p.SomeStabilizes:
			triggered = triggered || allTriggered(goal, f.True)
			if i >= w.Loop-1 {
				for j := range seenFalse {
					seenFalse[j] = seenFalse[j] || !f.True[goal.Target+2*j]
				}
			}
		case p.StabilizesAfter:
			triggered = triggered || f.True[goal.Trigger]
			failed = failed || i >= w.Loop-1 && !f.True[goal.Target]
		case p.Stabilizes:
			failed = failed || i >= w.Loop-1 && !f.True[goal.Target]
		case p.RecurringAction:
			if i >= w.Loop-1 && edge.Taken[goal.Fairness.Action] {
				return invalid
			}
		case p.InitialAlways, p.AlwaysAfter:
			triggered = triggered || f.True[goal.Trigger]
			failed = failed || triggered && !f.True[goal.Target]
		case p.Fair:
			// Checked below from the observations on the loop.
		default:
			return invalid
		}
		if i < w.Loop-1 {
			continue
		}
		observe := func(k int, a p.Fairness) {
			s := &fair[k]
			s.taken = s.taken || edge.Taken[a.Action]
			s.enabled = s.enabled || f.Enabled[a.Action]
			s.disabled = s.disabled || !f.Enabled[a.Action]
		}
		for k, a := range m.Assumptions {
			observe(k, a)
		}
		if goal.Kind == p.Fair {
			observe(len(m.Assumptions), goal.Fairness)
		}
	}
	holds := func(s status, a p.Fairness) bool {
		if a.Strong {
			return s.taken || !s.enabled
		}
		return s.taken || s.disabled
	}
	for j, a := range m.Assumptions {
		if !holds(fair[j], a) {
			return invalid
		}
	}
	if goal.Kind == p.Fair && holds(fair[len(m.Assumptions)], goal.Fairness) {
		return invalid
	}
	if (goal.Kind == p.InitialAlways || goal.Kind == p.AlwaysAfter || goal.Kind == p.Stabilizes) && !failed {
		return invalid
	}
	if goal.Kind == p.SomeStabilizes && (!triggered || slices.Contains(seenFalse, false)) {
		return invalid
	}
	if goal.Kind == p.StabilizesAfter && (!triggered || !failed) {
		return invalid
	}
	if goal.Kind == p.LeadsTo && (!pending || loopTarget) {
		return invalid
	}
	return ctx.Err()
}
