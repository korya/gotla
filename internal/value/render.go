package value

import "strings"

type printer struct {
	*Pool
	b              strings.Builder
	limit          int
	model, witness bool
	err            error
}

// ModelText observes presentation, whereas BoundedText remains available
// to diagnostics. A witness must distinguish a function from a tuple
// even if TLC would print the two model values identically.
func (p *Pool) ModelText(x Word, limit int, witness bool) (string, bool, error) {
	r := printer{Pool: p, limit: limit, model: p.Tracking(), witness: witness}
	if !r.render(x, 0) {
		return "", false, r.err
	}
	return r.b.String(), true, nil
}

func (r *printer) render(x Word, depth int) bool {
	p, b, limit := r.Pool, &r.b, r.limit
	if (r.model && depth > 512) || b.Len() > limit {
		return false
	}
	if r.model && depth%16 == 0 {
		if err := p.Charge(0); err != nil {
			r.err = err
			return false
		}
	}
	if KindOf(x) < Atom {
		b.WriteString(x.Text(p.Strings))
		return b.Len() <= limit
	}
	if KindOf(x) == Atom {
		b.WriteString(p.Strings[x>>4])
		return b.Len() <= limit
	}
	a := p.Items(x)
	form := p.Form(x)
	if r.model {
		if p.Unknown(x) {
			r.err = ErrRenderingEvidence
			return false
		}
		if form == Interval && len(a) > 0 {
			b.WriteString(a[0].Text(p.Strings))
			b.WriteString("..")
			b.WriteString(a[len(a)-1].Text(p.Strings))
			return b.Len() <= limit
		}
		if KindOf(x) == Set {
			a, r.err = p.Enumeration(a)
		} else {
			a, r.err = p.orderedPairs(x, a)
		}
		if r.err != nil {
			return false
		}
	}

	left, right, sep := "{", "}", ", "
	step := 1
	record := false
	if KindOf(x) == Mapping {
		step = 2
		if p.Sequence(x) && !(r.witness && form == Function && len(a) > 0) {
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
				if !r.render(a[i], depth+1) {
					return false
				}
				b.WriteString(" :> ")
			}
		}
		if !r.render(a[i+step-1], depth+1) {
			return false
		}
	}
	b.WriteString(right)
	return b.Len() <= limit
}
