package bind

import (
	"testing"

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
	if e != nil || len(m.Checks) != 2 || !m.Deadlock || m.Assignments[0].Replacement != nil {
		t.Fatal(e)
	}
	_, b := fixture()
	b.Entries[3].Value = "Replacement"
	b.Entries[3].Override = true
	m2, e := Model(t.Context(), p, b, true)
	if e != nil || m2.Deadlock || m2.Assignments[0].Replacement != p.Root.Exports["Replacement"] || m.Assignments[0].Replacement != nil {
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
