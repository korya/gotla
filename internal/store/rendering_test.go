package store

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func renderStore(ctx context.Context) (*value.Pool, *Compact, *Rendered) {
	p := new(value.Pool)
	p.Track(nil, ctx)
	c := WithPacking(WithPool(New(ctx, 2, 80000), p))
	return p, c, WithRendering(c, p, true)
}
func interval(p *value.Pool) value.Word {
	return p.MarkForm(p.Set([]value.Word{value.Int(1), value.Int(2)}), value.Interval, nil)
}

func TestRenderedStore(t *testing.T) {
	p, c, s := renderStore(t.Context())
	for i := range 66000 {
		n := i
		if i == 65537 {
			n = -1
		}
		if id, fresh, err := s.Intern(state.View{value.Int(n), interval(p)}); err != nil || !fresh || int(id) != i+1 {
			t.Fatal(i, id, fresh, err)
		}
		p.Reset(0)
	}
	if c.fields == nil || c.suffix == nil {
		t.Fatal("missing conversion or suffix")
	}
	for _, id := range []state.ID{1, 65535, 65536, 65537, 65538, 66000} {
		row, err := s.Lookup(id)
		if err != nil {
			t.Fatal(err)
		}
		if text, err := s.Witness(row, 1); err != nil || text != "1..2" {
			t.Fatal(id, text, err)
		}
		// A known candidate with no canonical allocation can still change a label.
		for i := range 3 {
			other := p.Set([]value.Word{value.Int(1), value.Int(2)})
			if i == 1 {
				p.MarkForm(other, value.Interval, nil)
			}
			got, fresh, err := s.Intern(state.View{row[0], other})
			if err != nil || got != id || fresh || s.Different != (i != 1) || p.Form(row[1]) != value.Interval {
				t.Fatal(id, got, fresh, s.Different, err)
			}
			p.Reset(0)
		}
	}
	if p.Retained() != 1 {
		t.Fatal(p.Retained())
	}
}

func TestRenderedView(t *testing.T) {
	for _, policy := range []ViewPolicy{RejectMerge, RetainTarget} {
		p := new(value.Pool)
		p.Track(nil, t.Context())
		v := WithView(WithPool(New(t.Context(), 2, 8), p), []int{0})
		v.Policy = policy
		s := WithRendering(v, p, true)
		if _, fresh, err := s.Intern(state.View{0, interval(p)}); err != nil || !fresh {
			t.Fatal(err)
		}
		p.Reset(0)
		_, fresh, err := s.Intern(state.View{0, p.Set([]value.Word{value.Int(1), value.Int(2)})})
		if err != nil || fresh || !s.Different || v.Merged || v.Target != nil {
			t.Fatal(err, v.Target)
		}
		p.Reset(0)
		_, _, err = s.Intern(state.View{0, p.Tuple([]value.Word{interval(p)})})
		if policy == RejectMerge {
			if err != ErrViewCollision {
				t.Fatal(err)
			}
		} else {
			if err != nil || v.Target == nil || !v.Merged || s.Different {
				t.Fatal(err)
			}
			p.Reset(0)
			if text, err := s.Witness(v.Target, 1); err != nil || text != "<<1..2>>" {
				t.Fatal(text, err)
			}
		}
	}
}

func TestRenderedRollback(t *testing.T) {
	p, c, s := renderStore(t.Context())
	c.base.hash = func([]value.Word) uint64 { return 1 }
	for i := range 20 {
		if _, fresh, err := s.Intern(state.View{value.Int(i), interval(p)}); err != nil || !fresh {
			t.Fatal(i, err)
		}
		p.Reset(0)
	}
	// Keep the current borrowed row valid across failed and duplicate inserts.
	row, _ := s.Lookup(1)
	if err := p.Charge(value.MaxRenderingBytes); err != value.ErrRenderingStorage {
		t.Fatal(err)
	}
	if _, _, err := s.Intern(row); err != value.ErrRenderingStorage {
		t.Fatal(err)
	}
	if _, err := s.Witness(row, 1); err != value.ErrRenderingStorage {
		t.Fatal(err)
	}
}

func BenchmarkRenderedStore(b *testing.B) {
	p, _, s := renderStore(b.Context())
	if _, _, err := s.Intern(state.View{0, interval(p)}); err != nil {
		b.Fatal(err)
	}
	p.Reset(0)
	b.ReportAllocs()
	for b.Loop() {
		if _, fresh, err := s.Intern(state.View{0, interval(p)}); err != nil || fresh {
			b.Fatal(err)
		}
		p.Reset(0)
		if row, err := s.Lookup(1); err != nil || p.Form(row[1]) != value.Interval {
			b.Fatal(row, err)
		}
	}
}

func BenchmarkRenderInsertion(b *testing.B) {
	for _, track := range []bool{false, true} {
		name := "disabled"
		if track {
			name = "tracked"
		}
		b.Run(name, func(b *testing.B) {
			var p *value.Pool
			var s visited
			b.ReportAllocs()
			for n := 0; b.Loop(); n++ {
				if n%4096 == 0 {
					p = new(value.Pool)
					s = WithPool(New(b.Context(), 2, 4096), p)
					if track {
						p.Track(nil, b.Context())
						s = WithRendering(s, p, false)
					}
				}
				if _, fresh, err := s.Intern(state.View{value.Int(n), interval(p)}); err != nil || !fresh {
					b.Fatal(err)
				}
				p.Reset(0)
			}
		})
	}
}

func BenchmarkRenderLookup(b *testing.B) {
	p, _, s := renderStore(b.Context())
	if _, _, err := s.Intern(state.View{0, interval(p)}); err != nil {
		b.Fatal(err)
	}
	p.Reset(0)
	b.ReportAllocs()
	for b.Loop() {
		if row, err := s.Lookup(1); err != nil || p.Form(row[1]) != value.Interval {
			b.Fatal(err)
		}
	}
}
