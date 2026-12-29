package bind

import (
	"context"

	"github.com/korya/gotla/internal/model"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func predicateDirective(name string) bool {
	switch name {
	case "CONSTRAINT", "ACTION_CONSTRAINT", "INVARIANT", "PROPERTY":
		return true
	}
	return false
}

// Index the exceptional targets once, only if a literal would ordinarily
// fail level or arity validation. Qualified uses have their own rules.
func predicateRoots(m *model.Model) map[*r.Symbol]bool {
	roots := make(map[*r.Symbol]bool)
	for _, e := range m.Settings.Entries {
		if !predicateDirective(e.Directive) {
			continue
		}
		x := m.Project.Root.Exports[e.Name]
		if x != nil && x.Kind == s.Definition && x.Module != nil && x.Instance == nil {
			roots[x] = true
		}
	}
	return roots
}

// A literal assignment replaces the definition itself. Opening its original
// body here would bypass the lookup used for references inside expressions.
func bindPredicate(m *model.Model, e settings.Entry, ref r.Reference) *source.Error {
	ob := model.Obligation{Request: e, Kind: e.Directive}
	a := m.Overrides.Lookup(ref)
	if a != nil && a.To.Target != nil {
		ob.Origin = model.Replaced
		if next := m.Overrides.Lookup(a.To); next != nil && next.To.Target != nil && ref.Path == nil && a.Scope == nil {
			return problem(e, "chained operator replacement")
		}
		ref = replacement(m.Overrides, ref)
		a = m.Overrides.Lookup(ref)
	}
	x := ref.Target
	if x.Module == nil || x.Instance != nil {
		return problem(e, "expected a parameterless definition")
	}
	ob.Expr = r.Expr{Module: x.Module, ID: x.ID, Env: ref.Env}
	level := x.Level
	if a != nil && a.Setting.Literal != nil {
		if err := checkLiteral(e, a.Setting); err != nil {
			return err
		}
		if x.Arity != 0 {
			err := e.At.Error("unsupported", "unsupported:literal assignment to parameterized predicate %s", e.Name)
			err.Property = e.Name
			return err
		}
		ob.Origin = model.Satisfied
		level = r.Constant
	} else {
		if x.Arity != 0 || x.Kind != s.Definition {
			return problem(e, "expected a parameterless definition")
		}
		ob.Expr.ID = x.Module.Unit.Tree.Last(x.ID)
	}
	switch e.Directive {
	case "CONSTRAINT", "ACTION_CONSTRAINT":
		if level > r.Action || e.Directive == "CONSTRAINT" && level > r.State {
			return problem(e, "invalid constraint level")
		}
		m.Constraints = append(m.Constraints, ob)
	case "INVARIANT":
		if level > r.State {
			return problem(e, "invalid invariant level")
		}
		ob.Kind = "invariant"
		m.Obligations = append(m.Obligations, ob)
	case "PROPERTY":
		if ob.Origin == model.Satisfied {
			ob.Kind = "initial"
			m.Obligations = append(m.Obligations, ob)
			return nil
		}
		first := len(m.Obligations)
		if err := split(m, &m.Obligations, ob.Expr, e, false, 0); err != nil {
			return err
		}
		for i := first; i < len(m.Obligations); i++ {
			m.Obligations[i].Origin = ob.Origin
		}
	}
	return nil
}

func checkLiteral(request, assignment settings.Entry) *source.Error {
	if assignment.Literal.Text == "TRUE" {
		return nil
	}
	err := assignment.ValueAt.Error("config-error", "%s %s requires TRUE or a predicate", request.Directive, request.Name)
	err.Property = request.Name
	return err
}

// TLC inspects aliases and top-level property conjuncts before checking
// initial states. Do not evaluate expressions here. For example, a replaced
// property whose body is 1 = 2 fails at the initial state, while FALSE is
// rejected during configuration.
type predicateInspector struct {
	ctx       context.Context
	index     *model.Overrides
	remaining int
	seen      map[r.Expr]bool
}

func inspectPredicates(ctx context.Context, m *model.Model) *source.Error {
	v := predicateInspector{ctx: ctx, index: m.Overrides, remaining: 1 << 18}
	for _, ob := range m.Constraints {
		if ob.Origin == model.Original {
			if err := v.visit(ob.Request, ob.Expr, 0); err != nil {
				return err
			}
		}
	}
	// Constraints do not inspect conjunctions. An expression already seen
	// as a filter may still expose an invalid conjunct as a property.
	v.seen = nil
	for _, ob := range m.Obligations {
		if ob.Kind == "initial" && ob.Origin != model.Satisfied {
			if err := v.visit(ob.Request, ob.Expr, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *predicateInspector) visit(e settings.Entry, x r.Expr, depth int) *source.Error {
	if v.ctx.Err() != nil {
		return e.At.Error("cancelled", "binding cancelled")
	}
	t, i := x.Module.Unit.Tree, x.ID
	ref := x.Module.Refs[i]
	v.remaining--
	if ref.Path != nil {
		v.remaining -= ref.Path.Depth
	}
	if depth >= 256 || v.remaining < 0 {
		err := e.At.Error("unsupported", "unsupported:predicate inspection limit")
		err.Property = e.Name
		return err
	}
	switch t.Nodes[i].Kind {
	case s.Literal:
		if t.Name(i) == "FALSE" {
			return problem(e, "trivially false predicate")
		}
	case s.Group:
		x.ID = t.First(i)
		return v.visit(e, x, depth+1)
	case s.Binary, s.List:
		if e.Directive == "PROPERTY" && t.Name(i) == "/\\" {
			for j := t.First(i); j != 0; j = t.Next(j) {
				x.ID = j
				if err := v.visit(e, x, depth+1); err != nil {
					return err
				}
			}
		}
	case s.Ref, s.Qualified:
		// Leave substitutions and operator arguments to the compiler.
		if x.Env != nil || ref.Target == nil || ref.Path.Arguments() != 0 || ref.Target.Arity != 0 {
			return nil
		}
		// One operator replacement may end in a literal. Longer chains
		// are outside this inspection and stay with the normal resolver.
		if a := v.index.Lookup(ref); a != nil && a.To.Target != nil {
			ref = a.To
		}
		if a := v.index.Lookup(ref); a != nil {
			if a.Setting.Literal != nil {
				return checkLiteral(e, a.Setting)
			}
			return nil
		}
		target := ref.Target
		if ref.Env != nil || target.Module == nil || target.Kind != s.Definition || target.Instance != nil {
			return nil
		}
		body := r.Expr{Module: target.Module, ID: target.Module.Unit.Tree.Last(target.ID)}
		if v.seen[body] {
			return nil
		}
		if v.seen == nil {
			v.seen = make(map[r.Expr]bool)
		}
		v.seen[body] = true
		return v.visit(e, body, depth+1)
	}
	return nil
}
