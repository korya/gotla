package value

import (
	"context"
	"errors"
	"slices"

	"github.com/korya/gotla/internal/blocks"
)

// Canonical words determine equality. An occurrence records additional facts
// needed by TLC's ToString. Only retained composites can carry this tag.
const occurrenceFlag Word = 1 << 61
const MaxRenderingBytes = 64 << 20

var (
	ErrRenderingStorage  = errors.New("rendering storage")
	ErrRenderingEvidence = errors.New("rendering evidence")
	ErrRenderingWitness  = errors.New("rendering witness")
)

type Form uint8

const (
	Plain Form = iota
	Interval
	Sequence
	Record
	Function
)

type occurrence struct {
	form       Form
	fields     []Word // construction order, before normalization
	normalized bool
	unknown    bool
	saved      Word
}

type retained struct {
	key      Word
	form     Form
	children []Word // only when a child differs from its canonical key
}

// Rendering belongs to one pool. Only the compiler's rank table is shared.
type Rendering struct {
	// String IDs are local to the current string table. Allocate on the first
	// known rank so display workers that never compare text pay no table cost.
	rankCache           *rankTable
	identityComparisons uint64
	ranks               map[string]int
	scratch             []occurrence
	rows                blocks.Compact[retained]
	remaining           int
	err                 error
	ctx                 context.Context
}

func (p *Pool) Track(ranks map[string]int, ctx context.Context) {
	p.rendering = &Rendering{ranks: ranks, remaining: MaxRenderingBytes, ctx: ctx}
}

func (p *Pool) Tracking() bool { return p != nil && p.rendering != nil }

// Charge before growing a metadata table. Exhaustion is sticky so even a
// constructor without an error return cannot later produce a verdict.
func (p *Pool) Charge(bytes int) error {
	r := p.rendering
	if r.err == nil {
		if err := r.ctx.Err(); err != nil {
			r.err = err
		} else if bytes < 0 || bytes > r.remaining {
			r.err = ErrRenderingStorage
		} else {
			r.remaining -= bytes
		}
	}
	return r.err
}

func (x Word) decorated() bool {
	return x&(temporary|occurrenceFlag) == occurrenceFlag && KindOf(x) >= Set
}
func (p *Pool) descriptor(x Word) *retained {
	return p.rendering.rows.At(int((x ^ occurrenceFlag) >> 4))
}
func (p *Pool) key(x Word) Word {
	if x.decorated() {
		return p.descriptor(x).key
	}
	return x
}

func (p *Pool) slot(x Word) *occurrence {
	if !p.Tracking() || !x.Temporary() {
		return nil
	}
	i := int((x ^ temporary) >> 4)
	if i >= len(p.rendering.scratch) {
		return nil
	}
	return &p.rendering.scratch[i]
}

func (p *Pool) Form(x Word) Form {
	if x.decorated() {
		return p.descriptor(x).form
	}
	if o := p.slot(x); o != nil {
		return o.form
	}
	return Plain
}

// MarkForm attaches construction facts to a new scratch value. For a
// record, pairs are still in source order when the evaluator calls this.
func (p *Pool) MarkForm(x Word, f Form, pairs []Word) Word {
	if !p.Tracking() || !x.Temporary() {
		return x
	}
	r := p.rendering
	i := int((x ^ temporary) >> 4)
	if i >= len(r.scratch) {
		n := max(i+1, 2*len(r.scratch), 8)
		if p.Charge(64*(n-len(r.scratch))) != nil {
			return x
		}
		slots := make([]occurrence, n)
		copy(slots, r.scratch)
		r.scratch = slots
	}
	o := &r.scratch[i]
	o.form = f
	if (f == Record || f == Function) && len(pairs) > 2 {
		n := len(pairs) / 2
		if cap(o.fields) < n {
			if p.Charge(8*(n-cap(o.fields))) != nil {
				return x
			}
			o.fields = make([]Word, n)
		}
		o.fields = o.fields[:n]
		for j := range o.fields {
			o.fields[j] = pairs[2*j]
		}
	}
	return x
}

func (p *Pool) Updated(x, base Word) Word {
	if !p.Tracking() {
		return x
	}
	p.MarkForm(x, p.Form(base), nil)
	if o := p.slot(x); o != nil {
		if src := p.slot(base); src != nil {
			// Updated parents can contain fresh children. A normalized source
			// no longer needs a construction order.
			o.unknown = src.unknown
			if !src.normalized && len(src.fields) > 0 {
				if cap(o.fields) < len(src.fields) && p.Charge(8*(len(src.fields)-cap(o.fields))) != nil {
					return x
				}
				if cap(o.fields) < len(src.fields) {
					o.fields = make([]Word, len(src.fields))
				}
				o.fields = append(o.fields[:0], src.fields...)
			}
		}
	}
	return x
}

// Normalize only the live occurrence. Stored rows are already normalized.
// Visit a shared child at most once even when the graph is highly shared.
func (p *Pool) Normalize(x Word) {
	if p.Tracking() && x.Temporary() {
		p.normalize(x, 0)
	}
}
func (p *Pool) normalize(x Word, depth int) {
	if depth > 512 {
		p.rendering.err = ErrRenderingEvidence
		return
	}
	if p.rendering.err != nil {
		return
	}
	o := p.slot(x)
	if o == nil {
		p.MarkForm(x, Plain, nil)
		o = p.slot(x)
	}
	if o == nil || o.normalized {
		return
	}
	o.normalized = true
	for j, v := range p.Items(x) {
		if j%1024 == 0 && p.Charge(0) != nil {
			return
		}
		if v.Temporary() {
			p.normalize(v, depth+1)
		}
	}
}

// RetainOccurrence runs after a successful canonical insertion, or when
// saving a fixed value. Duplicate insertion never publishes a descriptor.
func (p *Pool) RetainOccurrence(x Word) (Word, error) {
	if !p.Tracking() {
		return p.Keep(x), nil
	}
	if err := p.Charge(0); err != nil {
		return 0, err
	}
	if !x.Temporary() {
		return x, nil
	}
	p.Normalize(x)
	if err := p.rendering.err; err != nil {
		return 0, err
	}
	o := p.slot(x)
	if o.unknown {
		return 0, ErrRenderingEvidence
	}
	if o.saved != 0 {
		return o.saved, nil
	}
	key := p.Keep(x)
	entry := retained{key: key, form: o.form}
	a := p.Items(x)
	for i, v := range a {
		if KindOf(v) < Set {
			continue
		}
		child, err := p.RetainOccurrence(v)
		if err != nil {
			return 0, err
		}
		if !child.decorated() {
			continue
		}
		if entry.children == nil {
			if err := p.Charge(8 * len(a)); err != nil {
				return 0, err
			}
			entry.children = slices.Clone(p.Items(key))
		}
		entry.children[i] = child
	}
	if entry.form == Plain && entry.children == nil {
		o.saved = key
		return key, nil
	}
	// Include the block directory and unused capacity of the current block.
	n := p.rendering.rows.Len()
	if n%1024 == 0 {
		if err := p.Charge(1024 * 64); err != nil {
			return 0, err
		}
	}
	o.saved = handle(n, KindOf(x)) | occurrenceFlag
	p.rendering.rows.Append(entry)
	return o.saved, nil
}

// SameOccurrence is only called for equal normalized destinations. It must
// also compare the constructors of nested members that a label can select.
func (p *Pool) SameOccurrence(x, y Word) bool {
	return p.sameOccurrence(x, y, make(map[[2]Word]bool))
}

func (p *Pool) sameOccurrence(x, y Word, seen map[[2]Word]bool) bool {
	if x == y {
		return true
	}
	if KindOf(x) != KindOf(y) || p.Form(x) != p.Form(y) {
		return false
	}
	if KindOf(x) < Set {
		return true
	}
	// Equal subtrees can occur exponentially often in a shared value.
	pair := [2]Word{x, y}
	if seen[pair] {
		return true
	}
	if len(seen) >= 1<<18 || p.Unknown(x) || p.Unknown(y) {
		return false
	}
	seen[pair] = true
	a, b := p.Items(x), p.Items(y)
	if len(a) != len(b) {
		return false
	}
	for i, v := range a {
		if i%1024 == 0 && p.Charge(0) != nil {
			return false
		}
		if !p.sameOccurrence(v, b[i], seen) {
			return false
		}
	}
	return true
}

func (p *Pool) SetRenderContext(ctx context.Context) { p.rendering.ctx = ctx }
