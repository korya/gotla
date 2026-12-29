package model

import (
	"slices"
	"testing"

	r "github.com/korya/gotla/internal/resolved"
)

func TestOverrideSelection(t *testing.T) {
	root, middle, inner := new(r.Module), new(r.Module), new(r.Module)
	i, k, j, f := &r.Symbol{Module: root, Arity: 1}, &r.Symbol{Module: root, Arity: 1}, &r.Symbol{Module: middle}, &r.Symbol{Module: inner}
	ref := func(ns ...*r.Symbol) r.Reference {
		v := r.Reference{Target: f}
		for _, x := range ns {
			v.Path = v.Path.Qualify(x, 0)
		}
		return v
	}
	all := []Assignment{{From: ref()}, {From: ref(), Scope: inner}, {From: ref(j), Scope: middle}, {From: ref(i, j)}}
	for _, reverse := range []bool{false, true} {
		ordered := slices.Clone(all)
		if reverse {
			slices.Reverse(ordered)
		}
		idx, e := Index(ordered)
		if e != nil {
			t.Fatal(e)
		}
		for _, tc := range []struct {
			use  r.Reference
			want int
		}{
			{ref(), 0}, {ref(i), 1}, {ref(j), 2}, {ref(k, j), 2}, {ref(i, j), 3},
		} {
			use := tc.use
			use.Env = new(r.Instance)
			if use.Path != nil {
				use.Path.Call = 42
			}
			got := idx.Lookup(use)
			if got == nil || got.From != all[tc.want].From || got.Scope != all[tc.want].Scope {
				t.Fatalf("wrong selection for %d: %v", tc.want, got)
			}
		}
	}
	for _, a := range all {
		if _, err := Index([]Assignment{a, a}); err == nil || err.Kind != "config-error" {
			t.Fatal("accepted duplicate", a)
		}
	}
	idx, err := Index(nil)
	if err != nil || idx.Lookup(ref()) != nil || idx.Has(f) || len(idx.Assignments()) != 0 {
		t.Fatal("empty configuration")
	}
	if _, err := Index([]Assignment{{}}); err == nil {
		t.Fatal("missing declaration")
	}
}

func TestImportedOverrides(t *testing.T) {
	m := new(r.Module)
	f := &r.Symbol{Module: m}
	bare := &r.Symbol{Module: m, Imported: f}
	copy1 := &r.Symbol{Module: m, Imported: bare, Substituted: true}
	copy2 := &r.Symbol{Module: m, Imported: copy1, Substituted: true}
	all := []Assignment{{From: r.Reference{Target: bare}}, {From: r.Reference{Target: f}, Scope: m}, {From: r.Reference{Target: copy1}}}
	for i := 1; i <= len(all); i++ {
		idx, err := Index(all[:i])
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []*r.Symbol{bare, f, copy1, copy2} {
			want := &all[0]
			if x == copy1 || x == copy2 {
				want = nil
				if i >= 2 {
					want = &all[1]
				}
				if i == 3 && x == copy1 {
					want = &all[2]
				}
			}
			if got := idx.Lookup(r.Reference{Target: x}); got != want || !idx.Has(x) {
				t.Fatalf("setting %d: got %v want %v", i, got, want)
			}
		}
	}
}

func BenchmarkOverrideLookup(b *testing.B) {
	m := new(r.Module)
	x := &r.Symbol{Module: m}
	direct := r.Reference{Target: x}
	all := []Assignment{{From: direct}, {From: direct, Scope: m}}
	nested := func(sibling *r.Symbol) r.Reference {
		v := direct
		v.Path = v.Path.Qualify(sibling, 0)
		for range 16 {
			v.Path = v.Path.Qualify(x, 0)
		}
		return v
	}
	for range 128 {
		all = append(all, Assignment{From: nested(new(r.Symbol))})
	}
	idx, err := Index(all)
	if err != nil {
		b.Fatal(err)
	}
	cases := []struct {
		name string
		idx  *Overrides
		use  r.Reference
		want *Assignment
	}{
		{"Empty", nil, direct, nil}, {"Direct", idx, direct, &all[0]},
		{"Module", idx, r.Reference{Target: x, Path: (*r.Path)(nil).Qualify(x, 0)}, &all[1]},
		{"Exact", idx, all[2].From, &all[2]},
		{"Sibling", idx, nested(new(r.Symbol)), &all[1]},
		{"Miss", idx, r.Reference{Target: new(r.Symbol)}, nil},
	}
	for b.Loop() {
		for _, tc := range cases {
			if tc.idx.Lookup(tc.use) != tc.want {
				b.Fatal(tc.name)
			}
		}
	}
	b.ReportMetric(float64(len(cases)), "lookups/op")
}
