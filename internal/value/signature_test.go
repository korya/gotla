package value

import "testing"

func TestInputForms(t *testing.T) {
	p := renderPool(t.Context())
	plain := p.Set([]Word{Int(1)})
	interval := p.MarkForm(p.Set([]Word{Int(1)}), Interval, nil)
	a, b := p.Tuple([]Word{plain}), p.Tuple([]Word{interval})
	x, ok := p.InputForms(a)
	y, other := p.InputForms(b)
	if !ok || !other || x == y || !p.Equal(a, b) {
		t.Fatal("nested form lost")
	}
	p.Normalize(a)
	z, ok := p.InputForms(a)
	if !ok || z == x {
		t.Fatal("normalization lost")
	}
	record, pairs := p.Alloc(Mapping, 4)
	copy(pairs, []Word{String(0), Int(1), String(1), Int(2)})
	p.MarkForm(record, Record, pairs)
	if _, ok := p.InputForms(record); ok {
		t.Fatal("unresolved field order")
	}
	for range 65 {
		a = p.Tuple([]Word{a})
	}
	if _, ok := p.InputForms(a); ok {
		t.Fatal("depth limit")
	}
	big, _ := p.Alloc(Set, 257)
	if _, ok := p.InputForms(big); ok {
		t.Fatal("work limit")
	}
	nested := p.Set([]Word{String(0), String(1)})
	if _, err := p.tlcCompare(nested, nested, 0); err != nil || p.IdentityComparisons() != 1 {
		t.Fatal("unrecorded shortcut")
	}
	if _, err := p.tlcCompare(plain, plain, 0); err != nil || p.IdentityComparisons() != 1 {
		t.Fatal("scalar set blocked")
	}
}

func BenchmarkInputForms(b *testing.B) {
	p := renderPool(b.Context())
	x := p.Tuple([]Word{p.Set([]Word{Int(1), Int(2)})})
	for b.Loop() {
		if _, ok := p.InputForms(x); !ok {
			b.Fatal()
		}
	}
}
