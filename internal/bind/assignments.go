package bind

import (
	"context"
	"strings"

	"github.com/korya/gotla/internal/model"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

// Qualified settings select the same declaration under a specific instance.
// Keep that environment when handing the expression to later stages.
func find(m *r.Module, n string) r.Reference {
	var ref r.Reference
	for {
		name, tail, more := strings.Cut(n, "!")
		x := m.Exports[name]
		if x == nil {
			return r.Reference{}
		}
		ref.Env = r.Compose(x.Context, ref.Env)
		if !more {
			ref.Target = x
			return ref
		}
		if x.Instance == nil {
			return r.Reference{}
		}
		ref.Path = ref.Path.Qualify(x, 0)
		ref.Env = r.Compose(x.Instance, ref.Env)
		m = x.Instance.Module
		n = tail
	}
}

func replacement(index *model.Overrides, ref r.Reference) r.Reference {
	for {
		a := index.Lookup(ref)
		if a == nil || a.To.Target == nil {
			return ref
		}
		ref = a.To
	}
}

// TLC permits a configured action to implement an operator constant.
// The compiler checks the body in the calling context, including primes.
func compatibleLevel(x, y *r.Symbol) bool {
	return y.Level <= x.Level || x.Kind == s.Constant && x.Arity > 0 && y.Level == r.Action
}

// Parent parameters precede the terminal operator's own parameters.
// Symbols without explicit signatures take ordinary value arguments.
func compatibleSignature(ref r.Reference, y *r.Symbol) bool {
	if ref.Path.Arguments()+ref.Target.Arity != y.Arity {
		return false
	}
	matches := func(x *r.Symbol, at int) bool {
		for i := 0; i < x.Arity; i++ {
			var from, to int
			if i < len(x.Parameters) {
				from = x.Parameters[i]
			}
			if at+i < len(y.Parameters) {
				to = y.Parameters[at+i]
			}
			if from != to {
				return false
			}
		}
		return true
	}
	for p := ref.Path; p != nil; p = p.Outer {
		if !matches(p.Namespace, p.Outer.Arguments()) {
			return false
		}
	}
	return matches(ref.Target, ref.Path.Arguments())
}

// Bind constants in file order, before selecting any behavior or property.
func bindAssignments(ctx context.Context, m *model.Model) *source.Error {
	p := m.Project
	var roots map[*r.Symbol]bool
	seen := map[[2]string]bool{}
	for _, e := range m.Settings.Entries {
		if ctx.Err() != nil {
			return e.At.Error("cancelled", "binding cancelled")
		}
		if e.Directive != "CONSTANT" {
			continue
		}
		key := [2]string{e.Module, e.Name}
		if seen[key] {
			return problem(e, "duplicate CONSTANT")
		}
		seen[key] = true
		mod := p.Root
		if e.Module != "" {
			mod = nil
			for u, other := range p.Modules {
				if u.Tree.Name(u.Root) == e.Module {
					if mod != nil {
						return problem(e, "ambiguous module "+e.Module)
					}
					mod = other
				}
			}
			if mod == nil {
				return problem(e, "unknown module "+e.Module)
			}
		}
		ref := find(mod, e.Name)
		x := ref.Target
		if x == nil && e.Module != "" {
			x = mod.LocalStandard[e.Name]
		}
		if x == nil && e.Module == "" {
			// Standard operators may only be imported inside an INSTANCE.
			// They share one symbol across the resolved project.
			for _, imported := range p.Modules {
				if op := imported.Exports[e.Name]; op != nil && op.Module == nil {
					x = op
					break
				}
			}
			if x == nil && e.Literal != nil {
				// TLC ignores surplus literal assignments. Overrides must bind.
				continue
			}
		}
		if x == nil {
			return problem(e, "unknown operator")
		}
		if x.Kind != s.Constant && x.Kind != s.Definition && x.Kind != s.Function {
			return problem(e, "invalid constant target")
		}
		ref.Target = x
		a := model.Assignment{Setting: e, From: ref}
		if e.Module != "" {
			a.Scope = mod
		}
		if e.Override {
			a.To = find(p.Root, e.Value)
			y := a.To.Target
			if y == nil || y.Instance != nil || !compatibleSignature(ref, y) || a.To.Path.Arguments() != 0 || !compatibleLevel(x, y) {
				return e.ValueAt.Error("config-error", "incompatible replacement %s", e.Value)
			}
		} else if x.Level != r.Constant || x.Arity != 0 && (x.Kind != s.Definition || x.Module == nil || ref.Path == nil && e.Module == "") {
			if roots == nil {
				roots = predicateRoots(m)
			}
			if !roots[x] || ref.Path != nil || a.Scope != nil || e.Literal == nil || (e.Literal.Text != "TRUE" && e.Literal.Text != "FALSE") {
				return problem(e, "expected constant target")
			}
			// Keep a parameterized root in the index for validation. Its
			// request will defer execution until we support that signature.
		}

		m.Assignments = append(m.Assignments, a)
	}
	idx, err := model.Index(m.Assignments)
	if err != nil {
		return err
	}
	m.Overrides = idx
	return checkChains(ctx, m)
}

// Follow edges by assignment identity. Siblings can share a declaration
// without being the same vertex. A literal terminates a chain.
func checkChains(ctx context.Context, m *model.Model) *source.Error {
	visited := map[*model.Assignment]*model.Assignment{}
	for i := range m.Assignments {
		start := &m.Assignments[i]
		for a := start; a != nil && a.To.Target != nil; a = m.Overrides.Lookup(a.To) {
			if ctx.Err() != nil {
				return a.Setting.At.Error("cancelled", "binding cancelled")
			}
			if a != start && a.Scope == nil && a.From.Path == nil && start.From.Path != nil {
				return problem(start.Setting, "chained override of "+start.Setting.Value)
			}
			if visited[a] == start {
				return problem(a.Setting, "cyclic override")
			}
			if visited[a] != nil {
				break
			}
			visited[a] = start
		}
	}
	return nil
}
