package value

import (
	"cmp"
	"slices"
)

// Enumeration returns a view in TLC order without disturbing the canonical
// slice used by binary search, hashing and membership. Comparisons between
// unknown string IDs cannot safely fall back to lexical order.
func (p *Pool) Enumeration(a []Word) ([]Word, error) {
	if !p.Tracking() || len(a) < 2 {
		return a, nil
	}
	if err := p.Charge(0); err != nil {
		return nil, err
	}
	for _, v := range a {
		if KindOf(v) >= Text {
			order := slices.Clone(a)
			var failure error
			slices.SortStableFunc(order, func(x, y Word) int {
				if failure != nil {
					return 0
				}
				d, err := p.tlcCompare(x, y, 0)
				failure = err
				return d
			})
			return order, failure
		}
	}
	return a, nil
}

type rankTable [1024]rankEntry

type rankEntry struct {
	text Word
	rank int
}

func (p *Pool) tokenRank(x Word) (int, bool) {
	if KindOf(x) != Text {
		return 0, false
	}
	r := p.rendering
	id := uint64(x >> 2)
	slot := id % uint64(len(r.rankCache))
	if r.rankCache != nil {
		if e := r.rankCache[slot]; e.text == x {
			return e.rank, true
		}
	}
	n, ok := r.ranks[p.Strings[id]]
	if ok {
		if r.rankCache == nil {
			r.rankCache = new(rankTable)
		}
		r.rankCache[slot] = rankEntry{x, n}
	}
	return n, ok
}

func (p *Pool) tlcCompare(x, y Word, depth int) (int, error) {
	if x == y {
		if KindOf(x) >= Set && p.Tracking() && !p.identityIndependent(x, depth) {
			p.rendering.identityComparisons++
		}
		return 0, nil
	}
	if depth > 256 || KindOf(x) != KindOf(y) {
		return 0, ErrRenderingEvidence
	}
	switch KindOf(x) {
	case Text:
		a, ok := p.tokenRank(x)
		b, known := p.tokenRank(y)
		if !ok || !known {
			return 0, ErrRenderingEvidence
		}
		return cmp.Compare(a, b), nil
	case Atom:
		return 0, ErrRenderingEvidence
	case Number, Boolean:
		return p.Compare(x, y), nil
	}
	a, b := p.Items(x), p.Items(y)
	if KindOf(x) == Mapping {
		if len(a) != len(b) {
			return 0, ErrRenderingEvidence
		}
		p.Normalize(x)
		p.Normalize(y)
		var err error
		a, err = p.orderedPairs(x, a)
		if err != nil {
			return 0, err
		}
		b, err = p.orderedPairs(y, b)
		if err != nil {
			return 0, err
		}
		for j := 0; j < len(a); j += 2 {
			if a[j] != b[j] {
				return 0, ErrRenderingEvidence
			}
		}
	} else {
		if d := cmp.Compare(len(a), len(b)); d != 0 {
			return d, nil
		}
		// Nested sets with several non-numeric members require their own
		// normalization order. Refuse an unproved comparison.
		if len(a) > 1 && (KindOf(a[0]) >= Text || KindOf(b[0]) >= Text) {
			return 0, ErrRenderingEvidence
		}
	}
	for j, v := range a {
		if d, err := p.tlcCompare(v, b[j], depth+1); d != 0 || err != nil {
			return d, err
		}
	}
	return 0, nil
}

func (p *Pool) orderedPairs(x Word, a []Word) ([]Word, error) {
	if len(a) <= 2 {
		return a, nil
	}
	if KindOf(a[0]) == Number {
		return a, nil
	}
	if o := p.slot(x); o != nil && !o.normalized && len(o.fields) > 0 {
		out := make([]Word, 0, len(a))
		for _, k := range o.fields {
			v, ok := p.Lookup(x, k)
			if !ok {
				return nil, ErrRenderingEvidence
			}
			out = append(out, k, v)
		}
		return out, nil
	}
	type pair struct {
		key, v Word
		rank   int
	}
	pairs := make([]pair, len(a)/2)
	for j := range pairs {
		rank, ok := p.tokenRank(a[j*2])
		if !ok {
			return nil, ErrRenderingEvidence
		}
		pairs[j] = pair{a[j*2], a[j*2+1], rank}
	}
	slices.SortFunc(pairs, func(u, v pair) int { return cmp.Compare(u.rank, v.rank) })
	out := make([]Word, len(a))
	for j, e := range pairs {
		out[2*j], out[2*j+1] = e.key, e.v
	}
	return out, nil
}

// OverrideForm records the left-biased append order used by TLC before
// fingerprinting. Record-to-function conversion normalizes the input
// record. An existing function keeps its own order until normalization.
func (p *Pool) OverrideForm(result, left, right Word) Word {
	if !p.Tracking() {
		return result
	}
	if a := p.Items(result); len(a) == 0 || KindOf(a[0]) == Number {
		return p.MarkForm(result, Function, nil)
	}
	var pairs []Word
	for j, x := range []Word{left, right} {
		if p.Form(x) == Record {
			p.Normalize(x)
		}
		a, err := p.orderedPairs(x, p.Items(x))
		if err != nil {
			p.MarkForm(result, Function, nil)
			if o := p.slot(result); o != nil {
				o.unknown = true
			}
			return result
		}
		for i := 0; i < len(a); i += 2 {
			if j == 1 {
				if _, exists := p.Lookup(left, a[i]); exists {
					continue
				}
			}
			pairs = append(pairs, a[i], a[i+1])
		}
	}
	return p.MarkForm(result, Function, pairs)
}
