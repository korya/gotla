// Package temporal checks labeled model graphs independently of enumeration.
package temporal

import (
	"context"
	"errors"
	"math"

	"github.com/korya/gotla/internal/blocks"
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

// Reader provides immutable rows with dense one-based IDs. Edges include
// legal stuttering, even on a vertex with no generated successors.
type Reader interface {
	Size() int
	Initial() []state.ID
	Facts(state.ID) Facts
	OutDegree(state.ID) int
	Edge(state.ID, int) Edge // zero-based index within the source row
}
type Facts struct{ True, Enabled []bool }
type Edge struct {
	To    state.ID
	Via   state.ActionID
	Taken []bool
}

// Retain only offsets and IDs during exploration. Edge and Facts are
// read-only views built on demand once the label widths are known.
type vertex struct{ first, end int }
type transition struct {
	to  state.ID
	via state.ActionID
}

type labels struct {
	data  []bool
	width int
}

func (l labels) row(i int) []bool {
	start := i * l.width
	end := start + l.width
	return l.data[start:end:end]
}

// Graph stores edges consecutively in breadth-first expansion order.
type Graph struct {
	generated    *generatedLabels
	roots        []state.ID
	vertices     blocks.Compact[vertex]
	edges        blocks.Compact[transition]
	targets      map[int]state.View // concrete successors differing from their VIEW representative
	facts, taken labels
	stutter      []bool
}

func (g *Graph) Size() int           { return g.vertices.Len() }
func (g *Graph) Initial() []state.ID { return g.roots }

func (g *Graph) Facts(id state.ID) Facts {
	row := g.facts.row(int(id - 1))
	n := len(row) - g.taken.width
	return Facts{True: row[:n:n], Enabled: row[n:]}
}

func (g *Graph) OutDegree(id state.ID) int {
	v := g.vertices.At(int(id - 1))
	return v.end - v.first
}

func (g *Graph) Edge(id state.ID, index int) Edge {
	v := g.vertices.At(int(id - 1))
	if uint(index) >= uint(v.end-v.first) {
		panic("temporal edge index out of range")
	}
	// Every row begins with a synthetic stutter. All such edges share
	// the same labels, including rows added during labeling.
	if index == 0 {
		return Edge{To: id, Taken: g.stutter}
	}
	k := v.first + index
	e := g.edges.At(k)
	return Edge{To: e.to, Via: e.via, Taken: g.taken.row(k)}
}

func (g *Graph) Record(from, to state.ID, via state.ActionID, fresh bool) error {
	if fresh {
		if int(to) != g.Size()+1 {
			return errors.New("nonconsecutive temporal vertex")
		}
		g.vertices.Append(vertex{})
	}
	if from == 0 {
		if fresh {
			g.roots = append(g.roots, to)
		}
		return nil
	}
	// Borrow only after adding the vertex. Appending edges grows a separate table.
	v := g.vertices.At(int(from - 1))
	if v.first == v.end {
		v.first = g.edges.Len()
		g.edges.Append(transition{to: from})
	} else if v.end != g.edges.Len() {
		return errors.New("out-of-order expansion")
	}
	// Predecessors store one local edge index alongside a 32-bit state ID.
	if uint64(g.edges.Len()-v.first) > math.MaxUint32 {
		return &source.Error{Kind: "unsupported", Message: "unsupported:temporal outdegree"}
	}
	g.edges.Append(transition{to: to, via: via})
	v.end = g.edges.Len()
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
		g.targets[g.edges.Len()-1] = target
	}
	return nil
}

// Transitions recovers the actions and exceptional concrete successors
// along a validated witness, including the closing transition.
func (g *Graph) Transitions(w *Witness) ([]state.ActionID, []state.View) {
	actions := make([]state.ActionID, len(w.States))
	var targets []state.View
	for j, v := range w.States {
		k := g.vertices.At(int(v-1)).first + w.Edges[j]
		actions[j] = g.edges.At(k).via
		if target := g.targets[k]; target != nil {
			if targets == nil {
				targets = make([]state.View, len(w.States))
			}
			targets[j] = target
		}
	}
	return actions, targets
}

// EdgeBatch evaluates outgoing edges for a single borrowed source.
// Each index identifies one expanded action and its fixed bindings.
// Check may borrow the destination only until it returns.
type EdgeBatch interface {
	Begin(state.View)
	Check(int, p.FairAction, state.View) (bool, error)
	End()
}

// A labelBatch may reuse results across vertices during one Label call.
// It fills zeroed slices in column order. Begin and End still bracket
// real edges only. Stutters and lookup order remain graph responsibilities.
type labelBatch interface {
	PrepareLabels(*p.Temporal, int) bool
	LabelState(state.View, []bool, []bool) error
	LabelEdge(state.View, []bool) error
}

type Evaluator struct {
	DirectSelf bool      // evaluate real self-edges when their occurrences matter
	Batch      EdgeBatch // optional alternative to Occurs
	Lookup     func(state.ID) (state.View, error)
	Predicate  func(p.StatePredicate, state.View) (bool, error)
	Enabled    func(p.FairAction, state.View) (bool, error)
	Occurs     func(p.FairAction, state.View, state.View) (bool, error)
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
		if g.Size() >= rows || g.edges.Len() >= rows-g.Size() {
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
	if width != 0 && g.Size() > math.MaxInt/width || len(t.Actions) != 0 && g.edges.Len() > math.MaxInt/len(t.Actions) {
		return &source.Error{Kind: "unsupported", Message: "unsupported:temporal graph size"}
	}
	g.facts = labels{data: make([]bool, g.Size()*width), width: width}
	g.taken = labels{data: make([]bool, g.edges.Len()*len(t.Actions)), width: len(t.Actions)}
	g.stutter = make([]bool, len(t.Actions))
	// A concrete stutter satisfies every [A]_v and no changing action.
	for _, index := range t.RequiredOnLoop {
		g.stutter[index] = true
	}
	batch, _ := e.Batch.(labelBatch)
	if batch != nil && !batch.PrepareLabels(t, g.Size()) {
		batch = nil
	}
	generated := g.generated
	if generated != nil {
		generated.destinations = make([]uint32, g.Size()+1)
	}
	var row state.View
	for j := range g.Size() {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := state.ID(j + 1)
		v := g.vertices.At(j)
		borrowed, err := e.Lookup(id)
		if err != nil {
			return err
		}
		row = append(row[:0], borrowed...)
		facts := g.Facts(id)
		if generated != nil {
			if err = generated.label(ctx, g, id, v, row, facts, e, batch, t); err != nil {
				return err
			}
		} else if batch != nil {
			if err = batch.LabelState(row, facts.True, facts.Enabled); err != nil {
				return err
			}
		} else {
			for k, test := range t.Predicates {
				if facts.True[k], err = e.Predicate(test, row); err != nil {
					return err
				}
			}
			for k, a := range t.Actions {
				if a.OccurrenceOnly {
					continue
				}
				// A changing successor proves enabledness. The converse fails
				// when constraints exclude a successor. Probe uncertain rows.
				if a.FullNext && v.first+1 < v.end && g.edges.At(v.first+1).to != id {
					facts.Enabled[k] = true
					continue
				}
				if facts.Enabled[k], err = e.Enabled(a, row); err != nil {
					return err
				}
			}
		}
		// Empty adjacency lists still permit indefinite stuttering.
		if v.first == v.end {
			v.first = g.edges.Len()
			g.edges.Append(transition{to: id})
			v.end = g.edges.Len()
			continue
		}
		if generated != nil || len(t.Actions) == 0 {
			continue
		}
		if err := g.labelEdges(ctx, t, e, batch, id, v, row); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (g *Graph) labelEdges(ctx context.Context, t *p.Temporal, e Evaluator, batch labelBatch, id state.ID, v *vertex, row state.View) error {
	if e.Batch != nil {
		e.Batch.Begin(row)
		defer e.Batch.End()
	}
	var err error
	// Index zero is synthetic. An explicit self-loop may instead
	// have a distinct concrete VIEW successor and must be evaluated.
	for i := v.first + 1; i < v.end; i++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		edge := g.edges.At(i)
		taken := g.taken.row(i)
		dst := g.targets[i]
		if edge.to == id && dst == nil && !e.DirectSelf {
			copy(taken, g.stutter)
			continue
		}
		if dst == nil {
			dst, err = e.Lookup(edge.to)
			if err != nil {
				return err
			}
		}
		if batch != nil {
			if err = batch.LabelEdge(dst, taken); err != nil {
				return err
			}
			continue
		}
		for k, a := range t.Actions {
			if a.FullNext && edge.to != id {
				taken[k] = true
				continue
			}
			if e.Batch != nil {
				taken[k], err = e.Batch.Check(k, a, dst)
			} else {
				taken[k], err = e.Occurs(a, row, dst)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}
