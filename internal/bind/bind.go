// Package bind binds one configuration without mutating the resolved project.
package bind

import (
	"context"

	"github.com/korya/gotla/internal/model"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func problem(e settings.Entry, msg string) *source.Error {
	err := e.At.Error("config-error", "%s: %s", msg, e.Name)
	err.Property = e.Name
	return err
}

func Model(ctx context.Context, p *r.Project, c *settings.Config, disableDeadlock bool) (*model.Model, *source.Error) {
	m := &model.Model{Project: p, Settings: c, Deadlock: true, Assumptions: p.Root.Assumptions}
	seen := map[string]bool{}
	var unsupported *source.Error
	if err := bindAssignments(ctx, m); err != nil {
		if err.Kind != "unsupported" {
			return nil, err
		}
		m.Deferred = err
	}
	for _, e := range c.Entries {
		if e.Directive == "CONSTANT" {
			continue
		}
		if ctx.Err() != nil {
			return nil, e.At.Error("cancelled", "binding cancelled")
		}
		key := e.Directive
		switch key {
		case "INVARIANT", "PROPERTY", "POSTCONDITION":
			m.Checks = append(m.Checks, e.Name)
			key = "check:" + e.Name
		case "CONSTRAINT", "ACTION_CONSTRAINT":
			key += ":" + e.Name
		}
		if seen[key] {
			return nil, problem(e, "duplicate "+e.Directive)
		}
		seen[key] = true
		if e.Directive == "CHECK_DEADLOCK" {
			m.Deadlock = e.Name == "TRUE"
			continue
		}
		if m.Deferred != nil && m.Overrides == nil {
			continue
		}
		ref := find(p.Root, e.Name)
		if ref.Target == nil {
			return nil, problem(e, "unknown operator")
		}
		if ref.Path.Arguments() != 0 {
			return nil, problem(e, "missing instance arguments")
		}
		if predicateDirective(e.Directive) {
			if err := bindPredicate(m, e, ref); err != nil {
				if err.Kind != "unsupported" {
					return nil, err
				}
				if unsupported == nil {
					unsupported = err
				}
			}
			continue
		}
		ref = replacement(m.Overrides, ref)
		x := ref.Target
		if a := m.Overrides.Lookup(ref); a != nil && a.Setting.Literal != nil && (x.Level != r.Constant || x.Arity != 0) {
			return nil, problem(e, "expected an operator")
		}
		if x.Arity != 0 || x.Module == nil || x.Instance != nil || x.Kind != s.Definition {
			return nil, problem(e, "expected a parameterless definition")
		}
		t := x.Module.Unit.Tree
		expr := r.Expr{Module: x.Module, ID: t.Last(x.ID), Env: ref.Env}
		ob := model.Obligation{Request: e, Expr: expr, Kind: e.Directive}
		switch e.Directive {
		case "POSTCONDITION":
			if x.Level != r.Constant {
				return nil, problem(e, "postcondition cannot reference state variables")
			}
			m.Postconditions = append(m.Postconditions, ob)
		case "ALIAS":
			if x.Level > r.Action {
				return nil, problem(e, "alias must be a state or action expression")
			}
			m.Alias = &expr
		case "VIEW":
			if x.Level > r.State {
				return nil, problem(e, "view must be a state expression")
			}
			m.View = &expr
		case "SYMMETRY":
			if x.Level != r.Constant {
				return nil, problem(e, "symmetry must be constant")
			}
			m.Symmetry = &expr
		case "INIT", "NEXT":
			if seen["SPECIFICATION"] {
				return nil, problem(e, "cannot combine INIT or NEXT with SPECIFICATION")
			}
			if x.Level > r.Action || e.Directive == "INIT" && x.Level > r.State {
				return nil, problem(e, "invalid behavior level")
			}
			if e.Directive == "INIT" {
				ob.Kind = "initial"
			} else {
				ob.Kind = "next"
			}
			m.Behavior = append(m.Behavior, ob)
		case "SPECIFICATION":
			if seen["INIT"] || seen["NEXT"] {
				return nil, problem(e, "cannot combine SPECIFICATION with INIT or NEXT")
			}
			if err := split(m, &m.Behavior, expr, e, true, 0); err != nil {
				return nil, err
			}
		}
	}
	if !seen["SPECIFICATION"] && (!seen["INIT"] || !seen["NEXT"]) {
		if seen["INIT"] || seen["NEXT"] || hasVariables(p.Root) {
			return nil, c.File.At(0, 0).Error("config-error", "expected SPECIFICATION or INIT and NEXT")
		}
		m.Deadlock = false
		m.ConstantsOnly = true
	}
	if seen["SPECIFICATION"] && m.Deferred == nil {
		init, next := false, false
		for _, b := range m.Behavior {
			init = init || b.Kind == "initial"
			next = next || b.Kind == "next"
		}
		if !init || !next {
			return nil, c.File.At(0, 0).Error("unsupported", "unsupported specification shape")
		}
	}
	for _, x := range p.Root.Exports {
		if x.Kind == s.Constant && m.Deferred == nil && m.Overrides.Lookup(r.Reference{Target: x}) == nil {
			return nil, x.At().Error("config-error", "missing assignment for %s", x.Name)
		}
	}
	if !m.ConstantsOnly && m.Deferred == nil {
		if err := inspectPredicates(ctx, m); err != nil {
			if err.Kind != "unsupported" {
				return nil, err
			}
			if unsupported == nil {
				unsupported = err
			}
		}
	}
	if m.Deferred == nil {
		m.Deferred = unsupported
	}
	if disableDeadlock {
		m.Deadlock = false
	}
	if m.Deadlock {
		name := "deadlock"
		if seen["check:deadlock"] {
			name = "@deadlock"
		}
		m.Checks = append(m.Checks, name)
	}
	return m, nil
}

func hasVariables(m *r.Module) bool {
	for _, x := range m.Exports {
		if x.Kind == s.Variable {
			return true
		}
	}
	return false
}

// Preserve the whole expression. Lowering needs the original bound symbols
// and the instance environment for both tests of the fair action.
func quantifiedFairness(t *s.Tree, i s.ID) bool {
	for t.Nodes[i].Kind == s.Quantifier && t.Name(i) == `\A` {
		i = t.Last(i)
		for t.Nodes[i].Kind == s.Group {
			i = t.First(i)
		}
	}
	return fairnessBody(t, i)
}

func fairnessBody(t *s.Tree, i s.ID) bool {
	switch t.Nodes[i].Kind {
	case s.Group:
		return fairnessBody(t, t.First(i))
	case s.List, s.Binary:
		if t.Name(i) == "=>" {
			rhs := t.Last(i)
			for t.Nodes[rhs].Kind == s.Group {
				rhs = t.First(rhs)
			}
			return t.Nodes[rhs].Kind == s.Fair
		}
		if t.Name(i) != `/\` {
			return false
		}
		for j := t.First(i); j != 0; j = t.Next(j) {
			if !fairnessBody(t, j) {
				return false
			}
		}
		return true
	default:
		return t.Nodes[i].Kind == s.Fair
	}
}

// A bounded universal prefix distributes over the eventual restriction
// because its domain is finite. The restriction itself applies to edges.
func suffixAction(t *s.Tree, i s.ID) bool {
	for {
		switch {
		case t.Nodes[i].Kind == s.Group:
			i = t.First(i)
		case t.Nodes[i].Kind == s.Quantifier && t.Name(i) == `\A`:
			i = t.Last(i)
		default:
			for _, op := range []string{"<>", "[]"} {
				if t.Nodes[i].Kind != s.Unary || t.Name(i) != op {
					return false
				}
				i = t.First(i)
				for t.Nodes[i].Kind == s.Group {
					i = t.First(i)
				}
			}
			return t.Nodes[i].Kind == s.Action && t.Name(i) == "["
		}
	}
}

func split(m *model.Model, out *[]model.Obligation, x r.Expr, e settings.Entry, behavior bool, depth int) *source.Error {
	if depth >= 256 || len(*out) > 65535 {
		return e.At.Error("unsupported", "specification expansion limit")
	}
	t := x.Module.Unit.Tree
	i := x.ID
	n := t.Nodes[i]
	a := t.First(i)
	name := t.Name(i)
	if n.Kind == s.Group {
		x.ID = a
		return split(m, out, x, e, behavior, depth+1)
	}
	if (n.Kind == s.Ref || n.Kind == s.Qualified) && x.Module.Levels[i] == r.Temporal {
		ref := x.Module.Refs[i]
		ref.Env = r.Compose(ref.Env, x.Env)
		if a := m.Overrides.Lookup(ref); a != nil {
			needsArguments := ref.Path.Arguments() != 0
			ref = replacement(m.Overrides, ref)
			if needsArguments || m.Overrides.Lookup(ref) != nil {
				if m.Deferred == nil {
					m.Deferred = e.At.Error("unsupported", "unsupported:temporal override body")
					m.Deferred.Property = e.Name
				}
				return nil
			}
		}
		v := ref.Target
		if v != nil && v.Kind == s.Definition && v.Module != nil {
			y := r.Expr{Module: v.Module, ID: v.Module.Unit.Tree.Last(v.ID), Env: ref.Env}
			return split(m, out, y, e, behavior, depth+1)
		}
	}
	if (n.Kind == s.Binary || n.Kind == s.List) && name == "/\\" && x.Module.Levels[i] == r.Temporal {
		for j := a; j != 0; j = t.Next(j) {
			y := x
			y.ID = j
			if err := split(m, out, y, e, behavior, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	kind := "temporal"
	switch {
	case x.Module.Levels[i] <= r.State:
		kind = "initial"
	case n.Kind == s.Quantifier && quantifiedFairness(t, i):
		kind = "quantified fairness"
	case n.Kind == s.Fair:
		kind = "fairness"
	case n.Kind == s.Unary && name == "[]" && t.Nodes[a].Kind == s.Action && t.Name(a) == "[":
		if behavior {
			kind = "next"
		} else {
			kind = "action"
		}
	case behavior && suffixAction(t, i):
		kind = "suffix action"
	case behavior:
		if n.Kind == s.Quantifier {
			body := t.Last(i)
			for t.Nodes[body].Kind == s.Group {
				body = t.First(body)
			}
			if t.Nodes[body].Kind == s.Fair {
				return e.At.Error("unsupported", "unsupported temporal component in %s: quantified fairness (%s %s)", e.Name, name, t.Name(body))
			}
			return e.At.Error("unsupported", "unsupported temporal component in %s: quantified formula (%s)", e.Name, name)
		}
		return e.At.Error("unsupported", "unsupported temporal component in %s", e.Name)
	case n.Kind == s.Unary && name == "[]" && x.Module.Levels[a] <= r.State:
		kind = "invariant"
	case x.Module.Levels[i] == r.Action:
		return e.At.Error("unsupported", "unboxed action property %s", e.Name)
	}
	*out = append(*out, model.Obligation{Kind: kind, Expr: x, Request: e})
	return nil
}
