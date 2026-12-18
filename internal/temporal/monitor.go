package temporal

import (
	"context"
	"errors"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

type Monitor struct {
	Goal           p.Goal
	Assumptions    []p.Fairness
	RequiredOnLoop []int
}

// A route with from == 0 is unreachable. A root points to itself.
type route struct {
	from state.ID
	edge uint32 // index within the outgoing edges of from
}

type product struct {
	g Reader
	Monitor
	prefix, triggered, pending []route
	excluded                   []bool // forbidden in the repeating suffix, still legal in a prefix
	retry                      bool
}

// Build the finite part of a counterexample before searching for a fair
// repeating suffix. Keep predecessors for each phase so a shorter route
// that missed the trigger cannot replace the actual witness.
func prepare(ctx context.Context, g Reader, m Monitor) (*product, error) {
	x := &product{g: g, Monitor: m, excluded: make([]bool, g.Size()+1)}
	goal := m.Goal
	roots := g.Initial()
	var err error
	switch goal.Kind {
	case p.InitialEventually, p.InitialAlways:
		// A state antecedent outside [] is evaluated only at time zero.
		var selected []state.ID
		for _, v := range roots {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if g.Facts(v).True[goal.Trigger] {
				selected = append(selected, v)
			}
		}
		roots = selected
	case p.LeadsTo, p.AlwaysAfter, p.StabilizesAfter, p.SomeStabilizes:
		x.prefix, roots, err = x.until(ctx, roots, goal.Trigger, true)
		if err != nil {
			return nil, err
		}
	}
	if goal.Kind == p.InitialAlways || goal.Kind == p.AlwaysAfter {
		// Once Q has failed, any fair continuation is a counterexample.
		x.triggered, roots, err = x.until(ctx, roots, goal.Target, false)
		if err != nil {
			return nil, err
		}
	}
	avoid := goal.Kind == p.LeadsTo || goal.Kind == p.Eventually || goal.Kind == p.InitialEventually
	x.pending, err = x.reach(ctx, roots, avoid)
	return x, err
}

func (x *product) until(ctx context.Context, roots []state.ID, fact int, want bool) ([]route, []state.ID, error) {
	parents, err := x.reach(ctx, roots, false)
	if err != nil {
		return nil, nil, err
	}
	var next []state.ID
	for id := 1; id < len(parents); id++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		v := state.ID(id)
		if parents[v].from == 0 {
			continue
		}
		truth := x.g.Facts(v).True
		if x.Goal.Kind == p.SomeStabilizes {
			if allTriggered(x.Goal, truth) {
				next = append(next, v)
			}
		} else if truth[fact] == want {
			next = append(next, v)
		}
	}
	return parents, next, nil
}

// Negating [](exists i: P_i => eventually always Q_i) requires a
// single trigger state with every P_i and a fair suffix that visits
// each !Q_i infinitely often. The visits may occur on different edges.
func allTriggered(g p.Goal, truth []bool) bool {
	for i := range g.Alternatives {
		if !truth[g.Trigger+2*i] {
			return false
		}
	}
	return true
}

func (x *product) reach(ctx context.Context, roots []state.ID, avoid bool) ([]route, error) {
	parent := make([]route, x.g.Size()+1)
	queue := make([]state.ID, 0, x.g.Size())
	add := func(id state.ID, r route) {
		if parent[id].from == 0 && (!avoid || !x.g.Facts(id).True[x.Goal.Target]) {
			parent[id] = r
			queue = append(queue, id)
		}
	}
	for _, id := range roots {
		add(id, route{from: id})
	}
	for j := 0; j < len(queue); j++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		v := queue[j]
		for i := range x.g.OutDegree(v) {
			e := x.g.Edge(v, i)
			if i%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			add(e.To, route{v, uint32(i)})
		}
	}
	return parent, nil
}

func (x *product) allowed(v state.ID) bool {
	if x.excluded[v] || x.pending[v].from == 0 {
		return false
	}
	// []<>Q permits Q in the prefix but nowhere on the failing loop.
	if x.Goal.Kind == p.Recurs {
		return !x.g.Facts(v).True[x.Goal.Target]
	}
	enabled := x.g.Facts(v).Enabled
	if x.Goal.Kind == p.Fair && !x.Goal.Fairness.Strong && !enabled[x.Goal.Fairness.Action] {
		return false
	}
	return true
}

// Only cycle search and loop reconstruction use this filter. Prefix
// reachability must still cross edges that violate a suffix assumption.
func (m Monitor) satisfiesSuffix(e Edge) bool {
	for _, index := range m.RequiredOnLoop {
		if !e.Taken[index] {
			return false
		}
	}
	return true
}

func (x *product) permitted(e Edge) bool {
	if !x.satisfiesSuffix(e) {
		return false
	}
	return (x.Goal.Kind != p.Fair && x.Goal.Kind != p.RecurringAction) || !e.Taken[x.Goal.Fairness.Action]
}

// Check returns a validated closed walk on violation. Only an exhausted
// search returns neither a witness nor an error.
func Check(ctx context.Context, g Reader, m Monitor) (*Witness, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	x, err := prepare(ctx, g, m)
	if err != nil {
		return nil, err
	}
	for {
		x.retry = false
		w, err := x.components(ctx)
		if err != nil {
			return nil, err
		}
		if w != nil {
			if err = validate(ctx, g, m, w); err != nil {
				return nil, err
			}
			return w, nil
		}
		if !x.retry {
			return nil, ctx.Err()
		}
	}
}

type frame struct {
	id   state.ID
	next int
}

// Iterative Tarjan traversal over the suffix of the product. Filter
// permanently disabled branches before finding components, since an
// unfair component can contain a fair subcycle.
func (x *product) components(ctx context.Context) (*Witness, error) {
	n := x.g.Size() + 1
	index, low := make([]int, n), make([]int, n)
	member := make([]bool, n)
	var stack []state.ID
	var dfs []frame
	seq := 0
	enter := func(v state.ID) {
		seq++
		index[v], low[v] = seq, seq
		stack = append(stack, v)
		dfs = append(dfs, frame{id: v})
	}
	for i := 1; i < n; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if index[i] != 0 || !x.allowed(state.ID(i)) {
			continue
		}
		enter(state.ID(i))
		for len(dfs) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			f := &dfs[len(dfs)-1]
			v := f.id
			if f.next < x.g.OutDegree(v) {
				e := x.g.Edge(v, f.next)
				f.next++
				t := e.To
				if index[t] < 0 || !x.permitted(e) || !x.allowed(t) {
					continue
				}
				if index[t] == 0 {
					enter(t)
				} else {
					low[v] = min(low[v], index[t])
				}
				continue
			}
			dfs = dfs[:len(dfs)-1]
			if len(dfs) > 0 {
				parent := dfs[len(dfs)-1].id
				low[parent] = min(low[parent], low[v])
			}
			if low[v] != index[v] {
				continue
			}
			start := len(stack)
			for {
				start--
				u := stack[start]
				index[u] = -1
				member[u] = true
				if u == v {
					break
				}
			}
			component := stack[start:]
			w, err := x.accept(ctx, component, member)
			if err != nil || w != nil {
				return w, err
			}
			for _, u := range component {
				member[u] = false
			}
			stack = stack[:start]
		}
	}
	return nil, nil
}

type link struct {
	from  state.ID
	index int
}

// A projected self-loop may represent a changing action that supplies
// the only occurrence of a fairness obligation in a larger component.
func (x *product) takesFairAction(e Edge) bool {
	for _, a := range x.Assumptions {
		if e.Taken[a.Action] {
			return true
		}
	}
	return false
}

// Each acceptance set needs one internal edge.
func (x *product) accept(ctx context.Context, component []state.ID, member []bool) (*Witness, error) {
	var required []link
	var any link
	marks := make([]bool, len(x.Assumptions))
	needEnabled := x.Goal.Kind == p.Fair && x.Goal.Fairness.Strong
	// A counterexample to <>[]Q visits a state violating Q infinitely
	// often. Keep the rest of the component available to meet fairness.
	failures := make([]bool, x.Goal.Alternatives)
	remaining := len(failures)
	needFalse := x.Goal.Kind == p.Stabilizes || x.Goal.Kind == p.StabilizesAfter
	for _, v := range component {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		facts := x.g.Facts(v)
		en := facts.Enabled
		for i := range x.g.OutDegree(v) {
			e := x.g.Edge(v, i)
			if i%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !member[e.To] || !x.permitted(e) || len(component) > 1 && e.To == v && !x.takesFairAction(e) {
				continue
			}
			any = link{v, i}
			add := false
			for j, a := range x.Assumptions {
				if !marks[j] && (e.Taken[a.Action] || !a.Strong && !en[a.Action]) {
					marks[j] = true
					add = true
				}
			}
			if needEnabled && en[x.Goal.Fairness.Action] {
				add = true
				needEnabled = false
			}
			if remaining > 0 {
				for j, seen := range failures {
					if !seen && !facts.True[x.Goal.Target+2*j] {
						failures[j] = true
						remaining--
						add = true
					}
				}
			}
			if needFalse && !facts.True[x.Goal.Target] {
				add = true
				needFalse = false
			}
			if add {
				required = append(required, any)
			}
		}
	}
	if any.from == 0 || needEnabled || needFalse || remaining != 0 {
		return nil, nil
	}
	// A missing weak mark rules out every subcycle. For strong fairness,
	// when there is no internal occurrence, every fair subcycle must avoid
	// each enabled state. Remove just those states and recompute components.
	// This explores the disabled branch only where it is necessary, without
	// enumerating the power set of strong assumptions.
	for j, a := range x.Assumptions {
		if !marks[j] && !a.Strong {
			return nil, nil
		}
	}
	removed := false
	for j, a := range x.Assumptions {
		if marks[j] {
			continue
		}
		for _, v := range component {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if x.g.Facts(v).Enabled[a.Action] {
				x.excluded[v] = true
				removed = true
			}
		}
	}
	if removed {
		x.retry = true
		return nil, nil
	}
	if len(required) == 0 {
		required = append(required, any)
	}
	return x.walk(ctx, required, member)
}

var invalid = errors.New("invalid temporal witness")
