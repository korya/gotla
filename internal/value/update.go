package value

// Single-key EXCEPT updates often recur across different states. The offset
// identifies a key within one immutable, canonical mapping. Compare every
// field after hashing. A collision only evicts an optimization.
type update struct {
	base, replacement, result Word
	offset                    int
}

const updateSlots = 4096

func updateIndex(base Word, offset int, replacement Word) int {
	h := base*0x9e3779b97f4a7c15 ^ Word(offset)*0xff51afd7ed558ccd ^ replacement*0xc4ceb9fe1a85ec53
	return int(h>>40) & (updateSlots - 1)
}

// WithValue replaces the value at a validated odd word offset in a mapping.
// A miss allocates scratch as usual. Only Keep can publish a reusable result.
func (p *Pool) WithValue(base Word, offset int, replacement Word) Word {
	if p.Tracking() {
		a := p.Items(base)
		x, out := p.Alloc(Mapping, len(a))
		copy(out, a)
		out[offset] = replacement
		return p.Updated(x, base)
	}
	base, replacement = p.canonical(base), p.canonical(replacement)
	var entry *update
	var index int
	if !base.Temporary() && !replacement.Temporary() {
		if p.updates == nil {
			p.updates = new([updateSlots]update)
		}
		index = updateIndex(base, offset, replacement)
		entry = &p.updates[index]
		if entry.base == base && entry.offset == offset && entry.replacement == replacement && !entry.result.Temporary() {
			return entry.result
		}
	}
	a := p.Items(base)
	result, out := p.Alloc(Mapping, len(a))
	copy(out, a)
	out[offset] = replacement
	if entry != nil {
		*entry = update{base: base, offset: offset, replacement: replacement, result: result}
		p.scratch[len(p.scratch)-1].updateSlot = uint16(index + 1)
	}
	return result
}

func (p *Pool) promoted(slot *temporaryEntry, scratch, stable Word) {
	slot.canonical = stable
	// A later update may have evicted this pending entry before promotion.
	// Alloc clears updateSlot when the scratch ordinal is reused.
	if slot.updateSlot != 0 {
		entry := &p.updates[slot.updateSlot-1]
		if entry.result == scratch {
			entry.result = stable
		}
	}
}
