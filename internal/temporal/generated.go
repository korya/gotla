package temporal

import (
	"context"
	"math/bits"

	"github.com/korya/gotla/internal/blocks"
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

// Each real edge has its own mask. Parallel edges may carry different
// action IDs for replay, but they satisfy the same action predicates.
type generatedLabels struct {
	masks        blocks.Compact[uint32]
	destinations []uint32
}

// Recorder keeps the ordinary graph even if a late observation invalidates
// generation. Label can then fall back before evaluating the first predicate.
func (g *Graph) Recorder(observe func(initial bool) (uint32, bool)) func(state.ID, state.ID, state.ActionID, bool) error {
	if observe == nil {
		return g.Record
	}
	g.generated = &generatedLabels{}
	return func(from, to state.ID, via state.ActionID, fresh bool) error {
		if err := g.Record(from, to, via, fresh); err != nil {
			return err
		}
		d := g.generated
		if d == nil {
			return nil
		}
		mask, ok := observe(from == 0)
		if !ok {
			g.generated = nil
			return nil
		}
		if from != 0 {
			if d.masks.Len()+1 < g.edges.Len() {
				d.masks.Append(0)
			}
			d.masks.Append(mask)
		}
		if !d.fits(g.Size()) {
			g.generated = nil
		}
		return nil
	}
}

// Charge reserved capacity, including the destination table and the
// compact directory (at most six uint32 words per slice header).
func (d *generatedLabels) fits(vertices int) bool {
	const words = (32 << 20) / 4
	slots, headers := d.masks.Reserved()
	return vertices < words && slots < words-vertices && headers <= (words-vertices-slots-1)/6
}

type predicateBatch interface {
	LabelPredicates(state.View, []bool) error
}

func (d *generatedLabels) label(ctx context.Context, g *Graph, id state.ID, v *vertex, row state.View, f Facts, e Evaluator, batch labelBatch, t *p.Temporal) error {
	if b, ok := batch.(predicateBatch); ok {
		if err := b.LabelPredicates(row, f.True); err != nil {
			return err
		}
	} else {
		for k := range f.True {
			val, err := e.Predicate(t.Predicates[k], row)
			if err != nil {
				return err
			}
			f.True[k] = val
		}
	}
	var enabled uint32
	for j := v.first + 1; j < v.end; j++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := g.edges.At(j).to
		if target != id {
			if _, err := e.Lookup(target); err != nil {
				return err
			}
			mask := *d.masks.At(j)
			d.destinations[target] |= mask
			enabled |= mask
		}
	}
	setBits(f.Enabled, enabled)
	for j := v.first + 1; j < v.end; j++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		setBits(g.taken.row(j), d.destinations[g.edges.At(j).to])
	}
	for j := v.first + 1; j < v.end; j++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		d.destinations[g.edges.At(j).to] = 0
	}
	return nil
}
func setBits(row []bool, mask uint32) {
	for mask != 0 {
		row[bits.TrailingZeros32(mask)] = true
		mask &= mask - 1
	}
}
