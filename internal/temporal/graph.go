// Package temporal checks labeled model graphs independently of enumeration.
package temporal

import (
	"context"
	"errors"
	"math"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

// Reader provides immutable rows with dense one-based IDs. Out includes
// legal stuttering, even on a vertex with no generated successors.
type Reader interface {
	Size() int
	Initial() []state.ID
	Facts(state.ID) Facts
	Out(state.ID) []Edge
}
type Facts struct{ True, Enabled []bool }
type Edge struct {
	To    state.ID
	Via   state.ActionID
	Taken []bool
}

type vertex struct {
	Facts
	first, end int
}

// Graph stores edges consecutively in breadth-first expansion order.
type Graph struct {
	roots    []state.ID
	vertices []vertex
	edges    []Edge
	targets  map[int]state.View // concrete successors differing from their VIEW representative
}

func (g *Graph) Size() int               { return len(g.vertices) }
func (g *Graph) Initial() []state.ID     { return g.roots }
func (g *Graph) Facts(id state.ID) Facts { return g.vertices[id-1].Facts }
func (g *Graph) Out(id state.ID) []Edge {
	v := g.vertices[id-1]
	return g.edges[v.first:v.end]
}

func (g *Graph) Record(from, to state.ID, via state.ActionID, fresh bool) error {
	if fresh {
		if int(to) != len(g.vertices)+1 {
			return errors.New("nonconsecutive temporal vertex")
		}
		g.vertices = append(g.vertices, vertex{})
	}
	if from == 0 {
		if fresh {
			g.roots = append(g.roots, to)
		}
		return nil
	}
	v := &g.vertices[from-1]
	if v.first == v.end {
		v.first = len(g.edges)
		g.edges = append(g.edges, Edge{To: from})
	} else if v.end != len(g.edges) {
		return errors.New("out-of-order expansion")
	}
	// Predecessors store one local edge index alongside a 32-bit state ID.
	if uint64(len(g.edges)-v.first) > math.MaxUint32 {
		return &source.Error{Kind: "unsupported", Message: "unsupported:temporal outdegree"}
	}
	g.edges = append(g.edges, Edge{To: to, Via: via})
	v.end = len(g.edges)
	return nil
}

// RecordView retains only exceptional targets. The caller supplies a
// stable concrete row for a merged transition and nil otherwise.
func (g *Graph) RecordView(from, to state.ID, via state.ActionID, fresh bool, target state.View) error {
	if err := g.Record(from, to, via, fresh); err != nil {
		return err
	}
	if from != 0 && target != nil {
		if g.targets == nil {
			g.targets = make(map[int]state.View)
		}
		g.targets[len(g.edges)-1] = target
	}
	return nil
}

// Transitions recovers the actions and exceptional concrete successors
// along a validated witness, including the closing transition.
func (g *Graph) Transitions(w *Witness) ([]state.ActionID, []state.View) {
	actions := make([]state.ActionID, len(w.States))
	var targets []state.View
	for j, v := range w.States {
		k := g.vertices[v-1].first + w.Edges[j]
		actions[j] = g.edges[k].Via
		if target := g.targets[k]; target != nil {
			if targets == nil {
				targets = make([]state.View, len(w.States))
			}
			targets[j] = target
		}
	}
	return actions, targets
}

type Evaluator struct {
	Lookup    func(state.ID) (state.View, error)
	Predicate func(p.StatePredicate, state.View) (bool, error)
	Enabled   func(p.FairAction, state.View) (bool, error)
	Occurs    func(p.FairAction, state.View, state.View) (bool, error)
}

// Only the incremental dense labels are capped here. Each action needs
// one bool per vertex and recorded edge plus one shared stuttering entry.
func (g *Graph) checkLabels(t *p.Temporal, limit int) error {
	for _, test := range t.Predicates {
		if test.Domain != nil {
			if g.Size() > limit {
				return &source.Error{Kind: "unsupported", Message: "unsupported:temporal label limit", Location: test.Domain.At}
			}
			limit -= g.Size()
		}
	}
	count := 0
	for _, a := range t.Actions {
		if a.Domain == nil {
			continue
		}
		count++
		rows := limit / count
		if g.Size() >= rows || len(g.edges) >= rows-g.Size() {
			return &source.Error{Kind: "unsupported", Message: "unsupported:fairness label limit", Location: a.Domain.At}
		}
	}
	return nil
}

// Label runs after safety exhaustion, outside any borrowed candidate callback.
// Synthetic stutters never change a subscript and have no incoming action ID.
func (g *Graph) Label(ctx context.Context, t *p.Temporal, e Evaluator) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := g.checkLabels(t, 256<<20); err != nil {
		return err
	}
	width := len(t.Predicates) + len(t.Actions)
	if width != 0 && g.Size() > math.MaxInt/width || len(t.Actions) != 0 && len(g.edges) > math.MaxInt/len(t.Actions) {
		return &source.Error{Kind: "unsupported", Message: "unsupported:temporal graph size"}
	}
	facts := make([]bool, g.Size()*width)
	taken := make([]bool, len(g.edges)*len(t.Actions))
	stutter := make([]bool, len(t.Actions))
	// A concrete stutter satisfies every [A]_v and no changing action.
	for _, index := range t.RequiredOnLoop {
		stutter[index] = true
	}
	var row state.View
	for j := range g.vertices {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := state.ID(j + 1)
		v := &g.vertices[j]
		borrowed, err := e.Lookup(id)
		if err != nil {
			return err
		}
		row = append(row[:0], borrowed...)
		v.True = facts[:len(t.Predicates)]
		v.Enabled = facts[len(t.Predicates):width]
		facts = facts[width:]
		for k, test := range t.Predicates {
			if v.True[k], err = e.Predicate(test, row); err != nil {
				return err
			}
		}
		for k, a := range t.Actions {
			if a.OccurrenceOnly {
				continue
			}
			if v.Enabled[k], err = e.Enabled(a, row); err != nil {
				return err
			}
		}
		// Empty adjacency lists still permit indefinite stuttering.
		if v.first == v.end {
			v.first = len(g.edges)
			g.edges = append(g.edges, Edge{To: id, Taken: stutter})
			v.end = len(g.edges)
			continue
		}
		for i := v.first; i < v.end; i++ {
			if err = ctx.Err(); err != nil {
				return err
			}
			edge := &g.edges[i]
			edge.Taken = taken[:len(t.Actions)]
			taken = taken[len(t.Actions):]
			dst := g.targets[i]
			if edge.To == id && dst == nil {
				edge.Taken = stutter
				continue
			}
			if len(t.Actions) == 0 {
				continue
			}
			if dst == nil {
				dst, err = e.Lookup(edge.To)
				if err != nil {
					return err
				}
			}
			for k, a := range t.Actions {
				if edge.Taken[k], err = e.Occurs(a, row, dst); err != nil {
					return err
				}
			}
		}
	}
	return ctx.Err()
}
