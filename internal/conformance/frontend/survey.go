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
}

func module(m *r.Module) string { return m.Unit.Tree.Name(m.Unit.Root) }
func location(e r.Expr) string {
	l, c := e.Module.Unit.Tree.At(e.ID).Position()
	return fmt.Sprintf("%s:%d:%d", module(e.Module), l, c)
}
func symbol(x *r.Symbol) string {
	if x == nil || x.Module == nil {
		return "?"
	}
	return module(x.Module) + "." + x.Name
}

func bindingFacts(m *model.Model) []string {
	var facts []string
	for _, a := range m.Assignments {
		target := symbol(a.Target)
		if a.Replacement != nil {
			target += "<-" + symbol(a.Replacement)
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
			t := e.Module.Unit.Tree
			if strings.HasSuffix(ob.Kind, "fairness") {
				i := e.ID
				for t.Nodes[i].Kind == s.Quantifier || t.Nodes[i].Kind == s.Group {
					if t.Nodes[i].Kind == s.Quantifier {
						item += " domain=" + location(r.Expr{Module: e.Module, ID: t.First(i)})
					}
					i = t.Last(i)
				}
				for j := t.First(i); j != 0; j = t.Next(j) {
					item += " " + symbol(e.Module.Refs[j].Target)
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
	return facts
}

// CheckSurvey inspects the loaded project, including configurations that
// inherit every definition. No reduction or constraint is reviewed yet.
func CheckSurvey(ctx context.Context, dir string, c record.Case, w SurveyFacts) error {
	m, e := loadProject(ctx, dir, c)
	if e != nil {
		return e
	}
	if m.ConstantsOnly || m.View != nil || m.Alias != nil || m.Symmetry != nil || len(m.Constraints) != 0 || m.Deadlock != slices.Contains(c.Checks, "deadlock") {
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
	return checkSettings(m, c.Checks, w.Settings)
}
