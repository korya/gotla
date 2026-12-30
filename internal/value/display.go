package value

// CopyDisplay copies the two borrowed rows into an isolated display pool.
// Projecting a row may sort its fields, intern strings or exhaust a limit.
// None of those operations may change the next row or the search worker.
func (p *Pool) CopyDisplay(src *Pool, from, to []Word) ([]Word, []Word, error) {
	// A borrowed string table can assign a different spelling to the same ID.
	if p.Tracking() {
		p.rendering.rankCache = nil
	}
	p.Strings = src.Strings[:len(src.Strings):len(src.Strings)]
	copied := make(map[Word]Word)
	var clone func(Word, int) (Word, error)
	clone = func(x Word, depth int) (Word, error) {
		if KindOf(x) < Set {
			return x, nil
		}
		if v, ok := copied[x]; ok {
			return v, nil
		}
		if depth > 512 {
			return 0, ErrRenderingEvidence
		}
		a := src.Items(x)
		if err := p.Charge(64 + len(a)*8); err != nil {
			return 0, err
		}
		v, out := p.Alloc(KindOf(x), len(a))
		for j, item := range a {
			child, err := clone(item, depth+1)
			if err != nil {
				return 0, err
			}
			out[j] = child
		}
		p.MarkForm(v, src.Form(x), nil)
		if err := p.Charge(0); err != nil {
			return 0, err
		}
		o := p.slot(v)
		if !src.Tracking() {
			o.unknown = true
		} else if original := src.slot(x); original != nil {
			o.normalized = original.normalized
			o.unknown = original.unknown
			if len(original.fields) > 0 {
				if err := p.Charge(len(original.fields) * 8); err != nil {
					return 0, err
				}
				for _, k := range original.fields {
					key, err := clone(k, depth+1)
					if err != nil {
						return 0, err
					}
					o = p.slot(v)
					o.fields = append(o.fields, key)
				}
			}
		} else {
			o.normalized = true
		}
		copied[x] = v
		return v, nil
	}
	rows := [2][]Word{make([]Word, len(from)), make([]Word, len(to))}
	for i, row := range [][]Word{from, to} {
		for j, x := range row {
			v, err := clone(x, 0)
			if err != nil {
				return nil, nil, err
			}
			rows[i][j] = v
		}
	}
	return rows[0], rows[1], nil
}

func (p *Pool) Unknown(x Word) bool {
	o := p.slot(x)
	return o != nil && o.unknown
}
