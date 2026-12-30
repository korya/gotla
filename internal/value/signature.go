package value

// Forms records constructor tags in canonical traversal order. Only compare
// signatures together with the full canonical value, which fixes the tree
// structure. Zero terminates shorter signatures.
type Forms [64]byte

func (p *Pool) InputForms(x Word) (Forms, bool) {
	var forms Forms
	count, left := 0, 256
	ok := p.appendForms(x, &forms, &count, &left)
	return forms, ok
}

func (p *Pool) appendForms(x Word, forms *Forms, count, left *int) bool {
	if KindOf(x) < Set {
		return true
	}
	if *count == len(forms) || p.Unknown(x) {
		return false
	}
	tag := byte(p.Form(x)) + 1
	if x.Temporary() {
		o := p.slot(x)
		if o == nil || !o.normalized {
			// Comparing this occurrence could change a later rendering.
			if o != nil && len(o.fields) > 0 {
				return false
			}
			tag |= 128
		}
	}
	forms[*count] = tag
	*count++
	items := p.Items(x)
	if len(items) > *left {
		return false
	}
	*left -= len(items)
	for _, v := range items {
		if KindOf(v) >= Set && !p.appendForms(v, forms, count, left) {
			return false
		}
	}
	return true
}

// A comparison decided by composite handle identity may fail for equal
// values with distinct handles. Do not memoize an enclosing computation.
func (p *Pool) IdentityComparisons() uint64 { return p.rendering.identityComparisons }

// Equal flat values would also compare successfully with distinct handles
// if the comparison needs no missing rank or nested ordering evidence.
func (p *Pool) identityIndependent(x Word, depth int) bool {
	a := p.Items(x)
	if depth >= 256 || len(a) > 32 {
		return false
	}
	for j, v := range a {
		if KindOf(v) >= Set {
			return false
		}
		if KindOf(x) == Set {
			if len(a) > 1 && KindOf(v) >= Text {
				return false
			}
		} else if j%2 == 0 && len(a) > 2 && KindOf(v) != Number {
			if _, ok := p.tokenRank(v); !ok {
				return false
			}
		}
	}
	return true
}
