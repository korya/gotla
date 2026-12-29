package frontend

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/model"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

// SurveyFacts uses source coordinates within hash-pinned files. Unlike a
// declaration name these distinguish inherited and instantiated expressions.
type SurveyFacts struct {
	Standard, Settings, Bindings []string
	Surplus                      []string `json:",omitempty"`
	ConstantsOnly                bool     `json:",omitempty"`
	View                         string   `json:",omitempty"`
	Symmetry                     string   `json:",omitempty"`
}

func module(m *r.Module) string { return m.Unit.Tree.Name(m.Unit.Root) }
func location(e r.Expr) string {
	l, c := e.Module.Unit.Tree.At(e.ID).Position()
	return fmt.Sprintf("%s:%d:%d", module(e.Module), l, c)
}
func symbol(x *r.Symbol) string {
	if x.Module == nil {
		return "builtin." + x.Name
	}
	return module(x.Module) + "." + x.Name
}

func configured(ref r.Reference) string {
	name := symbol(ref.Target)
	for path := ref.Path; path != nil; path = path.Outer {
		name = symbol(path.Namespace) + "!" + name
	}
	return name
}

func bindingFacts(m *model.Model) []string {
	var facts []string
	for _, a := range m.Assignments {
		target := configured(a.From)
		if a.To.Target != nil {
			target += "<-" + configured(a.To)
		}
		facts = append(facts, target)
	}
	for _, a := range m.Assumptions {
		facts = append(facts, "assume "+location(a))
	}
	for _, obs := range [][]model.Obligation{m.Behavior, m.Obligations} {
		for _, ob := range obs {
			e := ob.Expr
			item := ob.Request.Name + " " + role(ob) + " " + location(e)
			if strings.HasSuffix(ob.Kind, "fairness") {
				// A quantified body can contain several clauses of different
				// strengths. Keep its complete domain, subscripts and actions.
				t := e.Module.Unit.Tree
				node := t.Nodes[e.ID]
				if node.Kind == s.Fair && e.Module.Refs[node.Child].Target != nil && e.Module.Refs[t.Last(e.ID)].Target != nil {
					for j := node.Child; j != 0; j = t.Next(j) {
						item += " " + symbol(e.Module.Refs[j].Target)
					}
				} else {
					var expr strings.Builder
					for j := node.First; j < node.End; j++ {
						expr.WriteString(t.Text(j))
					}
					item = ob.Request.Name + " " + ob.Kind + " " + location(e) + " " + expr.String()
				}
			}
			for env := e.Env; env != nil; env = env.Parent {
				var subs []string
				for target, x := range env.Bindings {
					subs = append(subs, symbol(target)+"="+location(x))
				}
				slices.Sort(subs)
				item += " [" + strings.Join(subs, ",") + "]"
			}
			facts = append(facts, item)
		}
	}
	for _, ob := range m.Constraints {
		facts = append(facts, ob.Request.Name+" constraint "+location(ob.Expr))
	}
	return facts
}

// CheckSurvey inspects the loaded project, including configurations that
// inherit every definition. Only reviewed reductions and constraints can pass.
func CheckSurvey(ctx context.Context, dir string, c record.Case, w SurveyFacts) error {
	m, e := loadProject(ctx, dir, c)
	if e != nil {
		return e
	}
	var view, symmetry string
	if m.View != nil {
		view = location(*m.View)
	}
	if m.Symmetry != nil {
		symmetry = location(*m.Symmetry)
	}
	if m.ConstantsOnly != w.ConstantsOnly || view != w.View || m.Alias != nil || symmetry != w.Symmetry || m.Deadlock != slices.Contains(c.Checks, "deadlock") {
		return fmt.Errorf("model policy mismatch")
	}
	g := m.Project.Graph
	if len(g.Files) != len(c.Files)-1 {
		return fmt.Errorf("source closure mismatch")
	}
	for name, t := range g.Files {
		if record.Digest([]byte(t.Reconstruct())) != c.Files[name+".tla"].SHA256 {
			return fmt.Errorf("source mismatch for %s", name)
		}
	}
	if !slices.Equal(slices.Sorted(maps.Keys(g.Standard)), w.Standard) {
		return fmt.Errorf("standard modules differ")
	}
	if !slices.Equal(bindingFacts(m), w.Bindings) {
		return fmt.Errorf("binding mismatch")
	}
	return checkSettings(m, c.Checks, w.Settings, w.Surplus)
}
