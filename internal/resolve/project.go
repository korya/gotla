// Package resolve validates module graphs, declarations and expressions in memory.
package resolve

import (
	"context"
	"strings"

	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

type scope struct {
	outer *scope
	names map[string]*r.Symbol
}

func (q *scope) child() *scope { return &scope{q, map[string]*r.Symbol{}} }

func (q *scope) get(name string) *r.Symbol {
	for ; q != nil; q = q.outer {
		if x := q.names[name]; x != nil {
			return x
		}
	}
	return nil
}

func (q *scope) add(x *r.Symbol, at source.Span) {
	if old := q.get(x.Name); old != nil && old != x {
		if old.Module == nil && x.Module == nil {
			return
		}
		e := at.Error("semantic-error", "conflicting declaration of %s", x.Name)
		first := old.At()
		e.Related = &first
		panic(e)
	}
	q.names[x.Name] = x
}

type graph struct {
	ctx      context.Context
	project  *r.Project
	path     []string
	builtins map[string]*r.Symbol
	inputs   map[*r.Symbol][]operatorInput
}

type walker struct {
	*graph
	*s.Tree
	mod      *r.Module
	depth    int
	update   int
	pending  map[*r.Symbol][]s.ID
	revision int
}

func Project(ctx context.Context, g *s.Graph) (project *r.Project, err *source.Error) {
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			err, ok = v.(*source.Error)
			if !ok {
				panic(v)
			}
			project = nil
		}
	}()
	project = &r.Project{Graph: g, Modules: map[*s.Unit]*r.Module{}}
	w := graph{ctx: ctx, project: project, builtins: map[string]*r.Symbol{}}
	project.Root = w.module(g.Root, nil, g.Root.Tree.At(g.Root.Root))
	return
}

func (g *graph) module(u *s.Unit, outer *scope, at source.Span) *r.Module {
	name := u.Tree.Name(u.Root)
	if m, seen := g.project.Modules[u]; seen {
		if m == nil {
			panic(at.Error("semantic-error", "import cycle %s -> %s", strings.Join(g.path, " -> "), name))
		}
		return m
	}
	g.project.Modules[u] = nil
	g.path = append(g.path, name)
	m := &r.Module{Unit: u, Exports: map[string]*r.Symbol{}, Refs: map[s.ID]r.Reference{}, Levels: make([]r.Level, len(u.Tree.Nodes))}
	w := walker{graph: g, Tree: u.Tree, mod: m}
	q := outer.child()
	for i := w.First(u.Root); i != 0; i = w.Next(i) {
		if g.ctx.Err() != nil {
			panic(w.At(i).Error("cancelled", "resolution cancelled"))
		}
		local := w.Nodes[i].Kind == s.Local
		k := i
		if local {
			k = w.First(i)
		}
		n := w.Name(k)
		switch w.Nodes[k].Kind {
		case s.Module:
			g.module(u.Nested[n], q, w.At(k))
		case s.Extends:
			if other := u.Imports[k]; other != nil {
				imported := g.module(other, nil, w.At(k))
				for _, x := range imported.Exports {
					q.add(x, w.At(k))
					m.Exports[x.Name] = x
				}
				m.Assumptions = append(m.Assumptions, imported.Assumptions...)
			} else {
				builtins := map[string]*r.Symbol{}
				standard(n, builtins)
				// Config overrides bind by symbol identity. Imports through
				// different modules must refer to the same standard operator.
				for name, x := range builtins {
					if existing := g.builtins[name]; existing != nil {
						x = existing
					} else {
						g.builtins[name] = x
					}
					q.add(x, w.At(k))
					m.Exports[x.Name] = x
				}
			}
		case s.Instance:
			if local && u.Imports[k] == nil && Standard(n) && w.First(k) == 0 {
				// A LOCAL INSTANCE has its own operator identities. A
				// module-scoped override must not change other imports.
				builtins := map[string]*r.Symbol{}
				standard(n, builtins)
				if m.LocalStandard == nil {
					m.LocalStandard = map[string]*r.Symbol{}
				}
				for name, x := range builtins {
					q.add(x, w.At(k))
					m.LocalStandard[name] = q.get(name)
				}
				continue
			}
			env := w.instance(q, k)
			for name, x := range env.Module.Exports {
				if x.Kind == s.Variable || x.Kind == s.Constant {
					continue
				}
				// Standard operators have no instance parameters. Reuse their
				// identity so imported overrides still reach every use.
				if x.Module == nil {
					q.add(x, w.At(k))
					if !local {
						m.Exports[name] = x
					}
					continue
				}
				// A local import without substitutions can reuse the original
				// symbol, even when EXTENDS brought it in by another path.
				if local && len(env.Bindings) == 0 {
					q.add(x, w.At(k))
					continue
				}
				copy := *x
				copy.Imported = x
				copy.Substituted = len(env.Bindings) != 0
				// A re-exported definition can already carry substitutions.
				copy.Context = r.Compose(x.Context, env)
				q.add(&copy, w.At(k))
				if !local {
					m.Exports[name] = &copy
				}
			}
		default:
			x := w.declare(q, k)
			if x != nil && !local {
				m.Exports[n] = x
			}
		}
	}
	for _, x := range q.names {
		if x.Kind == s.Recursive {
			w.fail(x.ID, "missing definition for %s", x.Name)
		}
	}
	g.path = g.path[:len(g.path)-1]
	g.project.Modules[u] = m
	return m
}

func (w *walker) fail(i s.ID, format string, args ...any) {
	panic(w.At(i).Error("semantic-error", format, args...))
}

func (w *walker) symbol(i s.ID) *r.Symbol {
	return &r.Symbol{Name: w.Name(i), Kind: w.Nodes[i].Kind, Module: w.mod, ID: i}
}

func (w *walker) param(i s.ID) *r.Symbol {
	x := w.symbol(i)
	x.MaxLevel = r.Temporal
	n := w.Nodes[i]
	if n.Head != n.First {
		x.Arity = 2
	} else if n.End > n.First+1 {
		x.Arity = int(n.End-n.First-2) / 2
	}
	return x
}

func (w *walker) declare(q *scope, i s.ID) *r.Symbol {
	x := w.symbol(i)
	switch x.Kind {
	case s.Variable:
		x.Level = r.State
	case s.Constant, s.Recursive:
		x = w.param(i)
		if x.Kind == s.Recursive {
			w.recursiveSignature(x)
		}
	case s.Assume, s.Theorem:
		body := w.First(i)
		// The statement and its NEW declarations are available in the proof.
		proofScope := q.child()
		if w.Nodes[body].Kind == s.Sequent {
			x.Level = w.sequent(proofScope, body)
			w.mod.Levels[body] = x.Level
		} else {
			x.Level = w.visit(q, body)
		}
		if proof := w.Next(body); proof != 0 {
			if w.Nodes[i].First != w.Nodes[i].Head {
				proofScope.add(x, w.At(i))
			}
			w.visit(proofScope, proof)
		}
		if x.Kind == s.Assume {
			if x.Level != r.Constant {
				panic(w.Span(w.Nodes[i].First).Error("semantic-error", "ASSUME requires a constant expression"))
			}
			w.mod.Assumptions = append(w.mod.Assumptions, r.Expr{Module: w.mod, ID: body})
		}
		if w.Nodes[i].First == w.Nodes[i].Head {
			return nil
		}
	case s.Definition, s.Function:
		inner := q.child()
		last := w.Last(i)
		for arg := w.First(i); arg != last; arg = w.Next(arg) {
			if w.Nodes[arg].Kind == s.Bound {
				x.Level = max(x.Level, w.bound(q, inner, arg))
				continue
			}
			p := w.param(arg)
			inner.add(p, w.At(arg))
			x.Parameters = append(x.Parameters, p.Arity)
			x.Formals = append(x.Formals, p)
			x.Arity++
		}
		rec := q.names[x.Name]
		if rec != nil && rec.Kind == s.Recursive {
			if rec.Arity != x.Arity {
				w.fail(i, "inconsistent recursive declaration %s", x.Name)
			}
			rec.Parameters = x.Parameters
		}
		if x.Kind == s.Function {
			inner.add(x, w.At(i))
		}
		if w.Nodes[last].Kind == s.Instance {
			x.Instance = w.instance(inner, last)
		} else {
			x.Level = max(x.Level, w.visit(inner, last))
		}
		if rec != nil && rec.Kind == s.Recursive {
			x.Recursive = true
			*rec = *x
			w.finishRecursive(rec)
			x = rec
		}
	default:
		w.fail(i, "unexpected declaration %s", x.Name)
	}
	q.add(x, w.At(i))
	w.mod.Levels[i] = x.Level
	return x
}

func (w *walker) instance(q *scope, i s.ID) *r.Instance {
	target := w.mod.Unit.Imports[i]
	if target == nil {
		panic(w.At(i).Error("unsupported", "standard module instance %s", w.Name(i)))
	}
	m := w.module(target, nil, w.At(i))
	inst := &r.Instance{Module: m, Bindings: map[*r.Symbol]r.Expr{}}
	for j := w.First(i); j != 0; j = w.Next(j) {
		n := w.Name(j)
		x := m.Exports[n]
		if x == nil || x.Kind != s.Variable && x.Kind != s.Constant {
			w.fail(j, "unknown substitution target %s", n)
		}
		if _, dup := inst.Bindings[x]; dup {
			w.fail(j, "duplicate substitution for %s", n)
		}
		value := w.First(j)
		level := w.argument(q, value, x.Arity)
		if level > x.Level {
			w.fail(j, "invalid substitution level for %s", n)
		}
		inst.Bindings[x] = r.Expr{Module: w.mod, ID: value}
	}
	for _, x := range m.Exports {
		if x.Kind != s.Constant && x.Kind != s.Variable {
			continue
		}
		if _, ok := inst.Bindings[x]; ok {
			continue
		}
		y := q.get(x.Name)
		if y == nil {
			w.fail(i, "missing substitution for %s", x.Name)
		}
		if y.Arity != x.Arity || y.Level > x.Level {
			w.fail(i, "invalid implicit substitution for %s", x.Name)
		}
		// An implicit WITH can refer to a formal's declaration directly.
		if y.Kind == s.Parameter {
			y.Module.Refs[y.ID] = r.Reference{Target: y}
		}
		actual := r.Expr{Module: y.Module, ID: y.ID, Env: y.Context}
		if y.Imported != nil {
			actual.Supplier = &r.Reference{Target: y}
		}
		inst.Bindings[x] = actual
	}
	// INSTANCE imports definitions. Only EXTENDS inherits assumptions.
	// Hoisting them here would also leave instance formals unbound.
	return inst
}

func (w *walker) lookup(q *scope, i s.ID) r.Reference {
	name := w.Name(i)
	var ref r.Reference
	if w.Nodes[i].Kind == s.Qualified {
		left := w.First(i)
		parent := w.lookup(q, left)
		if parent.Target.Arity > 0 && w.Nodes[left].Kind != s.Call {
			w.fail(left, "instance %s requires arguments", parent.Target.Name)
		}
		if parent.Target.Instance == nil {
			w.fail(left, "%s is not a module instance", w.Name(left))
		}
		env := parent.Target.Instance
		ref.Target = env.Module.Exports[name]
		outer := parent.Env
		var call s.ID
		if w.Nodes[left].Kind == s.Call {
			call = left
			// Actual arguments belong to this use, never the shared module.
			args := &r.Instance{Module: w.mod, Arguments: true, Bindings: map[*r.Symbol]r.Expr{}, Parent: outer}
			arg := w.Next(w.First(left))
			for _, formal := range parent.Target.Formals {
				args.Bindings[formal] = r.Expr{Module: w.mod, ID: arg}
				arg = w.Next(arg)
			}
			outer = args
		}
		ref.Path = parent.Path.Qualify(parent.Target, call)
		ref.Env = r.Compose(env, outer)
		w.mod.Levels[i] = w.mod.Levels[left]
	} else if w.Nodes[i].Kind == s.Call {
		w.visit(q, i)
		return w.mod.Refs[w.First(i)]
	} else {
		ref.Target = q.get(name)
		// A set operator can be passed as a binary operator argument.
		switch name {
		case "\\intersect", "\\cap", "\\union", "\\cup":
			ref.Target = &r.Symbol{Name: name, Kind: s.Definition, Arity: 2}
		}
	}
	if ref.Target == nil {
		w.fail(i, "unknown operator %s", name)
	}
	// Only a reference to the declaration itself makes a function
	// recursive. Its name may also appear in other modules and scopes.
	if x := ref.Target; x.Kind == s.Function && x.Module == w.mod {
		decl := w.Nodes[x.ID]
		if pos := w.Nodes[i].First; pos >= decl.First && pos < decl.End {
			if w.mod.RecursiveFunctions == nil {
				w.mod.RecursiveFunctions = make(map[s.ID]bool)
			}
			w.mod.RecursiveFunctions[x.ID] = true
		}
	}
	ref.Env = r.Compose(ref.Target.Context, ref.Env)
	w.mod.Refs[i] = ref
	return ref
}

func (w *walker) argument(q *scope, i s.ID, arity int) r.Level {
	if arity == 0 {
		return w.visit(q, i)
	}
	switch w.Nodes[i].Kind {
	case s.Ref, s.Qualified:
		ref := w.lookup(q, i)
		if ref.Target.Arity == arity {
			return max(ref.Target.Level, w.mod.Levels[i])
		}
	case s.Lambda:
		// Resolve the anonymous operator in the caller's lexical scope.
		x := w.symbol(i)
		inner := q.child()
		body := w.Last(i)
		for j := w.First(i); j != body; j = w.Next(j) {
			param := w.param(j)
			inner.add(param, w.At(j))
			x.Formals = append(x.Formals, param)
		}
		x.Arity = len(x.Formals)
		if x.Arity == arity {
			x.Level = w.visit(inner, body)
			w.mod.Levels[i] = x.Level
			w.mod.Refs[i] = r.Reference{Target: x}
			return x.Level
		}
	}
	w.fail(i, "expected operator of arity %d", arity)
	return 0
}

// Function parameters are in scope in the body, not in sibling domains.
func (w *walker) bound(domain, q *scope, i s.ID) r.Level {
	var l r.Level
	last := w.Last(i)
	if w.Nodes[last].Kind != s.Parameter {
		l = w.visit(domain, last)
	}
	for a := w.First(i); a != 0 && w.Nodes[a].Kind == s.Parameter; a = w.Next(a) {
		q.add(w.param(a), w.At(a))
	}
	return l
}

// Propagate an operator's argument ceiling to the formal parameters that
// contribute to that argument. ENABLED has an independent result level.
func (w *walker) limit(i s.ID, maxLevel r.Level) {
	w.contributors(i, func(x *r.Symbol) {
		if maxLevel < x.MaxLevel {
			x.MaxLevel = maxLevel
			w.revision++
		}
	})
}

func (w *walker) contributors(i s.ID, visit func(*r.Symbol)) {
	if w.Nodes[i].Kind == s.Ref {
		x := w.mod.Refs[i].Target
		if x != nil && x.Kind == s.Parameter {
			visit(x)
		}
		return
	}
	if w.Nodes[i].Kind == s.Unary && w.Name(i) == "ENABLED" {
		return
	}
	for j := w.First(i); j != 0; j = w.Next(j) {
		w.contributors(j, visit)
	}
}

func (w *walker) visit(q *scope, i s.ID) (level r.Level) {
	if i == 0 {
		return 0
	}
	w.depth++
	if w.depth > 1024 {
		panic(w.At(i).Error("unsupported", "expression too deep"))
	}
	if w.ctx.Err() != nil {
		panic(w.At(i).Error("cancelled", "resolution cancelled"))
	}
	defer func() { w.mod.Levels[i] = level; w.depth-- }()
	a := w.First(i)
	name := w.Name(i)
	switch w.Nodes[i].Kind {
	case s.Literal:
		if name == "@" && w.update == 0 {
			w.fail(i, "@ outside EXCEPT")
		}
		return 0
	case s.Ref, s.Qualified:
		ref := w.lookup(q, i)
		if ref.Target.Arity != 0 || ref.Target.Instance != nil {
			w.fail(i, "%s requires %d arguments", name, ref.Target.Arity)
		}
		return max(ref.Target.Level, w.mod.Levels[i])
	case s.Call:
		x := w.lookup(q, a).Target
		level = max(x.Level, w.mod.Levels[a])
		argc := 0
		hasOperator := false
		for j := w.Next(a); j != 0; j = w.Next(j) {
			arity := 0
			if argc < len(x.Parameters) {
				arity = x.Parameters[argc]
			}
			actual := w.argument(q, j, arity)
			hasOperator = hasOperator || arity > 0
			if x.Kind == s.Parameter && argc < x.Arity {
				w.input(x, argc).add(w, j, actual)
			}
			if argc < len(x.Formals) {
				limit := x.Formals[argc].MaxLevel
				if actual > limit {
					w.fail(i, "argument %d of %s exceeds its allowed level", argc+1, name)
				}
				if limit < r.Temporal {
					w.limit(j, limit)
				}
			}
			level = max(level, actual)
			argc++
		}
		if argc != x.Arity {
			panic(w.Span(w.Nodes[a].End).Error("semantic-error", "%s requires %d arguments, got %d", name, x.Arity, argc))
		}
		if hasOperator && x.Kind == s.Recursive {
			if w.pending == nil {
				w.pending = make(map[*r.Symbol][]s.ID)
			}
			w.pending[x] = append(w.pending[x], i)
		} else if hasOperator && len(x.Formals) == argc {
			w.checkOperators(i, x)
		}
		return level
	case s.Record:
		seen := map[string]bool{}
		for j := a; j != 0; j = w.Next(j) {
			key := w.Name(j)
			if seen[key] {
				w.fail(j, "duplicate record field %s", key)
			}
			seen[key] = true
			level = max(level, w.visit(q, j))
		}
		return level
	case s.Sequent:
		return w.sequent(q.child(), i)
	case s.ProofDef:
		// DEF names an operator to unfold, without applying it to arguments.
		return w.lookup(q, a).Target.Level
	case s.Proof:
		w.proof(q, i)
		return 0
	case s.Let:
		q = q.child()
		for w.Next(a) != 0 {
			w.declare(q, a)
			a = w.Next(a)
		}
		for _, local := range q.names {
			if local.Kind == s.Recursive {
				w.fail(local.ID, "missing definition for %s", local.Name)
			}
		}
		return w.visit(q, a)
	case s.Lambda:
		w.fail(i, "LAMBDA requires an operator argument position")
	case s.Image, s.Filter, s.Quantifier, s.Function:
		sub := q.child()
		if w.Nodes[i].Kind == s.Filter {
			v := w.First(a)
			level = w.visit(q, w.Next(v))
			switch w.Nodes[v].Kind {
			case s.Ref:
				sub.add(w.symbol(v), w.At(v))
			case s.Tuple:
				for j := w.First(v); j != 0; j = w.Next(j) {
					sub.add(w.symbol(j), w.At(j))
				}
			default:
				w.fail(v, "expected bound name")
			}
			return max(level, w.visit(sub, w.Next(a)))
		}
		body := w.Last(i)
		if w.Nodes[i].Kind == s.Image {
			body = a
			a = w.Next(a)
		}
		domain := sub
		if w.Nodes[i].Kind == s.Function {
			domain = q
		}
		for ; a != 0 && a != body; a = w.Next(a) {
			level = max(level, w.bound(domain, sub, a))
		}
		return max(level, w.visit(sub, body))
	case s.Path:
		for j := a; j != 0; j = w.Next(j) {
			if w.Next(j) == 0 {
				w.update++
				level = max(level, w.visit(q, j))
				w.update--
			} else {
				level = max(level, w.visit(q, j))
			}
		}
		return level
	}
	for j := a; j != 0; j = w.Next(j) {
		level = max(level, w.visit(q, j))
	}
	switch w.Nodes[i].Kind {
	case s.Index:
		// A tuple supplied as one key can represent several parameters.
		// Multiple explicit arguments must match the declared width.
		if x := w.mod.Refs[a].Target; x != nil && x.Kind == s.Function && w.Next(a) != 0 && w.Next(w.Next(a)) != 0 {
			got, want := 0, 0
			for v := w.Next(a); v != 0; v = w.Next(v) {
				got++
			}
			t := x.Module.Unit.Tree
			for b := t.First(x.ID); b != t.Last(x.ID); b = t.Next(b) {
				if t.Name(b) == "<<" {
					want++
					continue
				}
				for v := t.First(b); v != t.Last(b); v = t.Next(v) {
					want++
				}
			}
			if got != want {
				if want == 1 {
					w.fail(i, "function %s requires 1 argument", x.Name)
				}
				w.fail(i, "function %s requires %d arguments", x.Name, want)
			}
		}
	case s.Unary:
		switch name {
		case "'", "UNCHANGED":
			w.limit(a, r.State)
			if level > r.State {
				panic(w.Span(w.Nodes[i].First).Error("semantic-error", "expected a state expression before %s", name))
			}
			return r.Action
		case "ENABLED":
			w.limit(a, r.Action)
			if level > r.Action {
				w.fail(i, "ENABLED requires an action")
			}
			return r.State
		case "[]", "<>":
			return r.Temporal
		case "-":
			if q.get("Int") == nil {
				w.fail(i, "unary minus requires Integers")
			}
		}
	case s.Binary, s.List:
		if level == r.Temporal && (name == "/\\" || name == "\\/" || name == "=>" || name == "<=>") {
			for j := a; j != 0; j = w.Next(j) {
				if w.mod.Levels[j] == r.Action {
					panic(w.Span(w.Nodes[i].First).Error("semantic-error", "action and temporal operands cannot be mixed"))
				}
			}
		}
		if s.DeclaredInfix(name) {
			target := w.lookup(q, i).Target
			if target.Arity != 2 {
				w.fail(i, "expected binary operator %s", name)
			}
			return max(level, target.Level)
		}
		switch name {
		case "~>", "-+->":
			return r.Temporal
		case "+", "-", "*", "%", "^", "..", "\\div", "<", ">", "=<", "<=", ">=", "\\geq", "\\leq", ":>", "@@", "\\o", "\\circ":
			if q.get(name) == nil {
				w.fail(i, "unknown operator %s", name)
			}
		}
	case s.Action, s.Fair:
		sub := w.Next(a)
		if w.Nodes[i].Kind == s.Fair {
			sub = a
		}
		w.limit(sub, r.State)
		if w.mod.Levels[sub] > r.State || level > r.Action {
			w.fail(i, "invalid action or subscript level")
		}
		if w.Nodes[i].Kind == s.Fair {
			return r.Temporal
		}
		return r.Action
	}
	return level
}
