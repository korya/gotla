// Package frontend bridges native observations to independent comparison facts.
// Product code never imports this package or any other reference helper.
package frontend

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/bind"
	"github.com/korya/gotla/internal/config"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/files"
	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/resolve"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func listSizes(t *s.Tree, i s.ID, out *[]int) {
	if t.Nodes[i].Kind != s.List {
		return
	}
	count := 0
	for j := t.First(i); j != 0; j = t.Next(j) {
		count++
	}
	*out = append(*out, count)
	for j := t.First(i); j != 0; j = t.Next(j) {
		listSizes(t, j, out)
	}
}

func role(ob model.Obligation) string {
	if ob.Kind == "quantified fairness" {
		t, i := ob.Expr.Module.Unit.Tree, ob.Expr.ID
		for t.Nodes[i].Kind == s.Quantifier || t.Nodes[i].Kind == s.Group {
			i = t.Last(i)
		}
		return ob.Kind + ":" + t.Name(i)
	}
	if ob.Kind == "fairness" {
		return ob.Kind + ":" + ob.Expr.Module.Unit.Tree.Name(ob.Expr.ID)
	}
	return ob.Kind
}

func Check(ctx context.Context, dir string, c record.Case, f record.FrontFacts) error {
	if f.Identity != c.Identity() {
		return fmt.Errorf("wrong input identity")
	}
	m, e := loadProject(ctx, dir, c)
	if e != nil {
		if e.At.File != nil {
			line, col := e.At.Position()
			if fmt.Sprintf("%s:%s:%d:%d", e.Kind, filepath.Base(e.At.File.Path), line, col) == f.Error {
				return nil
			}
		}
		return e
	}
	if f.Error != "" {
		return fmt.Errorf("missing diagnostic %s", f.Error)
	}
	p := m.Project
	if len(p.Graph.Files) != len(c.Files)-1 {
		return fmt.Errorf("module closure size mismatch")
	}
	for name, t := range p.Graph.Files {
		if record.Digest([]byte(t.Reconstruct())) != c.Files[name+".tla"].SHA256 {
			return fmt.Errorf("round trip failed for %s", name)
		}
		var imports []string
		for _, n := range t.Nodes {
			if n.Kind == s.Extends || n.Kind == s.Instance {
				imports = append(imports, t.Text(n.Head))
			}
		}
		want := slices.Clone(c.Files[name+".tla"].Imports)
		slices.Sort(want)
		slices.Sort(imports)
		if !slices.Equal(slices.Compact(imports), want) {
			return fmt.Errorf("import mismatch for %s", name)
		}
	}
	if f.Instance != "" {
		prefix, name, _ := strings.Cut(f.Instance, "!")
		symbol := p.Root.Exports[prefix]
		if symbol == nil || symbol.Instance == nil || symbol.Instance.Module.Exports[name] == nil {
			return fmt.Errorf("missing instance %s", f.Instance)
		}
		got := map[string]string{}
		for target, value := range symbol.Instance.Bindings {
			got[target.Name] = value.Module.Unit.Tree.Name(value.ID)
		}
		if !maps.Equal(got, f.Substitutions) {
			return fmt.Errorf("substitution mismatch for %s", f.Instance)
		}
	}
	x := p.Root.Exports[f.Symbol.Name]
	if x == nil || x.Module != p.Root {
		return fmt.Errorf("missing root definition %s", f.Symbol.Name)
	}
	line, col := x.At().Position()
	if line != f.Symbol.Line || col != f.Symbol.Column || x.Arity != f.Symbol.Arity || int(x.Level) != f.Symbol.Level {
		return fmt.Errorf("declaration mismatch at %d:%d", line, col)
	}
	if len(f.ListSizes) > 0 {
		var sizes []int
		t := p.Root.Unit.Tree
		listSizes(t, t.Last(x.ID), &sizes)
		if !slices.Equal(f.ListSizes, sizes) {
			return fmt.Errorf("grouping mismatch")
		}
	}
	var behavior, checks []string
	for _, b := range m.Behavior {
		behavior = append(behavior, role(b))
	}
	for _, b := range m.Obligations {
		checks = append(checks, b.Request.Name+"="+role(b))
	}
	if !slices.Equal(f.Behavior, behavior) {
		return fmt.Errorf("different behavior %v", behavior)
	}
	if !slices.Equal(f.Obligations, checks) {
		return fmt.Errorf("different obligations")
	}
	return checkSettings(m, c.Checks, f.Settings, nil)
}

func checkSettings(m *model.Model, names, directives, surplus []string) error {
	var settings []string
	if !slices.Equal(m.Checks, names) {
		return fmt.Errorf("different checks")
	}
	ai, ci, unused := 0, 0, 0
	for _, v := range m.Settings.Entries {
		name := v.Directive + " " + v.Name
		switch v.Directive {
		case "CONSTANT":
			// TLC permits unused literal assignments. Only skip those explicitly
			// reviewed as surplus, and never skip a replacement.
			if unused < len(surplus) && surplus[unused] == v.Name && !v.Override && v.Module == "" && v.Literal != nil && !hasExport(m.Project.Root, v.Name) {
				unused++
				name += "=" + v.Value
				settings = append(settings, name)
				continue
			}
			if ai >= len(m.Assignments) {
				return fmt.Errorf("missing assignment")
			}
			a := m.Assignments[ai]
			ai++
			scope := m.Project.Root
			if v.Module != "" {
				if a.Scope == nil || module(a.Scope) != v.Module || m.Project.Modules[a.Scope.Unit] != a.Scope {
					return fmt.Errorf("wrong override scope")
				}
				scope = a.Scope
			} else if a.Scope != nil {
				return fmt.Errorf("unexpected override scope")
			}
			if a.Setting != v || !matchesExport(m, scope, v.Name, a.From) {
				return fmt.Errorf("incorrect assignment for %s", v.Name)
			}
			if v.Override && !matchesExport(m, m.Project.Root, v.Value, a.To) {
				return fmt.Errorf("wrong replacement")
			}
		case "CONSTRAINT", "ACTION_CONSTRAINT":
			if ci >= len(m.Constraints) || m.Constraints[ci].Request != v {
				return fmt.Errorf("missing constraint")
			}
			ci++
		}
		if v.Value != "" {
			sep := "="
			if v.Override {
				sep = "<-"
			}
			name += sep
			if v.Module != "" {
				name += "[" + v.Module + "]"
			}
			name += v.Value
		}
		settings = append(settings, name)
	}
	if unused != len(surplus) || ai != len(m.Assignments) || ci != len(m.Constraints) || !slices.Equal(directives, settings) {
		return fmt.Errorf("different settings")
	}
	return nil
}

func loadProject(ctx context.Context, dir string, c record.Case) (*model.Model, *source.Error) {
	l := load.Loader{Read: files.Read, Parse: parser.Parse, Standard: resolve.Standard}
	op := project.Operations{Load: l.Load, Read: files.Read, Resolve: resolve.Project, ParseConfig: config.Parse, Bind: bind.Model}
	m, err := op.Check(ctx, project.Request{Root: filepath.Join(dir, c.Root+".tla"), Config: filepath.Join(dir, c.Config), DisableDeadlock: c.DisableDeadlock})
	if err == nil && m.Deferred != nil {
		return nil, m.Deferred
	}
	return m, err
}

// Walk the configuration independently of the production selector. A
// qualified name is never a single key in the root's export table.
func hasExport(scope *r.Module, name string) bool {
	for {
		part, tail, more := strings.Cut(name, "!")
		x := scope.Exports[part]
		if !more {
			return x != nil
		}
		if x == nil || x.Instance == nil {
			return false
		}
		scope, name = x.Instance.Module, tail
	}
}

func matchesExport(m *model.Model, scope *r.Module, name string, ref r.Reference) bool {
	var parents []*r.Symbol
	for p := ref.Path; p != nil; p = p.Outer {
		parents = append(parents, p.Namespace)
	}
	for i := len(parents) - 1; i >= 0; i-- {
		part, tail, more := strings.Cut(name, "!")
		x := scope.Exports[part]
		if !more || x == nil || x != parents[i] || x.Instance == nil {
			return false
		}
		scope, name = x.Instance.Module, tail
	}
	if ref.Target == nil || ref.Target.Name != name {
		return false
	}
	if x := scope.Exports[name]; x != nil {
		return x == ref.Target
	}
	if ref.Target.Module != nil {
		return false
	}
	if scope.LocalStandard[name] == ref.Target {
		return true
	}
	if scope == m.Project.Root && ref.Path == nil {
		for _, mod := range m.Project.Modules {
			if mod.Exports[name] == ref.Target {
				return true
			}
		}
	}
	return false
}
