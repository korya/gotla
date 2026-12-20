package value

import "testing"

func TestRetainedOrdinal(t *testing.T) {
	var p Pool
	x := p.Set([]Word{Int(1)})
	for _, v := range []Word{Int(-1), True, String(0), Model(0), x} {
		if _, ok := p.Ordinal(v); ok {
			t.Fatal(v)
		}
	}
	stable := p.Keep(x)
	for _, v := range []Word{x, stable} {
		if id, ok := p.Ordinal(v); !ok || id != 0 {
			t.Fatal(v, id, ok)
		}
	}
	revision := p.Revision()
	p.Rollback(1)
	if p.Revision() != revision {
		t.Fatal("no-op rollback invalidated ordinals")
	}
	p.Rollback(0)
	if p.Revision() == revision {
		t.Fatal("reused ordinal without changing revision")
	}
	if _, ok := p.Ordinal(x); ok {
		t.Fatal("discarded handle still canonical")
	}
}
