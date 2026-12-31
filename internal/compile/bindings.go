package compile

import (
	"maps"
	"strings"

	"github.com/korya/gotla/internal/model"
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

// A declaration's node identifies it even for implicit INSTANCE bindings,
// which point directly at declarations instead of reference nodes.
type key struct {
	m *r.Module
	i s.ID
}
type binding struct {
	slot, expr int
	phase      mode
	target     int
	domain     *p.DomainTest
	function   *node
	operator   *operator
	action     *actionArgument
	effect     bool
}

// An action argument can generate successors, including bindings made by
// UNCHANGED. Lower it at the use site with the caller's lexical bindings.
type actionArgument struct {
	actual   node
	captured map[key]binding
}

func (c *compiler) actionArgument(a, resolved node) *actionArgument {
	// Forward an action through another wrapper without rebinding it.
	if x := c.symbol(resolved); x != nil {
		if arg := c.bindings[key{x.Module, x.ID}].action; arg != nil {
			return arg
		}
	}
	// A direct prime may be an output parameter, as in Send(old, x').
	if a.m.Levels[a.i] != r.Action || resolved.kind() == s.Unary && resolved.name() == "'" {
		return nil
	}
	return &actionArgument{actual: a, captured: maps.Clone(c.bindings)}
}

func (c *compiler) expandAction(arg *actionArgument, phase mode, depth int, generate bool) int {
	outer := c.bindings
	c.bindings = arg.captured
	var id int
	if generate {
		c.action(arg.actual, phase, depth+1)
	} else {
		id = c.expr(arg.actual, phase, depth+1)
	}
	c.bindings = outer
	return id
}

func (n node) key() key { return key{n.m, n.i} }
func (n node) ref() r.Reference {
	if n.supplied != nil {
		return *n.supplied
	}
	return n.m.Refs[n.i]
}
func (n node) last() node      { return node{n.m, n.tree().Last(n.i), n.env, nil} }
func (c *compiler) local() int { c.out.Locals++; return c.out.Locals - 1 }
func (c *compiler) symbol(n node) *r.Symbol {
	// A binary expression references the infix operator, not its result.
	if n.kind() == s.Binary {
		return nil
	}
	if x := n.ref().Target; x != nil {
		return x
	}
	if n.kind() == s.Variable || n.kind() == s.Constant || n.kind() == s.Definition || n.kind() == s.Function {
		return n.m.Exports[n.name()]
	}
	return nil
}
func (c *compiler) variable(n node) (int, bool) {
	x := c.symbol(n)
	if x != nil {
		if b, ok := c.bindings[key{x.Module, x.ID}]; ok && b.target >= 0 {
			return b.target, true
		}
	}
	slot, ok := c.slots[x]
	return slot, ok
}

func (c *compiler) assignment(n node, x *r.Symbol) *model.Assignment {
	if c.assignments == nil {
		return nil
	}
	ref := n.ref()
	ref.Target = x
	if ref.Path != nil {
		c.budget -= ref.Path.Depth
		if c.budget < 0 {
			n.unsupported("expression expansion limit")
		}
	}
	a := c.assignments.Lookup(ref)
	if a != nil && a.To.Target != nil && ref.Path.Arguments() != a.From.Path.Arguments() {
		n.unsupported("extra instance arguments to module override")
	}
	return a
}

func (c *compiler) resolve(n node, depth int) node {
	for hops := 0; ; hops++ {
		c.budget--
		if c.budget < 0 || hops > 256 || depth > 256 {
			n.unsupported("expression expansion limit")
		}
		if err := c.ctx.Err(); err != nil {
			panic(err)
		}
		if n.kind() == s.Group || n.kind() == s.Label {
			n = n.first()
			continue
		}
		x := c.symbol(n)
		if x == nil || x.Module == nil && !c.assignments.Has(x) {
			return n
		}
		if _, ok := c.bindings[key{x.Module, x.ID}]; ok {
			return n
		}
		env := r.Compose(n.ref().Env, n.env)
		if env != nil && c.generation != nil {
			c.generation = nil
		}
		if a := c.assignment(n, x); a != nil {
			if a.To.Target == nil || a.From.Path.Arguments() != 0 {
				return n
			}
			x = a.To.Target
			if x.Module == nil {
				n.unsupported("standard replacement")
			}
			n = node{x.Module, x.ID, nil, &a.To}
			continue
		}
		// Only a projected fairness clause already runs in the defining
		// module's frame. A qualified action inside a caller's clause
		// still needs its substitutions, even for shared EXTENDS symbols.
		if c.projection != nil && x.Kind == s.Variable {
			frame := env
			for frame != nil && frame.Arguments {
				frame = frame.Parent
			}
			if frame == c.projection {
				if _, ok := c.slots[x]; ok {
					return n
				}
			}
		}
		if env != nil {
			if sub, ok := env.Substitute(x); ok {
				n = root(sub)
				continue
			}
		}
		if x.Kind == s.Theorem || x.Kind == s.Assume {
			n = node{x.Module, x.Module.Unit.Tree.First(x.ID), env, nil}
			continue
		}
		if x.Kind == s.Function {
			return node{x.Module, x.ID, env, nil}
		}
		if x.Kind != s.Definition {
			return n
		}
		n = node{x.Module, x.Module.Unit.Tree.Last(x.ID), env, nil}
	}
}

// Allocate distinct slots for each inlined call. Reset the lazy values on
// entry, including on repeated evaluation within a quantifier.
func (c *compiler) scope(n node, phase mode, d int, action bool) int {
	return c.scoped(n, phase, d, action, nil, nil)
}

// A caller can compile the result in its lexical scope, for instance a
// single function lookup or a symmetry domain instead of all permutations.
type compileResult func(body node, depth int) int

// Sequence operators supply compiled elements in place of source arguments.
type predicateCall struct {
	target    operator
	arguments []int
}

// Keep substitutions, lazy arguments and recursion in one call path.
func (c *compiler) scoped(n node, phase mode, d int, action bool, result compileResult, predicate *predicateCall) int {
	if c.bindings == nil {
		c.bindings = map[key]binding{}
	}
	start := c.out.Locals
	var keys []key
	var old []binding
	bind := func(k key, id int) {
		keys = append(keys, k)
		b, ok := c.bindings[k]
		if !ok {
			b.slot = -1
		}
		old = append(old, b)
		c.bindings[k] = binding{slot: c.local(), expr: id, phase: phase, target: -1}
	}
	body := n.last()
	var previous recursiveFrame
	var nested bool
	var call *r.Symbol
	var args []int
	var functions map[int]node
	var operators map[int]*operator
	var actions map[int]*actionArgument
	var caller map[key]binding
	if n.kind() == s.Let {
		for def := n.first(); def.i != body.i; def = def.next() {
			// A named instance supplies a namespace, never a runtime value.
			if def.last().kind() == s.Instance {
				continue
			}
			if def.kind() == s.Function {
				bind(def.key(), -1)
				c.bindFunction(def.key(), def)
				continue
			}
			if def.kind() == s.Definition && def.first().i == def.last().i && def.m.Levels[def.i] < r.Action {
				rhs := c.functionTarget(def.last(), phase, d+1).node
				if rhs.kind() == s.Function {
					bind(def.key(), -1)
					c.bindFunction(def.key(), rhs)
					continue
				}
				if shape := c.domainShape(rhs, d+1); shape.symbolic {
					// Scalar aliases resolve directly, including in IsFiniteSet.
					if shape.op != p.InNat && shape.op != p.InInt && shape.op != p.InString {
						before := c.effects
						test := c.domain(shape, phase, d+1, true)
						bind(def.key(), -1)
						b := c.bindings[def.key()]
						b.domain, b.effect = &test, c.effects != before
						c.bindings[def.key()] = b
					}
					continue
				}
				bind(def.key(), c.expr(def.last(), phase, d+1))
			}
		}
	} else {
		var target operator
		var firstArg node
		switch {
		case predicate != nil:
			target = predicate.target
			args = predicate.arguments
		case n.kind() == s.Qualified:
			target = c.operator(n)
		case n.kind() == s.Binary:
			target, firstArg = c.operator(n), n.first()
		default:
			target, firstArg = c.operator(n.first()), n.first().next()
		}
		if target.literal != nil {
			id := c.literal(n, *target.literal)
			if action {
				c.emit(p.Instr{Op: p.Guard, B: id})
			}
			return id
		}
		x, env := target.symbol, target.env
		if x.Module == nil {
			if len(target.prefix) > 0 {
				n.unsupported("configured standard operator with instance arguments")
			}
			id := c.builtin(n, x, phase, d)
			if action {
				c.emit(p.Instr{Op: p.Guard, B: id})
			}
			return id
		}
		// Prefix arguments come from the qualified call in its caller's scope.
		// Ordinary calls keep the existing allocation-free sibling walk.
		prefix, rest := target.prefix, firstArg
		for len(prefix) > 0 || rest.i != 0 {
			var a node
			if len(prefix) > 0 {
				a, prefix = prefix[0], prefix[1:]
			} else {
				a, rest = rest, rest.next()
			}
			if j := len(args); j < len(x.Formals) && x.Formals[j].Arity > 0 {
				if operators == nil {
					operators = make(map[int]*operator)
				}
				actual := c.operator(a)
				if len(actual.prefix) > 0 || actual.literal != nil && a.ref().Path.Arguments() != 0 {
					a.unsupported("partially applied configured operator")
				}
				if actual.captured == nil {
					actual.captured = maps.Clone(c.bindings)
				}
				operators[j] = &actual
				args = append(args, -1)
				continue
			}
			// Recursive operator frames still pass their arguments as values.
			if !x.Recursive {
				f := c.functionTarget(a, phase, d+1)
				if f.kind() == s.Function {
					if functions == nil {
						functions = make(map[int]node)
					}
					functions[len(args)] = f.node
					args = append(args, -1)
					continue
				}
				if phase == transition && action {
					if arg := c.actionArgument(a, f.node); arg != nil {
						c.generation = nil
						if actions == nil {
							actions = make(map[int]*actionArgument)
						}
						actions[len(args)] = arg
						args = append(args, -1)
						continue
					}
				}
			}
			args = append(args, c.expr(a, phase, d+1))
		}
		if len(args) != len(x.Formals) {
			n.unsupported("operator arity")
		}
		call = x
		if x.Recursive {
			k := key{x.Module, x.ID}
			previous, nested = c.active[k]
			if nested && (operators == nil || c.callbacks == previous.callbacks) {
				if functions != nil || result != nil {
					n.unsupported("recursive operator with function argument or specialized result")
				}
				if action || c.out.Frames[previous.id].First < 0 {
					n.unsupported("recursive action")
				}
				if operators != nil {
					return c.recur(n, firstArg, x, previous, phase, env, args)
				}
				return c.list(n, p.Recur, append([]int{previous.id}, args...))
			}
			if c.active == nil {
				c.active = make(map[key]recursiveFrame)
			}
			first := c.out.Locals
			if action {
				first = -1
			}
			c.active[k] = recursiveFrame{len(c.out.Frames), c.callbacks, phase, env}
			c.out.Frames = append(c.out.Frames, p.Frame{First: first})
		}
		// A delayed function argument may still reference the caller's
		// slots. Captured bindings take precedence on nested invocations.
		if target.captured != nil {
			c.callbacks++
			caller = c.bindings
			c.bindings = maps.Clone(caller)
			maps.Copy(c.bindings, target.captured)
		}
		// Recur copies the value arguments into consecutive slots. Reserve
		// those first and assign the operator placeholders after them.
		valueSlot, operatorSlot := c.out.Locals, c.out.Locals+len(args)-len(operators)
		for i, f := range x.Formals {
			k := key{f.Module, f.ID}
			bind(k, args[i])
			if operators != nil {
				b := c.bindings[k]
				b.operator = operators[i]
				if x.Recursive {
					if b.operator == nil {
						b.slot = valueSlot
						valueSlot++
					} else {
						b.slot = operatorSlot
						operatorSlot++
					}
				}
				c.bindings[k] = b
				if b.operator != nil {
					continue
				}
			}
			if arg := actions[i]; arg != nil {
				b := c.bindings[k]
				b.action = arg
				c.bindings[k] = b
				continue
			}
			if target, ok := functions[i]; ok {
				c.bindFunction(k, target)
				continue
			}
			arg := c.out.Code[args[i]]
			if !(x.Recursive && operators != nil) && (arg.Op == p.Current || arg.Op == p.Candidate) {
				b := c.bindings[k]
				b.target = arg.A
				c.bindings[k] = b
			}
		}
		body = node{x.Module, x.Module.Unit.Tree.Last(x.ID), env, nil}
	}
	outer := c.specialized
	c.specialized = outer || operators != nil || caller != nil
	end := c.out.Locals
	id := 0
	if action {
		if end > start {
			c.emit(p.Instr{Op: p.Reset, A: start, B: end})
		}
		c.action(body, phase, d+1)
	} else {
		startCode := len(c.out.Code)
		if result != nil {
			id = result(body, d+1)
		} else {
			id = c.expr(body, phase, d+1)
		}
		if start < end {
			id = c.add(n, p.Instr{Op: p.Scope, A: start, B: end, Value: value.Word(id)})
			if call != nil && caller == nil && operators == nil && result == nil && functions == nil && call.Level == r.Constant && len(args) <= 4 {
				def := 0
				// A nested definition can close over a different predicate
				// at each expansion. Share only within the compiled site.
				if !c.specialized && body.env == nil && call.Context == nil {
					if c.definitions == nil {
						c.definitions = make(map[*r.Symbol]int)
					}
					def = c.definitions[call]
					if def == 0 {
						def = len(c.definitions) + 1
						c.definitions[call] = def
					}
				}
				c.out.Calls = append(c.out.Calls, p.Call{Definition: def, Site: id, Start: startCode, Args: args})
			}
		}
	}
	if call != nil && call.Recursive {
		k := key{call.Module, call.ID}
		f := &c.out.Frames[c.active[k].id]
		f.End, f.Body = c.out.Locals, id
		if !action && start < end {
			f.Body = int(c.out.Code[id].Value)
		}
		if nested {
			c.active[k] = previous
		} else {
			delete(c.active, k)
		}
	}
	for i, k := range keys {
		if old[i].slot < 0 {
			delete(c.bindings, k)
		} else {
			c.bindings[k] = old[i]
		}
	}
	c.specialized = outer
	if caller != nil {
		c.callbacks--
		c.bindings = caller
	}
	return id
}

func (c *compiler) group(domain int, slots []int, tuple bool) int {
	id := len(c.out.Bounds)
	c.out.Bounds = append(c.out.Bounds, p.Bound{Domain: domain, Slots: slots, Tuple: tuple})
	return id
}

// bindGroups compiles each domain before opening its scope. A fairness
// clause uses the same slots as a quantifier, without emitting an Each step.
func (c *compiler) bindGroups(n, first, body node, phase mode, d int, lookup *functionUse) ([]int, func()) {
	if c.bindings == nil {
		c.bindings = map[key]binding{}
	}
	c.out.Composite = true
	var groups []int
	var keys []key
	var old []binding
	for b := first; b.i != 0 && b.i != body.i; b = b.next() {
		last := b.last()
		if last.kind() == s.Parameter {
			n.unsupported("unbounded quantifier")
		}
		var dom int
		if lookup != nil {
			dom = c.keyDomain(*lookup, b, phase, d+1, len(groups))
		} else {
			if last.name() == "Nat" && c.infiniteDomain(c.resolve(last, d+1)) {
				last.unsupported("Nat enumeration")
			}
			dom = c.expr(last, phase, d+1)
		}
		vars := children(b)
		vars = vars[:len(vars)-1]
		tuple := b.name() == "<<"
		if n.kind() == s.Filter && b.first().kind() == s.Tuple {
			tuple = true
			vars = children(b.first())
		}
		var slots []int
		for _, v := range vars {
			slot := c.local()
			k := v.key()
			prev, ok := c.bindings[k]
			if !ok {
				prev.slot = -1
			}
			keys = append(keys, k)
			old = append(old, prev)
			c.bindings[k] = binding{slot: slot, expr: -1, target: -1}
			slots = append(slots, slot)
		}
		groups = append(groups, c.group(dom, slots, tuple))
	}
	return groups, func() {
		for i := len(keys) - 1; i >= 0; i-- {
			k := keys[i]
			if old[i].slot < 0 {
				delete(c.bindings, k)
			} else {
				c.bindings[k] = old[i]
			}
		}
	}
}

func (c *compiler) bound(n node, phase mode, d int, action bool) int {
	op := map[string]p.Op{`\A`: p.ForAll, `\E`: p.Exists, "CHOOSE": p.Choose}[n.name()]
	first, body := n.first(), n.last()
	switch n.kind() {
	case s.Function:
		op = p.Function
	case s.Image:
		op = p.Image
		body = first
		first = first.next()
	case s.Filter:
		op = p.Filter
	}
	if op == 0 {
		n.unsupported("quantifier")
	}
	groups, restore := c.bindGroups(n, first, body, phase, d, nil)
	var id int
	if action {
		for _, g := range groups {
			c.emit(p.Instr{Op: p.Each, A: g})
		}
		c.action(body, phase, d+1)
	} else {
		expr := c.expr(body, phase, d+1)
		id = c.list(n, op, append(groups, expr))
		if op == p.Filter && len(groups) == 1 {
			c.describeFilter(id, c.out.Bounds[groups[0]], expr)
		}
	}
	restore()
	return id
}

func (c *compiler) intern(text string) uint32 {
	if c.literals == nil {
		c.literals = map[string]uint32{}
	}
	id, ok := c.literals[text]
	if !ok {
		id = uint32(len(c.out.Strings))
		text = strings.Clone(text)
		c.literals[text] = id
		c.out.Strings = append(c.out.Strings, text)
	}
	return id
}
