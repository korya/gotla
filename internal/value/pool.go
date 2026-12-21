package value

import (
	"cmp"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/blocks"
)

// Composite words use tag 11. Only the owning Pool can interpret them.
// Functions use a flat list of key/value pairs in increasing key order.
type Kind uint8

const (
	Number Kind = iota
	Boolean
	Text
	Atom
	Set
	Mapping
)
const temporary Word = 1 << 63

func Model(id uint32) Word { return Word(id)<<4 | 3 }

func KindOf(x Word) Kind {
	switch x & 3 {
	case 0:
		return Number
	case 1:
		return Boolean
	case 2:
		return Text
	}
	return Atom + Kind(x>>2&3)
}

func handle(i int, k Kind) Word { return Word(i)<<4 | Word(k-Atom)<<2 | 3 }

func Int(n int) Word { return Word(n) << 2 }

type entry struct {
	items []Word
	hash  uint64
	next  Word
}

// Handles encode entry ordinals. Keep the ordinal across appends, never an entry pointer.
type entryTable = blocks.Compact[entry]

type temporaryEntry struct {
	items      []Word
	canonical  Word
	updateSlot uint16 // one-based pending update, zero for ordinary scratch
}

// Temporary identifies a borrowed composite, whose handle becomes invalid
// when the worker resets scratch. Negative integers also have their top bit set.
func (v Word) Temporary() bool { return v&temporary != 0 && KindOf(v) >= Set }

const LookupBuckets = 4096

func RankBucket(n int, x Word) int {
	return int((uint64(x)*0x9e3779b97f4a7c15>>52 + uint64(n)*79) & (LookupBuckets - 1))
}

type Pool struct {
	updates      *[updateSlots]update
	rank         [LookupBuckets]uint8
	Strings      []string
	textIDs      map[string]Word
	textBytes    int
	scratch      []temporaryEntry
	scratchWords int
	kept         entryTable
	payload      []Word
	normalized   []Word
	index        valueIndex
	relations    *relationIndex
	revision     uint64
}

// BorrowedSince reports whether resetting to mark would invalidate v.
func (v Word) BorrowedSince(mark int) bool {
	return v.Temporary() && int((v^temporary)>>4) >= mark
}

func (p *Pool) Mark() int { return len(p.scratch) }

func (p *Pool) Reset(n int) { p.scratch = p.scratch[:n] }

// ScratchWords counts reserved payload capacity, including reusable entries.
func (p *Pool) ScratchWords() int { return p.scratchWords }

// Revision changes when a rollback frees retained ordinals for reuse.
func (p *Pool) Revision() uint64 { return p.revision }

// Ordinal returns the exact index of a retained composite in this pool.
// A borrowed value can have an index if Keep already promoted it.
// Cache users must invalidate on a change of pool or Revision.
func (p *Pool) Ordinal(x Word) (int, bool) {
	x = p.canonical(x)
	if x.Temporary() || KindOf(x) < Set {
		return 0, false
	}
	return stableIndex(x), true
}

func (p *Pool) Retained() int { return p.kept.Len() }

func (p *Pool) Items(x Word) []Word {
	if x&temporary != 0 {
		return p.scratch[(x^temporary)>>4].items
	}
	return p.stableItems(x)
}

// Alloc returns fresh scratch for the caller to fill before publication.
// Reuse backing arrays only after the enclosing evaluation has unwound.
func (p *Pool) Alloc(k Kind, n int) (Word, []Word) {
	i := len(p.scratch)
	if i < cap(p.scratch) {
		p.scratch = p.scratch[:i+1]
	} else {
		p.scratch = append(p.scratch, temporaryEntry{})
	}
	a := p.scratch[i].items
	if cap(a) < n {
		p.scratchWords += n - cap(a)
		a = make([]Word, n)
	} else {
		a = a[:n]
	}
	p.scratch[i] = temporaryEntry{items: a}
	return handle(i, k) | temporary, a
}

func (p *Pool) Compare(a, b Word) int {
	if a == b {
		return 0
	}
	k := KindOf(a)
	if d := cmp.Compare(k, KindOf(b)); d != 0 {
		return d
	}
	switch k {
	case Number, Boolean:
		return cmp.Compare(int64(a), int64(b))
	case Text:
		return strings.Compare(p.Strings[a>>2], p.Strings[b>>2])
	case Atom:
		return strings.Compare(p.Strings[a>>4], p.Strings[b>>4])
	}
	x, y := p.Items(a), p.Items(b)
	if len(x) != len(y) {
		return cmp.Compare(len(x), len(y))
	}
	// Skip identical keys and shared values before recursing. Integers
	// have two zero tag bits and preserve signed order in their encoding.
	for i, left := range x {
		right := y[i]
		if left == right {
			continue
		}
		if (left|right)&3 == 0 {
			return cmp.Compare(int64(left), int64(right))
		}
		if d := p.Compare(left, right); d != 0 {
			return d
		}
	}
	return 0
}

func (p *Pool) Equal(a, b Word) bool {
	// A pool interns each full tree exactly once. Distinct stable handles
	// therefore differ. Borrowed values still need a structural comparison.
	return a == b || (a|b)&temporary != 0 && KindOf(a) >= Set && KindOf(b) >= Set && p.Compare(a, b) == 0
}

// Union merges two canonical sets directly into fresh scratch space.
// A shared element advances both inputs and occupies one result slot.
func (p *Pool) Union(a, b []Word) Word {
	v, out := p.Alloc(Set, len(a)+len(b))
	n := 0
	for len(a) > 0 && len(b) > 0 {
		d := p.Compare(a[0], b[0])
		if d <= 0 {
			out[n] = a[0]
			a = a[1:]
		} else {
			out[n] = b[0]
		}
		if d >= 0 {
			b = b[1:]
		}
		n++
	}
	n += copy(out[n:], a)
	n += copy(out[n:], b)
	p.scratch[(v^temporary)>>4].items = out[:n]
	return v
}

func (p *Pool) Set(words []Word) Word {
	v, a := p.Alloc(Set, len(words))
	copy(a, words)
	return p.FinishSet(v)
}

// FinishSet canonicalizes a new scratch set before it is published.
func (p *Pool) FinishSet(v Word) Word {
	a := p.Items(v)
	if len(a) < 2 {
		return v
	}
	if len(a) == 2 {
		switch d := p.Compare(a[0], a[1]); {
		case d == 0:
			p.scratch[(v^temporary)>>4].items = a[:1]
		case d > 0:
			a[0], a[1] = a[1], a[0]
		}
		return v
	}
	slices.SortFunc(a, p.Compare)
	p.scratch[(v^temporary)>>4].items = slices.CompactFunc(a, p.Equal)
	return v
}

// FinishMapping publishes the filled prefix of a fresh mapping allocated
// for up to len(items)/2 entries. The caller supplies sorted unique keys.
func (p *Pool) FinishMapping(v Word, count int) Word {
	slot := &p.scratch[(v^temporary)>>4]
	slot.items = slot.items[:2*count]
	return v
}

func (p *Pool) Tuple(items []Word) Word {
	v, a := p.Alloc(Mapping, len(items)*2)
	for j, x := range items {
		a[2*j] = Int(j + 1)
		a[2*j+1] = x
	}
	return v
}

// Hint seeds a candidate offset. Always validate the key before use.
func (p *Pool) Hint(size int, key Word, position int) {
	if position >= 0 && position < 128 {
		p.rank[RankBucket(size, key)] = uint8(2 * position)
	}
}

func (p *Pool) Lookup(v, key Word) (Word, bool) {
	if KindOf(v) != Mapping {
		return 0, false
	}
	a := p.Items(v)
	if KindOf(key) < Set {
		h := RankBucket(len(a)/2, key)
		if j := int(p.rank[h]); j < len(a) && a[j] == key {
			return a[j+1], true
		}
		// Preserve constant-time indexing even for sequences longer than the hint range.
		if i, ok := key.Int(); ok && i > 0 && i <= int64(len(a)/2) && a[2*i-2] == key {
			return a[2*i-1], true
		}
		for i := 0; i < len(a); i += 2 {
			if a[i] == key {
				if i < 256 {
					p.rank[h] = uint8(i)
				}
				return a[i+1], true
			}
		}
		return 0, false
	}

	for i := 0; i < len(a); i += 2 {
		if p.Equal(a[i], key) {
			return a[i+1], true
		}
	}
	return 0, false
}

func (p *Pool) Sequence(v Word) bool {
	if KindOf(v) != Mapping {
		return false
	}
	a := p.Items(v)
	for j := 0; j < len(a); j += 2 {
		if a[j] != Int(j/2+1) {
			return false
		}
	}
	return true
}

// Small, immutable payloads share a backing array. Each entry keeps
// its own slice alive after the worker moves to the next block. Limit
// capacity so appending to a view cannot overwrite its neighbor.
const payloadWords = 4096

func (p *Pool) retainWords(a []Word) []Word {
	if len(a) > payloadWords {
		return slices.Clone(a)
	}
	if len(a) > cap(p.payload)-len(p.payload) {
		p.payload = make([]Word, 0, payloadWords)
	}
	start := len(p.payload)
	p.payload = append(p.payload, a...)
	end := len(p.payload)
	return p.payload[start:end:end]
}

// Keep promotes a DAG bottom up. Canonical child words let the collision
// check compare whole slices, including keys, without another traversal.
func (p *Pool) Keep(x Word) Word {
	k := KindOf(x)
	if k < Set || x&temporary == 0 {
		return x
	}
	slot := &p.scratch[(x^temporary)>>4]
	if slot.canonical != 0 {
		return slot.canonical
	}
	a := slot.items
	// Promotion must leave borrowed values usable even if the store
	// rejects this row. Normalize only the parents of temporary children.
	start := len(p.normalized)
	for i, y := range a {
		if KindOf(y) < Set || y&temporary == 0 {
			continue
		}
		if len(p.normalized) == start {
			p.normalized = append(p.normalized, a...)
			a = p.normalized[start:]
		}
		a[i] = p.Keep(y)
	}
	p.normalized = p.normalized[:start]
	h := Hash(a) ^ uint64(k)
	// A relation's bits refer to canonical pairs. Hash the original
	// words so that the bucket is independent of the storage format.
	var mask [2]Word
	packed := k == Set && len(a) >= 8 && len(a) <= relationSize && p.packRelation(a, &mask)
	for next := p.index.head(h); next != 0; {
		id := next
		e := p.kept.At(stableIndex(id))
		next = e.next
		if e.hash != h || KindOf(id) != k {
			continue
		}
		if packed && id&relationFlag != 0 {
			if !slices.Equal(mask[:], e.items) {
				continue
			}
		} else if !slices.Equal(a, p.Items(id)) {
			continue
		}
		p.promoted(slot, x, id)
		return id
	}
	id := handle(p.kept.Len(), k)
	if packed {
		id |= relationFlag
		a = mask[:]
	}
	p.index.insert(&p.kept, id, entry{items: p.retainWords(a), hash: h})
	p.promoted(slot, x, id)
	return id
}

func (p *Pool) Rollback(n int) {
	if p.kept.Len() == n {
		return
	}
	if p.updates != nil {
		clear(p.updates[:])
	}
	p.revision++
	if p.relations != nil {
		p.relations.rollback(n)
	}
	for j := range p.scratch {
		if stableIndex(p.scratch[j].canonical) >= n {
			p.scratch[j].canonical = 0
		}
	}
	for p.kept.Len() > n {
		e := p.kept.At(p.kept.Len() - 1)
		p.index.removeLatest(e)
		// Rewind the active block only. Older blocks and oversized
		// allocations are released with their last surviving entry.
		if len(e.items) > 0 && len(p.payload) > 0 && &e.items[len(e.items)-1] == &p.payload[len(p.payload)-1] {
			p.payload = p.payload[:len(p.payload)-len(e.items)]
		}
		p.kept.Pop()
	}
}

func (p *Pool) Text(x Word) string {
	text, _ := p.BoundedText(x, int(^uint(0)>>1))
	return text
}

// BoundedText stops expanding a shared value as soon as its spelling
// exceeds the caller's budget. JSON quoting can only increase the size.
func (p *Pool) BoundedText(x Word, limit int) (string, bool) {
	var b strings.Builder
	if !p.render(&b, x, limit) {
		return "", false
	}
	return b.String(), true
}

func (p *Pool) render(b *strings.Builder, x Word, limit int) bool {
	if KindOf(x) < Atom {
		b.WriteString(x.Text(p.Strings))
		return b.Len() <= limit
	}
	if KindOf(x) == Atom {
		b.WriteString(p.Strings[x>>4])
		return b.Len() <= limit
	}
	a := p.Items(x)

	left, right, sep := "{", "}", ", "
	step := 1
	record := false
	if KindOf(x) == Mapping {
		step = 2
		if p.Sequence(x) {
			left, right = "<<", ">>"
		} else {
			record = true
			for i := 0; i < len(a); i += 2 {
				if KindOf(a[i]) != Text || !identifier(p.Strings[a[i]>>2]) {
					record = false
					break
				}
			}
			if record {
				left, right = "[", "]"
			} else {
				left, right, sep = "(", ")", " @@ "
			}
		}
	}
	b.WriteString(left)
	for i := 0; i < len(a); i += step {
		if i > 0 {
			b.WriteString(sep)
		}
		if step == 2 {
			if record {
				b.WriteString(p.Strings[a[i]>>2])
				b.WriteString(" |-> ")
			} else if left == "(" {
				if !p.render(b, a[i], limit) {
					return false
				}
				b.WriteString(" :> ")
			}
		}
		if !p.render(b, a[i+step-1], limit) {
			return false
		}
	}
	b.WriteString(right)
	return b.Len() <= limit
}

func identifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// MaxTextBytes bounds generated text per worker.
const MaxTextBytes = 64 << 20

// InternText keeps generated strings valid across scratch resets and shares
// IDs with literals. Never append into the immutable program's backing array.
func (p *Pool) InternText(s string) (Word, bool) {
	if p.textIDs == nil {
		p.textIDs = make(map[string]Word, len(p.Strings))
		for i, v := range p.Strings {
			p.textIDs[v] = String(uint32(i))
		}
		p.Strings = p.Strings[:len(p.Strings):len(p.Strings)]
	}
	if x, ok := p.textIDs[s]; ok {
		return x, true
	}
	if len(p.Strings) >= 1<<20 || len(s) > MaxTextBytes-p.textBytes {
		return 0, false
	}
	x := String(uint32(len(p.Strings)))
	p.textIDs[s] = x
	p.Strings = append(p.Strings, s)
	p.textBytes += len(s)
	return x, true
}
