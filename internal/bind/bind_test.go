package bind

import (
	"slices"
	"strconv"
	"testing"

	"github.com/korya/gotla/internal/model"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func fixture() (*r.Project, *settings.Config) {
	f, _ := source.New("M.tla", "M")
	m := &r.Module{Unit: &s.Unit{Tree: &s.Tree{Tokens: s.Tokens{File: f}, Nodes: []s.Node{{}, {Kind: s.Definition, Child: 2}, {Kind: s.Literal}}}}, Exports: map[string]*r.Symbol{}}
	for n, l := range map[string]r.Level{"Init": r.State, "Next": r.Action, "P": r.State, "Replacement": r.Constant, "A": r.Constant} {
		m.Exports[n] = &r.Symbol{Name: n, Module: m, Level: l, ID: 1, Kind: s.Definition}
	}
	m.Exports["A"].Kind = s.Constant
	return &r.Project{Root: m}, &settings.Config{File: f, Entries: []settings.Entry{{Directive: "INIT", Name: "Init"}, {Directive: "NEXT", Name: "Next"}, {Directive: "INVARIANT", Name: "P"}, {Directive: "CONSTANT", Name: "A", Value: "2"}}}
}

func TestBindings(t *testing.T) {
	p, c := fixture()
	m, e := Model(t.Context(), p, c, false)
	if e != nil || len(m.Checks) != 2 || !m.Deadlock || m.Assignments[0].To.Target != nil {
		t.Fatal(e)
	}
	only := &settings.Config{File: c.File, Entries: c.Entries[3:]}
	constants, err := Model(t.Context(), p, only, false)
	if err != nil || !constants.ConstantsOnly || constants.Deadlock || len(constants.Checks) != 0 {
		t.Fatal(constants, err)
	}
	p.Root.Exports["v"] = &r.Symbol{Kind: s.Variable}
	if _, err := Model(t.Context(), p, only, false); err == nil {
		t.Fatal("variable without behavior accepted")
	}
	delete(p.Root.Exports, "v")
	_, b := fixture()
	b.Entries[3].Value = "Replacement"
	b.Entries[3].Override = true
	m2, e := Model(t.Context(), p, b, true)
	if e != nil || m2.Deadlock || m2.Assignments[0].To.Target != p.Root.Exports["Replacement"] || m.Assignments[0].To.Target != nil {
		t.Fatal(e)
	}
	for _, edit := range []func(*settings.Config){
		func(c *settings.Config) { c.Entries = c.Entries[:3] },
		func(c *settings.Config) { c.Entries[1].Name = "Missing" },
		func(c *settings.Config) { c.Entries[2].Name = "Next" },
		func(c *settings.Config) { c.Entries = append(c.Entries, c.Entries[2]) },
		func(c *settings.Config) { c.Entries[3].Override = true },
		func(c *settings.Config) {
			c.Entries = append(c.Entries, settings.Entry{Directive: "SPECIFICATION", Name: "P"})
		},
	} {
		_, c := fixture()
		edit(c)
		if got, e := Model(t.Context(), p, c, false); e == nil || got != nil {
			t.Fatal("bad configuration accepted")
		}
	}
}

func BenchmarkBind(b *testing.B) {
	p, c := fixture()
	for b.Loop() {
		m, e := Model(b.Context(), p, c, false)
		if e != nil || len(m.Behavior) != 2 || len(m.Checks) != 2 {
			b.Fatal(e)
		}
	}
}

func TestReplacementOrder(t *testing.T) {
	p, c := fixture()
	mod := p.Root
	tree := mod.Unit.Tree
	tree.Nodes = append(tree.Nodes, s.Node{Kind: s.Definition, Child: 4}, s.Node{Kind: s.Literal})
	mod.Exports["Replacement"].ID = 3
	c.Entries = append(c.Entries, settings.Entry{Directive: "CONSTANT", Name: "P", Value: "Replacement", Override: true})
	m, err := Model(t.Context(), p, c, false)
	if err != nil || m.Checks[0] != "P" || m.Obligations[0].Expr.ID != 4 {
		t.Fatal(err, m)
	}
	mod.Exports["Replacement"].Level = r.State
	c.Entries = append(c.Entries, settings.Entry{Directive: "CONSTANT", Name: "Replacement", Value: "P", Override: true})
	if m, err = Model(t.Context(), p, c, false); err == nil || m != nil {
		t.Fatal("accepted override cycle")
	}
}

func TestFairBinding(t *testing.T) {
	f, _ := source.New("M.tla", `\A \E WF_`)
	t1 := &s.Tree{Tokens: s.Tokens{File: f, Items: []source.Range{{Start: 0, End: 2}, {Start: 3, End: 5}, {Start: 6, End: 9}}},
		Nodes: []s.Node{{}, {Kind: s.Quantifier, Child: 2}, {Kind: s.Bound, Next: 3}, {Kind: s.Group, Child: 4}, {Kind: s.Fair, Head: 2}}}
	mod := &r.Module{Unit: &s.Unit{Tree: t1}, Levels: []r.Level{0, r.Temporal}}
	expr := r.Expr{Module: mod, ID: 1}
	req := settings.Entry{Name: "All", At: f.At(0, 2)}
	for _, behavior := range []bool{false, true} {
		var out []model.Obligation
		if err := split(&model.Model{}, &out, expr, req, behavior, 0); err != nil || len(out) != 1 || out[0].Expr != expr || out[0].Kind != "quantified fairness" || out[0].Request.Name != "All" {
			t.Fatal(out, err)
		}
	}
	t1.Nodes[1].Head = 1
	var out []model.Obligation
	if err := split(&model.Model{}, &out, expr, req, true, 0); err == nil || len(out) > 0 {
		t.Fatal("existential accepted")
	}
}

func TestScopedBinding(t *testing.T) {
	p, c := fixture()
	inner, _ := fixture()
	for _, name := range []string{"I", "J"} {
		p.Root.Exports[name] = &r.Symbol{Name: name, Module: p.Root, Instance: &r.Instance{Module: inner.Root}}
	}
	c.Entries = append(c.Entries, settings.Entry{Directive: "CONSTANT", Name: "I!P", Value: "J!Replacement", Override: true})
	c.Entries[2].Name = "I!P"
	first, e := Model(t.Context(), p, c, false)
	if e != nil {
		t.Fatal(e)
	}
	other := *c
	other.Entries = slices.Clone(c.Entries[:4])
	second, e := Model(t.Context(), p, &other, false)
	if e != nil {
		t.Fatal(e)
	}
	i, j := p.Root.Exports["I"], p.Root.Exports["J"]
	if first.Obligations[0].Expr.Env != j.Instance || second.Obligations[0].Expr.Env != i.Instance ||
		first.Overrides.Lookup(find(p.Root, "I!P")) == nil || second.Overrides.Lookup(find(p.Root, "I!P")) != nil || first.Overrides.Lookup(find(p.Root, "J!P")) != nil {
		t.Fatal("replacement leaked between instances or models")
	}
}

func TestTemporalOverrideBody(t *testing.T) {
	p, c := fixture()
	m := p.Root
	m.Unit.Tree.Nodes[2].Kind = s.Ref
	m.Refs = map[s.ID]r.Reference{2: {Target: m.Exports["A"]}}
	m.Levels = []r.Level{0, r.Temporal, r.Temporal}
	// The reference needs a temporal body even though the selected
	// export now supplies only a value. Never expand the original.
	c.Entries[2].Directive = "PROPERTY"
	c.Entries = append(c.Entries, settings.Entry{Directive: "INVARIANT", Name: "deadlock"})
	m.Exports["deadlock"] = m.Exports["P"]
	bound, e := Model(t.Context(), p, c, false)
	if e != nil || bound.Deferred == nil || bound.Deferred.Kind != "unsupported" || bound.Deferred.Property != "P" || len(bound.Obligations) != 1 || !slices.Equal(bound.Checks, []string{"P", "deadlock", "@deadlock"}) {
		t.Fatal(e, bound)
	}
}

func BenchmarkBindInstances(b *testing.B) {
	p, c := fixture()
	inner, _ := fixture()
	middle, _ := fixture()
	middle.Root.Exports["J"] = &r.Symbol{Module: middle.Root, Instance: &r.Instance{Module: inner.Root}}
	for i := 0; i < 128; i++ {
		name := "I" + strconv.Itoa(i)
		p.Root.Exports[name] = &r.Symbol{Name: name, Module: p.Root, Instance: &r.Instance{Module: middle.Root}}
		c.Entries = append(c.Entries, settings.Entry{Directive: "CONSTANT", Name: name + "!J!P", Value: "Replacement", Override: true})
	}
	c.Entries[2].Name = "I63!J!P"
	for b.Loop() {
		m, e := Model(b.Context(), p, c, false)
		if e != nil || len(m.Assignments) != 129 || m.Obligations[0].Expr.Module != p.Root {
			b.Fatal(e)
		}
	}
}
