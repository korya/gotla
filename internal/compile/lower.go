// Package compile lowers the reachable model to instructions.
package compile

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/model"
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

type compiler struct {
	comparisonInputs
	generation   *generationAnalysis
	nextAction   node // resolved identity, retained only during lowering
	assuming     bool
	finishing    bool
	enabling     bool
	projection   *r.Instance // instance whose variables already occupy projected slots
	specialized  bool        // enclosing call has an operator substitution
	definitions  map[*r.Symbol]int
	effects      int
	fixed        map[*r.Symbol]int
	active       map[key]recursiveFrame
	callbacks    int
	functions    map[indexKey]indexFrame
	fixedDomains map[key]int
	tables       map[key]int
	ctx          context.Context
	out          p.Program
	slots        map[*r.Symbol]int
	budget       int
	literals     map[string]uint32
	assignments  *model.Overrides
	bindings     map[key]binding
	prior        int
}

type node struct {
	m        *r.Module
	i        s.ID
	env      *r.Instance
	supplied *r.Reference
}

func (n node) tree() *s.Tree   { return n.m.Unit.Tree }
func (n node) at() source.Span { return n.tree().At(n.i) }
func (n node) kind() s.Kind    { return n.tree().Nodes[n.i].Kind }
func (n node) name() string    { return n.tree().Name(n.i) }
func (n node) first() node     { return node{n.m, n.tree().First(n.i), n.env, nil} }
func (n node) next() node      { return node{n.m, n.tree().Next(n.i), n.env, nil} }
func (n node) unsupported(reason string) {
	panic(n.at().Error("unsupported", "unsupported:%s", reason))
}

func root(x r.Expr) node {
	if x.Env != nil && x.Env.Module == nil {
		node{x.Module, x.ID, nil, nil}.unsupported("invalid instance")
	}
	return node{x.Module, x.ID, x.Env, x.Supplier}
}

func (c *compiler) add(n node, i p.Instr) int {
	id := len(c.out.Code)
	if (c.projection != nil && (i.Op == p.Current || i.Op == p.Candidate)) || (c.enabling && i.Op == p.Candidate) {
		c.unknownRead(id)
	}
	// Keep the normal slice growth for small models. At larger sizes
	// grow both tapes in step, avoiding a succession of full copies.
	if id == 2048 || id == 8192 {
		c.out.Code = slices.Grow(c.out.Code, 3*id)
		c.out.Locations = slices.Grow(c.out.Locations, 3*id)
	}
	c.out.Code = append(c.out.Code, i)
	c.out.Locations = append(c.out.Locations, n.at().Location())
	return id
}

type mode int

const (
	predicate mode = iota
	seed
	transition
	pair
	post
)

func (c *compiler) emit(i p.Instr) int {
	pc := len(c.out.Flow)
	if c.enabling && i.Op == p.Bind {
		c.tentativeBind(pc)
	}
	c.out.Flow = append(c.out.Flow, i)
	return pc
}

// alternatives patches forward jumps after all branches are known.
// Each split restores the assignment stack before entering its sibling.
func (c *compiler) alternatives(list []node, branch func(node)) {
	var jumps []int
	for j, item := range list {
		more := j+1 < len(list)
		var split int
		if more {
			split = c.emit(p.Instr{Op: p.Split})
		}
		branch(item)
		if more {
			jumps = append(jumps, c.emit(p.Instr{Op: p.Jump}))
			c.out.Flow[split].A = len(c.out.Flow)
		}
	}
	for _, pc := range jumps {
		c.out.Flow[pc].A = len(c.out.Flow)
	}
}

func children(n node) []node {
	var out []node
	for j := n.first(); j.i != 0; j = j.next() {
		out = append(out, j)
	}
	return out
}

func (c *compiler) variables(n node, depth int) []int {
	return c.slotsFor(n, depth, false)
}

func (c *compiler) slotsFor(n node, depth int, allowComputed bool) []int {
	computed := false
	seen := make(map[int]bool)
	var out []int
	var add func(node, int)
	add = func(item node, d int) {
		x := c.resolve(item, d)
		if x.kind() == s.Tuple {
			for _, v := range children(x) {
				add(v, d+1)
			}
			return
		}
		slot, ok := c.variable(x)
		if !ok && allowComputed {
			computed = true
			return
		}
		if !ok || seen[slot] {
			item.unsupported("variable tuple")
		}
		seen[slot] = true
		out = append(out, slot)
	}
	add(n, depth)
	if !computed && allowComputed && len(out) == 0 {
		n.unsupported("empty VIEW")
	}
	if computed {
		return nil
	}
	return out
}

// UNCHANGED can assign a variable, but a computed expression only
// constrains the values assigned so far. Handle tuple elements in order.
func (c *compiler) unchanged(n, operand node, depth int) {
	x := c.resolve(operand, depth)
	if x.kind() == s.Tuple {
		for item := x.first(); item.i != 0; item = item.next() {
			c.unchanged(n, item, depth+1)
		}
		return
	}
	if slot, ok := c.variable(x); ok {
		pc := c.emit(p.Instr{Op: p.Bind, A: slot, B: c.add(n, p.Instr{Op: p.Current, A: slot})})
		c.bindingSite(pc, p.Binding{Unchanged: true})
		return
	}
	c.emit(p.Instr{Op: p.Guard, B: c.sameValue(n, x, transition, depth)})
}

func (c *compiler) action(n node, phase mode, depth int) {
	if g := c.generation; g != nil && !c.enabling && phase == transition {
		if domain, ok := g.leaves[n]; ok {
			delete(g.leaves, n)
			if id, slot := c.generationKey(n, domain); id.symbol != nil {
				start := len(c.out.Flow)
				c.resolvedAction(c.resolve(n, depth), phase, depth)
				g.add(c, id, slot, start)
				return
			}
		}
	}
	c.resolvedAction(c.resolve(n, depth), phase, depth)
}

func (c *compiler) resolvedAction(n node, phase mode, depth int) {
	if x := c.symbol(n); x != nil {
		if arg := c.bindings[key{x.Module, x.ID}].action; arg != nil {
			c.expandAction(arg, phase, depth, true)
			return
		}
	}
	a := n.first()
	switch n.kind() {
	case s.Qualified:
		if a := c.assignment(n, n.ref().Target); a != nil && a.To.Target != nil && a.From.Path.Arguments() != 0 {
			c.scope(n, phase, depth, true)
			return
		}
	case s.Call, s.Let:
		if n.kind() == s.Let || a.ref().Target != nil && a.ref().Target.Module != nil {
			c.scope(n, phase, depth, true)
			return
		}
	case s.Action:
		if phase == transition && n.name() == "[" {
			// [A]_v generates both A and UNCHANGED v, including any
			// bindings needed by subsequent conjuncts.
			split := c.emit(p.Instr{Op: p.Split})
			c.action(a, phase, depth+1)
			end := c.emit(p.Instr{Op: p.Jump})
			c.out.Flow[split].A = len(c.out.Flow)
			c.unchanged(n, n.last(), depth+1)
			c.out.Flow[end].A = len(c.out.Flow)
			return
		}
	case s.Quantifier:
		if n.name() == `\E` {
			c.bound(n, phase, depth, true)
			return
		}
	case s.Case:
		// As with IF, a selected arm can bind variables and generate several
		// successors. Never try a later arm if the selected action is disabled.
		var ends []int
		var fallback node
		for arm := a; arm.i != 0; arm = arm.next() {
			if arm.name() == "OTHER" {
				fallback = arm.last()
				continue
			}
			test := c.expr(arm.first(), phase, depth+1)
			skip := c.emit(p.Instr{Op: p.Branch, B: test})
			c.action(arm.last(), phase, depth+1)
			ends = append(ends, c.emit(p.Instr{Op: p.Jump}))
			c.out.Flow[skip].A = len(c.out.Flow)
		}
		if fallback.i != 0 {
			c.action(fallback, phase, depth+1)
		} else {
			// An empty conditional raises the usual unmatched CASE error.
			c.emit(p.Instr{Op: p.Guard, B: c.add(n, p.Instr{Op: p.Conditional})})
		}
		for _, pc := range ends {
			c.out.Flow[pc].A = len(c.out.Flow)
		}
		return
	case s.If:
		j := c.emit(p.Instr{Op: p.Branch, B: c.expr(a, phase, depth+1)})
		c.action(a.next(), phase, depth+1)
		end := c.emit(p.Instr{Op: p.Jump})
		c.out.Flow[j].A = len(c.out.Flow)
		c.action(a.next().next(), phase, depth+1)
		c.out.Flow[end].A = len(c.out.Flow)
		return
	}
	if n.kind() == s.Unary && n.name() == "UNCHANGED" && phase == transition {
		c.unchanged(n, a, depth+1)
		return
	}
	if n.kind() == s.List || n.kind() == s.Binary {
		switch n.name() {
		case `\cdot`:
			if phase != transition || c.enabling {
				n.unsupported("action composition context")
			}
			// Each side is a complete generator. Neither side emits into
			// search directly. Only the outer continuation can do that.
			at := c.emit(p.Instr{Op: p.Compose, Value: value.Word(c.out.Locals)})
			c.action(a, transition, depth+1)
			c.emit(p.Instr{Op: p.Emit})
			c.out.Flow[at].A = len(c.out.Flow)
			c.action(n.last(), transition, depth+1)
			c.emit(p.Instr{Op: p.Emit})
			c.out.Flow[at].B = len(c.out.Flow)
			return
		case `/\`:
			for j := a; j.i != 0; j = j.next() {
				c.action(j, phase, depth+1)
			}
			return
		case `\/`:
			c.alternatives(children(n), func(branch node) {
				if !c.enabling && phase == transition && branch.kind() == s.Ref {
					target := c.resolve(branch, depth+1)
					id := len(c.out.Steps)
					c.out.Steps = append(c.out.Steps, p.Step{Name: strings.Clone(branch.name()), At: target.at().Location()})
					c.emit(p.Instr{Op: p.Mark, A: id})
				}
				c.action(branch, phase, depth+1)
			})
			return
		case "=>":
			if c.enabling {
				// A false antecedent already supplies a partial witness.
				skip := c.emit(p.Instr{Op: p.Branch, B: c.expr(a, phase, depth+1)})
				c.action(a.next(), phase, depth+1)
				c.out.Flow[skip].A = len(c.out.Flow)
				return
			}
		case "=", `\in`:
			if slot, ok := c.assignmentSlot(c.resolve(a, depth+1), phase, depth); ok {
				if n.name() == "=" {
					c.emit(p.Instr{Op: p.Bind, A: slot, B: c.expr(a.next(), phase, depth+1)})
				} else {
					// Membership as a pair predicate can inspect values that a
					// generator never emits, including empty domains.
					c.generation = nil
					rhs := c.resolve(a.next(), depth+1)
					if c.enabling && c.domainShape(rhs, depth+1).symbolic {
						// An earlier conjunct can already have supplied a value.
						// Testing it needs no enumeration. An unbound read stops the run.
						c.emit(p.Instr{Op: p.Guard, B: c.expr(n, phase, depth+1)})
					} else {
						if rhs.kind() == s.Filter {
							rhs = a.next() // retain the cache key of a named constant filter
						}
						c.choices(slot, rhs, a.next(), phase, depth)
					}
				}
				return
			}
		}
	}
	c.emit(p.Instr{Op: p.Guard, B: c.expr(n, phase, depth+1)})
}

// An operator may receive x' as an output argument, as in Send(old, x').
// Follow only direct aliases. Expressions and current values remain guards.
func (c *compiler) assignmentSlot(lhs node, phase mode, depth int) (int, bool) {
	if phase == seed {
		return c.variable(lhs)
	}
	if lhs.kind() == s.Unary && lhs.name() == "'" {
		return c.variable(c.resolve(lhs.first(), depth+1))
	}
	if x := c.symbol(lhs); x != nil {
		if b, ok := c.bindings[key{x.Module, x.ID}]; ok && b.expr >= 0 && b.phase == transition {
			arg := c.out.Code[b.expr]
			for arg.Op == p.Save && arg.Value == 0 {
				arg = c.out.Code[arg.B]
			}
			return arg.A, arg.Op == p.Candidate
		}
	}
	return 0, false
}

func (c *compiler) choices(slot int, rhs, operand node, phase mode, depth int) {
	if rhs.name() == "Nat" {
		rhs.unsupported("Nat enumeration")
	}
	domain := c.expr(rhs, phase, depth+1)
	c.rememberSet(operand, domain)
	local := c.local()
	b := c.group(domain, []int{local}, false)
	pc := c.emit(p.Instr{Op: p.Each, A: b})
	c.bindingSite(pc, p.Binding{Membership: slot + 1})
	c.emit(p.Instr{Op: p.Bind, A: slot, B: c.add(rhs, p.Instr{Op: p.Local, A: local})})
}

func (c *compiler) behavior(ob model.Obligation, phase mode, conjuncts []r.Expr) int {
	n := root(ob.Expr)
	name := ob.Request.Name
	if ob.Request.Directive == "SPECIFICATION" {
		if phase == transition {
			if n.kind() != s.Unary || n.name() != "[]" || n.first().kind() != s.Action || n.first().name() != "[" {
				n.unsupported("specification action")
			}
			action := n.first().first()
			if len(c.variables(action.next(), 0)) != len(c.slots) {
				n.unsupported("partial stuttering tuple")
			}
			n = action
		}
		if n.kind() == s.Ref {
			name = n.name()
		}
	}
	n = c.resolve(n, 0)
	if phase == transition {
		c.nextAction = n
		if c.generation != nil {
			c.generation.find(n, node{})
		}
	}
	start := len(c.out.Flow)
	c.out.Steps = append(c.out.Steps, p.Step{Name: strings.Clone(name), At: n.at().Location()})
	if len(conjuncts) > 1 {
		// All initial conjuncts share one assignment stack. Emit only after
		// the last guard, preserving source order for model output.
		for _, expr := range conjuncts {
			c.action(root(expr), phase, 0)
		}
	} else {
		c.action(n, phase, 0)
	}
	c.emit(p.Instr{Op: p.Emit})
	return start
}

// Keep the generator domains. Materializing a set of all permutation
// functions in the evaluator would waste space and lose group boundaries.
func (c *compiler) symmetry(n node, depth int) {
	n = c.resolve(n, depth)
	if n.kind() == s.Binary && (n.name() == `\cup` || n.name() == `\union`) {
		c.symmetry(n.first(), depth+1)
		c.symmetry(n.last(), depth+1)
		return
	}
	start, effects := len(c.out.Code), c.effects
	id := c.symmetryDomain(n, depth+1)
	if c.effects != effects || !independent(c.out.Code[start:], 0) {
		n.unsupported("symmetry domain")
	}
	c.out.Composite = true
	c.out.Symmetry = append(c.out.Symmetry, id)
}

// A conditional selects one generator domain or the empty set. Compile
// the condition as an ordinary predicate so only the chosen domain runs.
func (c *compiler) symmetryDomain(n node, depth int) int {
	n = c.resolve(n, depth)
	a := n.first()
	switch n.kind() {
	case s.Set:
		if a.i == 0 {
			return c.list(n, p.Set, nil)
		}
	case s.If:
		return c.list(n, p.Conditional, []int{
			c.expr(a, predicate, depth+1),
			c.symmetryDomain(a.next(), depth+1),
			c.symmetryDomain(n.last(), depth+1),
		})
	case s.Call:
		x := c.operator(a).symbol
		if x.Module == nil && x.Name == "Permutations" {
			return c.expr(n.last(), predicate, depth+1)
		}
		if x.Module != nil && !x.Recursive {
			return c.scoped(n, predicate, depth, false, c.symmetryDomain, nil)
		}
	}
	n.unsupported("symmetry expression")
	return 0
}

func (c *compiler) build(m *model.Model) {
	var vars []*r.Symbol
	for _, x := range m.Project.Root.Exports {
		if x.Kind == s.Variable {
			vars = append(vars, x)
		}
	}
	slices.SortFunc(vars, func(x, y *r.Symbol) int {
		if a := cmp.Compare(x.At().File.Path, y.At().File.Path); a != 0 {
			return a
		}
		return cmp.Compare(x.ID, y.ID)
	})
	for _, x := range vars {
		c.slots[x] = len(c.slots)
		c.out.Variables = append(c.out.Variables, strings.Clone(x.Name))
	}
	for _, name := range m.Checks {
		c.out.Checks = append(c.out.Checks, strings.Clone(name))
	}
	if m.Deadlock {
		c.out.Deadlock = c.out.Checks[len(c.out.Checks)-1]
	}
	c.assignments = m.Overrides
	if c.assignments == nil && len(m.Assignments) > 0 {
		panic(&source.Error{Kind: "config-error", Message: "missing override index"})
	}
	c.prepareFunctions(m.Project.Root)
	if m.View != nil {
		view := root(*m.View)
		if m.Symmetry != nil || m.ConstantsOnly {
			view.unsupported("VIEW combination")
		}
		c.out.ViewAt = view.at().Location()
		c.out.View = c.slotsFor(view, 0, true)
		if len(c.out.View) == 0 {
			before := c.effects
			id := c.expr(view, predicate, 0)
			if c.effects != before {
				view.unsupported("effects in VIEW")
			}
			c.out.ComputedView = &p.Rule{Expr: id}
		}
		c.out.Composite = true
	}
	if m.Symmetry != nil {
		c.symmetry(root(*m.Symmetry), 0)
	}
	for _, ob := range m.Constraints {
		if ob.Origin == model.Satisfied {
			continue
		}
		n := root(ob.Expr)
		switch ob.Kind {
		case "CONSTRAINT":
			c.out.Constraints = append(c.out.Constraints, p.Rule{Expr: c.expr(n, predicate, 0)})
		case "ACTION_CONSTRAINT":
			c.out.ActionConstraints = append(c.out.ActionConstraints, p.Rule{Expr: c.expr(n, pair, 0)})
		default:
			n.unsupported("constraint")
		}
	}
	c.assuming = true
	for _, x := range m.Assumptions {
		c.out.Assumptions = append(c.out.Assumptions, p.Rule{Expr: c.expr(root(x), predicate, 0)})
	}
	c.assuming = false
	c.finishing = true
	for _, ob := range m.Postconditions {
		n := root(ob.Expr)
		start := len(c.out.Code)
		id := c.expr(n, predicate, 0)
		// TLC rejects constant postconditions. Only accept supported
		// observations of this run, never a predicate over a final row.
		readsRun := false
		for _, i := range c.out.Code[start:] {
			switch i.Op {
			case p.GetRegister, p.Diameter:
				readsRun = true
			case p.Current, p.After, p.Candidate, p.Probe:
				n.unsupported("stateful postcondition")
			}
		}
		if !readsRun {
			n.unsupported("postcondition without a run observation")
		}
		c.out.Postconditions = append(c.out.Postconditions, p.Rule{Name: strings.Clone(ob.Request.Name), Expr: id})
	}
	c.finishing = false
	if m.ConstantsOnly {
		c.out.ConstantsOnly = true
		for _, ob := range m.Obligations {
			if ob.Origin == model.Satisfied {
				continue
			}
			n := root(ob.Expr)
			if ob.Kind != "initial" && ob.Kind != "invariant" || n.m.Levels[n.i] != r.Constant {
				n.unsupported("constant-only property")
			}
			c.out.Constants = append(c.out.Constants, p.Rule{Name: strings.Clone(ob.Request.Name), Expr: c.expr(n, predicate, 0)})
		}
		return
	}
	var init, next *model.Obligation
	var initial []r.Expr
	for j := range m.Behavior {
		ob := &m.Behavior[j]
		switch ob.Kind {
		case "fairness", "quantified fairness", "suffix action":
			continue
		case "initial":
			if init != nil && (init.Request.Directive != "SPECIFICATION" || ob.Request.Directive != "SPECIFICATION") {
				root(ob.Expr).unsupported("multiple initial predicates")
			}
			initial = append(initial, ob.Expr)
			// Use the first state predicate as the source of the initial
			// trace step, even when a constant guard precedes it.
			if init == nil || init.Expr.Module.Levels[init.Expr.ID] == r.Constant {
				init = ob
			}
		case "next":
			if next != nil {
				root(ob.Expr).unsupported("multiple next actions")
			}
			next = ob
		default:
			root(ob.Expr).unsupported(ob.Kind)
		}
	}
	if init == nil || next == nil {
		panic(&source.Error{Kind: "unsupported", Message: "unsupported:behavior"})
	}
	if init.Expr.Module.Levels[init.Expr.ID] == r.Constant {
		panic(root(init.Expr).at().Error("constant-init", "initial predicate cannot be constant"))
	}
	for _, ob := range m.Obligations {
		if ob.Origin == model.Satisfied {
			continue
		}
		n := root(ob.Expr)
		if ob.Kind == "fairness" || ob.Kind == "quantified fairness" || ob.Kind == "temporal" {
			continue
		}
		if ob.Kind == "action" {
			if n.name() != "[]" || n.first().kind() != s.Action {
				n.unsupported("action shape")
			}
			c.out.Actions = append(c.out.Actions, p.Rule{Name: strings.Clone(ob.Request.Name), Expr: c.expr(n.first(), pair, 0)})
			continue
		}
		if ob.Kind != "invariant" && ob.Kind != "initial" {
			n.unsupported(ob.Kind)
		}
		if ob.Kind == "invariant" && ob.Request.Directive == "PROPERTY" {
			if n.kind() != s.Unary || n.name() != "[]" {
				n.unsupported("property shape")
			}
			n = n.first()
		}
		rule := p.Rule{Name: strings.Clone(ob.Request.Name), Expr: c.expr(n, predicate, 0)}
		switch {
		case ob.Kind == "initial":
			c.out.Initial = append(c.out.Initial, rule)
		// A replacement operator is still a state check, even if its
		// implementation is a constant such as Deny == FALSE.
		case ob.Origin == model.Replaced && ob.Request.Directive == "INVARIANT":
			c.out.Invariants = append(c.out.Invariants, rule)
		case n.m.Levels[n.i] == r.Constant:
			c.out.Constants = append(c.out.Constants, rule)
		default:
			c.out.Invariants = append(c.out.Invariants, rule)
		}
	}
	c.out.Init = c.behavior(*init, seed, initial)
	for _, ob := range m.Behavior {
		if ob.Kind == "fairness" || ob.Kind == "quantified fairness" {
			c.generation = newGeneration(c)
			break
		}
	}
	c.out.Next = c.behavior(*next, transition, nil)
	c.temporal(m)
}

// Lower reports only expected compilation failures. Programmer errors propagate.
func Lower(ctx context.Context, m *model.Model) (out *p.Program, err error) {
	if m.Deferred != nil {
		return nil, m.Deferred
	}
	defer func() {
		if v := recover(); v != nil {
			switch e := v.(type) {
			case *source.Error:
				err = e
			case error:
				if ctx.Err() == nil || e != ctx.Err() {
					panic(v)
				}
				err = e
			default:
				panic(v)
			}
			out = nil
		}
	}()
	c := compiler{ctx: ctx, slots: make(map[*r.Symbol]int), budget: 1 << 18, prior: -1}
	c.build(m)
	c.hasAlias = m.Alias != nil
	c.comparisons(nil)
	c.rendering(m.Project.Root.Unit)
	c.lookupRanks(m.Project.Root.Unit)
	if m.Alias != nil {
		c.out.Alias = c.alias(*m.Alias, m.Project.Root.Unit)
	}
	// A pointer into c would keep its symbol table and the entire source
	// graph alive for the duration of the search.
	code := c.out
	return &code, nil
}

// Keep ALIAS off the search instruction tape. It can share variable slots
// and literal IDs, but never fixed values, effects or the lowering budget.
func (c *compiler) alias(x r.Expr, unit *s.Unit) (out *p.Alias) {
	defer func() {
		if v := recover(); v != nil {
			e, ok := v.(*source.Error)
			if !ok {
				panic(v)
			}
			out = &p.Alias{Error: e.Message}
		}
	}()
	a := compiler{ctx: c.ctx, slots: c.slots, assignments: c.assignments, literals: c.literals, budget: 1 << 18, prior: -1}
	a.out.Deadlock = c.out.Deadlock
	a.out.Variables, a.out.Strings, a.out.Composite = c.out.Variables, c.out.Strings, true
	id := a.expr(root(x), pair, 0)
	if a.effects != 0 {
		root(x).unsupported("effects in ALIAS")
	}
	var state []*p.Shape
	if c.out.Comparisons != nil {
		state = c.out.Comparisons.State
	}
	a.comparisons(state)
	a.rendering(unit)
	a.lookupRanks(unit)
	code := a.out
	c.out.Strings = code.Strings
	return &p.Alias{Code: &code, Expr: id}
}
