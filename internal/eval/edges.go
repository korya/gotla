package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

// EdgeBatch belongs to one worker during temporal labeling. Each bit
// represents a successful false test independent of the destination.
type EdgeBatch struct {
	labels     *labelCache
	worker     *Worker
	from       state.View
	absent     [labelColumns / 64]uint64
	read       bool
	predicates bool
}

func NewEdgeBatch(w *Worker) *EdgeBatch { return &EdgeBatch{worker: w} }

func (b *EdgeBatch) Begin(from state.View) {
	if b.labels != nil {
		b.labels.generation++
	}
	b.from = from
	clear(b.absent[:])
	b.predicates = b.worker.beginSource(from)
}

func (b *EdgeBatch) End() {
	if b.predicates {
		b.worker.endSource()
	}
	b.from = nil
}

// Check uses the expanded action index, since different bindings can
// share the same expression. Larger indices still use predicate reuse.
func (b *EdgeBatch) Check(index int, a p.FairAction, to state.View) (bool, error) {
	if index >= 64*len(b.absent) {
		return b.worker.Occurs(a, b.from, to)
	}
	word := &b.absent[index/64]
	mask := uint64(1) << (index % 64)
	if *word&mask != 0 {
		return false, b.worker.Context.Err()
	}
	b.read = false
	ok, err := b.worker.occurs(a, b.from, state.BorrowTarget(to, &b.read))
	if err == nil && !ok && !b.read {
		*word |= mask
	}
	return ok, err
}
