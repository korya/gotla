package temporal

import (
	"context"
	"errors"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

type Monitor struct {
	Goal        p.Goal
	Assumptions []p.Fairness
}

// A route with from == 0 is unreachable. A root points to itself.
type route struct {
	from state.ID
	via  state.ActionID
}

type product struct {
	g Reader
	Monitor
	prefix, pending []route
	excluded        []bool // forbidden in the repeating suffix, still legal in a prefix
	retry           bool
}

// The supported formulas only need two finite phases before the repeating
// suffix. Keep a separate predecessor for each phase of a model vertex.
// For P ~> Q the second search starts precisely at reachable P /\ ~Q
// states. Once committed, the monitor must avoid Q forever.
func prepare(ctx context.Context, g Reader, m Monitor) (*product, error) {
	x := &product{g: g, Monitor: m, excluded: make([]bool, g.Size()+1)}
	var err error
	if m.Goal.Kind == p.LeadsTo {
		x.prefix, err = x.reach(ctx, g.Initial(), false)
		if err != nil {
			return nil, err
		}
		var triggers []state.ID
		for id := 1; id < len(x.prefix); id++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			v := state.ID(id)
			if x.prefix[v].from != 0 && g.Facts(v).True[m.Goal.Trigger] {
				triggers = append(triggers, v)
			}
		}
		x.pending, err = x.reach(ctx, triggers, true)
	} else {
		x.pending, err = x.reach(ctx, g.Initial(), m.Goal.Kind == p.Eventually)
	}
	return x, err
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
		for i, e := range x.g.Out(v) {
			if i%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			add(e.To, route{v, e.Via})
		}
	}
	return parent, nil
}

func (x *product) allowed(v state.ID) bool {
	if x.excluded[v] || x.pending[v].from == 0 {
		return false
	}
	enabled := x.g.Facts(v).Enabled
	if x.Goal.Kind == p.Fair && !x.Goal.Fairness.Strong && !enabled[x.Goal.Fairness.Action] {
		return false
	}
	return true
}

func (x *product) permitted(e Edge) bool {
	return x.Goal.Kind != p.Fair || !e.Taken[x.Goal.Fairness.Action]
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
			out := x.g.Out(v)
			if f.next < len(out) {
				e := out[f.next]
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
	from state.ID
	edge Edge
}

// Each acceptance set needs one internal edge. In a nonsingleton
// component any mark on a stutter is also on a changing outgoing edge
// from the same source, since a stutter cannot take a fair action.
func (x *product) accept(ctx context.Context, component []state.ID, member []bool) (*Witness, error) {
	var required []link
	var any link
	marks := make([]bool, len(x.Assumptions))
	needEnabled := x.Goal.Kind == p.Fair && x.Goal.Fairness.Strong
	for _, v := range component {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		en := x.g.Facts(v).Enabled
		for i, e := range x.g.Out(v) {
			if i%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !member[e.To] || !x.permitted(e) || len(component) > 1 && e.To == v {
				continue
			}
			any = link{v, e}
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
			if add {
				required = append(required, any)
			}
		}
	}
	if any.from == 0 || needEnabled {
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
