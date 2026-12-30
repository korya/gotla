package value

import "math/bits"

// A retained set of pairs can use two words if every pair fits in the
// worker's dictionary. Only stable composite handles use this flag.
const (
	relationFlag Word = 1 << 62
	relationSize      = 128
)

func stableIndex(x Word) int { return int((x &^ relationFlag) >> 4) }

type relationIndex struct {
	positions map[Word]uint8
	rows      map[Word][]edge
	pairs     []relationPair // insertion order determines bit positions
	order     []uint8        // iteration always follows TLA+ value order
	views     [32]struct {
		id    Word
		items []Word
	}
}

type relationPair struct {
	id, left Word
	mark     int
}

type edge struct {
	right Word
	pos   uint8
}

func isPair(a []Word) bool {
	return len(a) == 4 && a[0] == Int(1) && a[2] == Int(2)
}

// Assign positions on demand. Unrelated tuples in other variables don't
// occupy slots. A full dictionary only prevents packing new pairs.
func (p *Pool) packRelation(a []Word, mask *[2]Word) bool {
	d := p.relations
	for _, x := range a {
		if KindOf(x) != Mapping {
			return false
		}
		if d == nil {
			if !isPair(p.Items(x)) {
				return false
			}
			d = &relationIndex{positions: make(map[Word]uint8), rows: make(map[Word][]edge)}
			p.relations = d
		}
		pos, ok := d.positions[x]
		if !ok {
			items := p.Items(x)
			if len(d.pairs) == relationSize || !isPair(items) {
				return false
			}
			pos = uint8(len(d.pairs))
			d.positions[x] = pos
			d.pairs = append(d.pairs, relationPair{x, items[1], p.Retained()})
			d.rows[items[1]] = append(d.rows[items[1]], edge{items[3], pos})
			d.order = append(d.order, pos)
			j := len(d.order) - 1
			for j > 0 && p.Compare(x, d.pairs[d.order[j-1]].id) < 0 {
				d.order[j] = d.order[j-1]
				j--
			}
			d.order[j] = pos
		}
		mask[pos/64] |= 1 << (pos % 64)
	}
	return true
}

// A discarded set may have introduced positions for much older pairs.
// Unwind in assignment order so every surviving mask keeps its meaning.
func (d *relationIndex) rollback(n int) {
	clear(d.views[:])
	for len(d.pairs) > 0 {
		j := len(d.pairs) - 1
		pair := d.pairs[j]
		if pair.mark < n {
			break
		}
		d.pairs = d.pairs[:j]
		delete(d.positions, pair.id)
		row := d.rows[pair.left]
		if len(row) == 1 {
			delete(d.rows, pair.left)
		} else {
			d.rows[pair.left] = row[:len(row)-1]
		}
	}
	order := d.order[:0]
	for _, pos := range d.order {
		if int(pos) < len(d.pairs) {
			order = append(order, pos)
		}
	}
	d.order = order
}

func (p *Pool) stableItems(x Word) []Word {
	if x&occurrenceFlag != 0 {
		d := p.descriptor(x)
		if d.children != nil {
			return d.children
		}
		x = d.key
	}
	if x&relationFlag == 0 {
		return p.kept.At(int(x >> 4)).items
	}
	d := p.relations
	index := stableIndex(x)
	view := &d.views[index%len(d.views)]
	if view.id != x {
		mask := p.kept.At(index).items
		n := bits.OnesCount64(uint64(mask[0])) + bits.OnesCount64(uint64(mask[1]))
		// Callers may still be iterating the evicted slice.
		items := make([]Word, 0, n)
		for _, pos := range d.order {
			if mask[pos/64]&(1<<(pos%64)) != 0 {
				items = append(items, d.pairs[pos].id)
			}
		}
		view.id, view.items = x, items
	}
	return view.items
}

func (p *Pool) canonical(x Word) Word {
	if p.rendering != nil {
		x = p.key(x)
	}
	if x.Temporary() {
		if id := p.scratch[(x^temporary)>>4].canonical; id != 0 {
			return id
		}
	}
	return x
}

func (p *Pool) relationRow(set, left Word) ([]edge, []Word, bool) {
	if p.relations == nil || KindOf(set) != Set {
		return nil, nil, false
	}
	set = p.canonical(set)
	if set&relationFlag == 0 {
		return nil, nil, false
	}
	left = p.canonical(left)
	if left.Temporary() {
		return nil, nil, false
	}
	return p.relations.rows[left], p.kept.At(stableIndex(set)).items, true
}

func hasEdge(row []edge, mask []Word, right Word) bool {
	for _, e := range row {
		if e.right == right {
			return mask[e.pos/64]&(1<<(e.pos%64)) != 0
		}
	}
	return false
}

// RelationMember returns known=false when structural comparison is needed.
// Never intern a new endpoint just to test membership.
func (p *Pool) RelationMember(set, x Word) (member, known bool) {
	if p.relations == nil || KindOf(x) != Mapping {
		return false, false
	}
	a := p.Items(x)
	if !isPair(a) {
		return false, false
	}
	row, mask, ok := p.relationRow(set, a[1])
	if !ok {
		return false, false
	}
	right := p.canonical(a[3])
	if right.Temporary() {
		return false, false
	}
	return hasEdge(row, mask, right), true
}

// FilterRelation selects right endpoints in domain order. Bound work
// between cancellation checks and fall back for uninterned endpoints.
func (p *Pool) FilterRelation(set, left Word, domain, out []Word) ([]Word, bool) {
	if len(domain) > relationSize {
		return nil, false
	}
	row, mask, ok := p.relationRow(set, left)
	if !ok {
		return nil, false
	}
	if len(row) == 0 {
		return out, true
	}
	for _, v := range domain {
		right := p.canonical(v)
		if right.Temporary() {
			return nil, false
		}
		if hasEdge(row, mask, right) {
			out = append(out, v)
		}
	}
	return out, true
}
