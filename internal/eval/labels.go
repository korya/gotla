package eval

import (
	"math/bits"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

const (
	labelWidth     = 4
	sourceReads    = 1<<labelWidth - 1
	allReads       = 1<<(2*labelWidth) - 1
	labelColumns   = 256
	enabledBase    = labelColumns
	occurrenceBase = 2 * labelColumns
	labelBits      = 15
)

// All state reads, including optimized lookups, must go through these
// helpers. The low bits record source slots and the high bits destination
// slots. Only the label evaluator consumes this mask, after resetting it
// for a single test on a model that fits both halves.
func (w *Worker) current(from state.View, slot int) value.Word {
	w.reads |= 1 << slot
	return from[slot]
}

func (w *Worker) destination(slot int) value.Word {
	w.reads |= (1 << labelWidth) << slot
	return w.after.Read()[slot]
}

// The expanded column fixes the expression, binding and kind of check.
// A hit requires the exact inputs of a previous successful evaluation,
// including reads that chose its path through a conditional. The last
// read mask is only a hint. A different path may need a different mask.
type labelAnswer struct {
	inputs [2]value.Word
	tag    uint32
	result bool
}

type labelCache struct {
	program    *p.Temporal
	masks      [3 * labelColumns]uint8
	entries    [1 << labelBits]labelAnswer
	generation uint64
	rejected   [labelColumns]struct {
		generation uint64
		slot       int
		value      value.Word
	}
}

func (c *labelCache) entry(column int, mask uint8, row state.View) (*labelAnswer, labelAnswer) {
	key := labelAnswer{tag: uint32(column+1)<<8 | uint32(mask)}
	for j := 0; mask != 0; j++ {
		key.inputs[j] = row[bits.TrailingZeros8(mask)]
		mask &= mask - 1
	}
	hash := uint64(key.inputs[0])*0x9e3779b97f4a7c15 + uint64(key.inputs[1])*0x517cc1b727220a95 + uint64(key.tag)*0x8da6b34393c6a38b
	return &c.entries[hash>>(64-labelBits)], key
}

func (c *labelCache) lookup(column int, row state.View) (bool, bool) {
	mask := c.masks[column]
	if mask == 0 {
		return false, false
	}
	saved, key := c.entry(column, mask, row)
	return saved.result, saved.tag == key.tag && saved.inputs == key.inputs
}

func (c *labelCache) remember(column int, row state.View, reads uint8, result bool) {
	n := bits.OnesCount8(reads)
	if reads > sourceReads || n == 0 || n > 2 || n >= len(row) {
		return
	}
	saved, key := c.entry(column, reads, row)
	if key.inputs[0].Temporary() || key.inputs[1].Temporary() {
		return
	}
	key.result = result
	*saved = key
	c.masks[column] = reads
}

// PrepareLabels starts a fresh post-exploration cache. Canonical values
// in admitted rows remain stable throughout labeling. Small graphs use
// the ordinary batch to avoid the fixed table cost.
func (b *EdgeBatch) PrepareLabels(t *p.Temporal, vertices int) bool {
	b.labels = nil
	code := b.worker.code
	if vertices < 256 || len(code.Variables) < 2 || len(code.Variables) > labelWidth ||
		len(t.Actions) < 2 || len(t.Actions) > labelColumns || len(t.Predicates) > labelColumns ||
		code.Effects || len(code.View) != 0 || code.ComputedView != nil || len(code.Symmetry) != 0 {
		return false
	}
	for _, a := range t.Actions {
		if a.FullNext || a.OccurrenceOnly || a.Projection != nil && !directPermutation(code, a.Projection) {
			return false
		}
	}
	// Intermediate states and observations beyond the two borrowed rows
	// cannot be represented by this key.
	for pc, i := range code.Flow {
		if i.Op == p.Compose || pc%256 == 0 && b.worker.Context.Err() != nil {
			return false
		}
	}
	for id, i := range code.Code {
		if id%256 == 0 && b.worker.Context.Err() != nil {
			return false
		}
		switch i.Op {
		case p.RandomElement, p.Print, p.PrintValue, p.GetRegister, p.SetRegister, p.Diameter:
			return false
		}
	}
	b.labels = &labelCache{program: t}
	return true
}

// LabelState keeps enabledness and predicate results in separate columns.
// Failed evaluations always propagate before any later checks.
func (b *EdgeBatch) LabelState(row state.View, truth, enabled []bool) error {
	if err := b.LabelPredicates(row, truth); err != nil {
		return err
	}
	for k := range enabled {
		result, err := b.stateLabel(enabledBase+k, row)
		if err != nil {
			return err
		}
		enabled[k] = result
	}
	return b.worker.Context.Err()
}

// LabelPredicates preserves caching when generation supplies the action facts.
func (b *EdgeBatch) LabelPredicates(row state.View, truth []bool) error {
	for k := range truth {
		result, err := b.stateLabel(k, row)
		if err != nil {
			return err
		}
		truth[k] = result
	}
	return b.worker.Context.Err()
}

func (b *EdgeBatch) stateLabel(column int, row state.View) (bool, error) {
	c, w := b.labels, b.worker
	if result, hit := c.lookup(column, row); hit {
		return result, w.Context.Err()
	}
	w.reads = 0
	var result bool
	var err error
	if column < enabledBase {
		result, err = w.TemporalPredicate(c.program.Predicates[column], row)
	} else {
		result, err = w.enabled(c.program.Actions[column-enabledBase], row, true)
	}
	if err == nil {
		c.remember(column, row, w.reads, result)
	}
	return result, err
}

// LabelEdge writes into a fresh zeroed row. Visit every action in order
// except those already proved false for all targets of this source.
func (b *EdgeBatch) LabelEdge(to state.View, taken []bool) error {
	for word, absent := range b.absent {
		for live := ^absent; live != 0; live &= live - 1 {
			index := word*64 + bits.TrailingZeros64(live)
			if index >= len(taken) {
				return b.worker.Context.Err()
			}
			result, err := b.occurrence(index, to)
			if err != nil {
				return err
			}
			taken[index] = result
		}
	}
	return b.worker.Context.Err()
}

func (b *EdgeBatch) occurrence(index int, to state.View) (bool, error) {
	c, w := b.labels, b.worker
	// A false test that inspected a single destination slot can reject
	// another edge from this same source with the same value in that slot.
	prior := &c.rejected[index]
	if prior.generation == c.generation && prior.value == to[prior.slot] {
		return false, w.Context.Err()
	}
	column := occurrenceBase + index
	if result, hit := c.lookup(column, b.from); hit {
		if !result {
			b.absent[index/64] |= 1 << (index % 64)
		}
		return result, w.Context.Err()
	}
	w.reads = 0
	b.read = false
	result, err := w.occurs(c.program.Actions[index], b.from, state.BorrowTarget(to, &b.read))
	if err != nil {
		return false, err
	}
	if !b.read {
		c.remember(column, b.from, w.reads, result)
		if !result {
			b.absent[index/64] |= 1 << (index % 64)
		}
	} else if dst := w.reads >> labelWidth; !result && bits.OnesCount8(dst) == 1 {
		slot := bits.TrailingZeros8(dst)
		if !to[slot].Temporary() {
			prior.generation = c.generation
			prior.slot = slot
			prior.value = to[slot]
		}
	}
	return result, nil
}

// Only a permutation preserves the meaning of each read bit. Computed
// substitutions and repeated variables require ordinary label evaluation.
func directPermutation(c *p.Program, projection []int) bool {
	if len(projection) != len(c.Variables) {
		return false
	}
	var seen uint8
	for _, id := range projection {
		x := c.Code[id]
		if x.Op != p.Current || x.A < 0 || x.A >= len(projection) || seen&(1<<x.A) != 0 {
			return false
		}
		seen |= 1 << x.A
	}
	return true
}

func (w *Worker) restoreReads(saved uint8, projection []int) {
	mask := saved | (w.reads &^ sourceReads)
	for j, id := range projection {
		if w.reads&(1<<j) != 0 {
			mask |= 1 << w.code.Code[id].A
		}
	}
	w.reads = mask
}
