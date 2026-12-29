package bind

import (
	"context"
	"strconv"
	"testing"

	"github.com/korya/gotla/internal/model"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func TestConfiguredPredicateBinding(t *testing.T) {
	p, c := fixture()
	original := p.Root.Exports["P"]
	setting := settings.Entry{Directive: "CONSTANT", Name: "P", Literal: &settings.Literal{Text: "TRUE"}}
	c.Entries = append(c.Entries, setting, settings.Entry{Directive: "CONSTRAINT", Name: "P"})
	bound, err := Model(t.Context(), p, c, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, ob := range []model.Obligation{bound.Obligations[0], bound.Constraints[0]} {
		if ob.Origin != model.Satisfied || ob.Expr.Module != p.Root || ob.Expr.ID != original.ID || ob.Request.Name != "P" {
			t.Fatal(ob)
		}
	}
	// Reuse the resolved project without a literal in a second configuration.
	plain := *c
	plain.Entries = c.Entries[:4]
	again, err := Model(t.Context(), p, &plain, false)
	if err != nil || again.Obligations[0].Origin != model.Original || again.Obligations[0].Expr.ID != 2 || bound.Overrides.Lookup(find(p.Root, "P")) == nil {
		t.Fatal(again, err)
	}
	// The same assignment alone cannot relax an unrelated definition's level.
	plain.Entries = append([]settings.Entry{setting}, c.Entries[:2]...)
	plain.Entries = append(plain.Entries, c.Entries[3])
	if _, err := Model(t.Context(), p, &plain, false); err == nil || err.Kind != "config-error" {
		t.Fatal(err)
	}
}

func TestPredicateInspection(t *testing.T) {
	p, _ := fixture()
	m := p.Root
	f, _ := source.New("Example.tla", "/\\ TRUE FALSE")
	tree := &s.Tree{Tokens: s.Tokens{File: f, Items: []source.Range{{Start: 0, End: 2}, {Start: 3, End: 7}, {Start: 8, End: 13}}},
		Nodes: []s.Node{{}, {Kind: s.Definition, Child: 2}, {Kind: s.Literal, Head: 1}, {Kind: s.List, Child: 4}, {Kind: s.Ref, Next: 5}, {Kind: s.Ref}}}
	m.Unit.Tree = tree
	m.Refs = map[s.ID]r.Reference{4: {Target: m.Exports["P"]}, 5: {Target: m.Exports["P"]}}
	e := settings.Entry{Directive: "PROPERTY", Name: "Goal", At: f.At(0, 2)}
	expr := r.Expr{Module: m, ID: 3}
	// List, first reference, shared body and second reference.
	for _, budget := range []int{3, 4} {
		v := predicateInspector{ctx: t.Context(), remaining: budget}
		err := v.visit(e, expr, 0)
		if budget == 3 && (err == nil || err.Kind != "unsupported" || err.Property != "Goal") || budget == 4 && (err != nil || v.remaining != 0) {
			t.Fatal(budget, err)
		}
	}
	v := predicateInspector{ctx: t.Context(), remaining: 1000}
	leaf := r.Expr{Module: m, ID: 2}
	if err := v.visit(e, leaf, 255); err != nil {
		t.Fatal(err)
	}
	if err := v.visit(e, leaf, 256); err == nil || err.Kind != "unsupported" {
		t.Fatal(err)
	}
	tree.Nodes[2].Head = 2
	// A previous constraint visit must not hide a property conjunct.
	filter := model.Obligation{Kind: "CONSTRAINT", Request: settings.Entry{Directive: "CONSTRAINT"}, Expr: expr}
	goal := model.Obligation{Kind: "initial", Request: e, Expr: expr}
	bound := &model.Model{Constraints: []model.Obligation{filter}, Obligations: []model.Obligation{goal}}
	if err := inspectPredicates(t.Context(), bound); err == nil || err.Property != "Goal" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := inspectPredicates(ctx, bound); err == nil || err.Kind != "cancelled" {
		t.Fatal(err)
	}
	// A wide conjunction exhausts work without creating any new obligation.
	tree.Nodes[2].Head = 1
	for i := 0; i < 1<<18; i++ {
		tree.Nodes[len(tree.Nodes)-1].Next = s.ID(len(tree.Nodes))
		tree.Nodes = append(tree.Nodes, s.Node{Kind: s.Literal, Head: 1})
	}
	if err := inspectPredicates(t.Context(), bound); err == nil || err.Kind != "unsupported" {
		t.Fatal(err)
	}
}

func BenchmarkBindPredicates(b *testing.B) {
	p, c := fixture()
	m := p.Root
	m.Levels = []r.Level{0, r.State, r.State, r.Constant}
	m.Unit.Tree.Nodes[2].Kind = s.Ref
	m.Unit.Tree.Nodes = append(m.Unit.Tree.Nodes, s.Node{Kind: s.Definition, Child: 4}, s.Node{Kind: s.Literal})
	m.Exports["Shared"] = &r.Symbol{Name: "Shared", Kind: s.Definition, Module: m, ID: 3}
	m.Refs = map[s.ID]r.Reference{2: {Target: m.Exports["Shared"]}}
	for i := 0; i < 128; i++ {
		name := "Check" + strconv.Itoa(i)
		m.Exports[name] = &r.Symbol{Kind: s.Definition, Name: name, Module: m, ID: 1, Level: r.State}
		c.Entries = append(c.Entries, settings.Entry{Directive: "PROPERTY", Name: name})
		if i%2 == 0 {
			c.Entries = append(c.Entries, settings.Entry{Directive: "CONSTANT", Name: name, Literal: &settings.Literal{Text: "TRUE"}})
		}
	}
	for b.Loop() {
		bound, err := Model(b.Context(), p, c, false)
		if err != nil || len(bound.Obligations) != 129 {
			b.Fatal(err)
		}
	}
}
