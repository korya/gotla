// Package compile lowers the reachable safety fragment to scalar instructions.
package compile

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/model"
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

type compiler struct {
	ctx      context.Context
	out      p.Program
	slots    map[*r.Symbol]int
	budget   int
	literals map[string]uint32
}

type node struct {
	m *r.Module
	i s.ID
}

func (n node) tree() *s.Tree   { return n.m.Unit.Tree }
func (n node) at() source.Span { return n.tree().At(n.i) }
func (n node) kind() s.Kind    { return n.tree().Nodes[n.i].Kind }
func (n node) name() string    { return n.tree().Name(n.i) }
func (n node) first() node     { return node{n.m, n.tree().First(n.i)} }
func (n node) next() node      { return node{n.m, n.tree().Next(n.i)} }
func (n node) unsupported(reason string) {
	panic(n.at().Error("unsupported", "unsupported:%s", reason))
}

func root(x r.Expr) node {
	n := node{x.Module, x.ID}
	if x.Env != nil {
		n.unsupported("instance substitution")
	}
	return n
}

// Follow grouping and nullary definitions without carrying source buffers
// across the compilation boundary. Bound expansion even for an acyclic DAG.
func (c *compiler) resolve(n node, depth int) node {
	for hops := 0; ; hops++ {
		c.budget--
		if c.budget < 0 || hops > 256 || depth > 256 {
			n.unsupported("expression expansion limit")
		}
		if c.ctx.Err() != nil {
			panic(c.ctx.Err())
		}
		switch n.kind() {
		case s.Group:
			n = n.first()
		case s.Ref:
			ref := n.m.Refs[n.i]
			x := ref.Target
			if ref.Env != nil {
				n.unsupported("instance substitution")
			}
			if x == nil || x.Kind != s.Definition || x.Module == nil {
				return n
			}
			n = node{x.Module, x.Module.Unit.Tree.Last(x.ID)}
		default:
			return n
		}
	}
}

func (c *compiler) variable(n node) (int, bool) {
	if n.kind() != s.Ref {
		return 0, false
	}
	slot, ok := c.slots[n.m.Refs[n.i].Target]
	return slot, ok
}

func (c *compiler) add(n node, i p.Instr) int {
	id := len(c.out.Code)
	c.out.Code = append(c.out.Code, i)
	c.out.Locations = append(c.out.Locations, n.at().Location())
	return id
}

type mode int

const (
	predicate mode = iota
	seed
	transition
)

func (c *compiler) expr(n node, phase mode, depth int) int {
	n = c.resolve(n, depth)
	a := n.first()
	var i p.Instr
	if n.kind() == s.Binary || n.kind() == s.List {
		if n.name() == `/\` || n.name() == `\/` {
			op := p.And
			if n.name() == `\/` {
				op = p.Or
			}
			var args []int
			for j := a; j.i != 0; j = j.next() {
				args = append(args, c.expr(j, phase, depth+1))
			}
			first := len(c.out.Args)
			c.out.Args = append(c.out.Args, args...)
			return c.add(n, p.Instr{Op: op, A: first, B: len(c.out.Args)})
		}
	}
	switch n.kind() {
	case s.Ref:
		slot, ok := c.variable(n)
		if !ok {
			n.unsupported(n.name())
		}
		i.Op = p.Current
		if phase == seed {
			i.Op = p.Candidate
		}
		i.A = slot
	case s.Literal:
		switch text := n.name(); {
		case text == "TRUE" || text == "FALSE":
			i.Value = value.Bool(text == "TRUE")
		case strings.HasPrefix(text, `"`):
			literal, err := strconv.Unquote(text)
			if err != nil {
				n.unsupported("string escape")
			}
			if c.literals == nil {
				c.literals = map[string]uint32{}
			}
			id, ok := c.literals[literal]
			if !ok {
				id = uint32(len(c.out.Strings))
				literal = strings.Clone(literal)
				c.literals[literal] = id
				c.out.Strings = append(c.out.Strings, literal)
			}
			i.Value = value.String(id)
		default:
			v, err := strconv.ParseInt(n.name(), 10, 62)
			if err != nil {
				n.unsupported(n.name())
			}
			i.Value, _ = value.Integer(v)
		}
	case s.Unary:
		if n.name() == "~" || n.name() == `\neg` {
			return c.add(n, p.Instr{Op: p.Not, A: c.expr(a, phase, depth+1)})
		}
		if n.name() != "'" || phase != transition {
			n.unsupported(n.name())
		}
		slot, ok := c.variable(c.resolve(a, depth+1))
		if !ok {
			n.unsupported("primed expression")
		}
		i.Op = p.Candidate
		i.A = slot
	case s.Binary:
		switch n.name() {
		case `\in`:
			rhs := c.resolve(a.next(), depth+1)
			if rhs.kind() != s.Literal || rhs.name() != "BOOLEAN" {
				n.unsupported("membership")
			}
			return c.add(n, p.Instr{Op: p.Boolean, A: c.expr(a, phase, depth+1)})
		case "+":
			i.Op = p.Add
		case "%":
			i.Op = p.Mod
		case "=":
			i.Op = p.Equal
		case "<":
			i.Op = p.Less
		case "<=":
			i.Op = p.LessEqual
		case ">":
			i.Op = p.Greater
		case ">=":
			i.Op = p.GreaterEqual
		default:
			n.unsupported(n.name())
		}
		i.A = c.expr(a, phase, depth+1)
		i.B = c.expr(a.next(), phase, depth+1)
	default:
		n.unsupported(n.name())
	}
	return c.add(n, i)
}

func (c *compiler) emit(i p.Instr) int {
	pc := len(c.out.Flow)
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
	n = c.resolve(n, depth)
	list := []node{n}
	if n.kind() == s.Tuple {
		list = children(n)
	}
	seen := make(map[int]bool)
	out := make([]int, 0, len(list))
	for _, item := range list {
		slot, ok := c.variable(c.resolve(item, depth+1))
		if !ok || seen[slot] {
			item.unsupported("variable tuple")
		}
		seen[slot] = true
		out = append(out, slot)
	}
	return out
}

func (c *compiler) action(n node, phase mode, depth int) {
	n = c.resolve(n, depth)
	a := n.first()
	if n.kind() == s.Unary && n.name() == "UNCHANGED" && phase == transition {
		for _, slot := range c.variables(a, depth+1) {
			c.emit(p.Instr{Op: p.Bind, A: slot, B: c.add(n, p.Instr{Op: p.Current, A: slot})})
		}
		return
	}
	if n.kind() == s.List || n.kind() == s.Binary {
		switch n.name() {
		case `/\`:
			for j := a; j.i != 0; j = j.next() {
				c.action(j, phase, depth+1)
			}
			return
		case `\/`:
			c.alternatives(children(n), func(branch node) {
				if phase == transition && branch.kind() == s.Ref {
					target := c.resolve(branch, depth+1)
					id := len(c.out.Steps)
					c.out.Steps = append(c.out.Steps, p.Step{Name: strings.Clone(branch.name()), At: target.at().Location()})
					c.emit(p.Instr{Op: p.Mark, A: id})
				}
				c.action(branch, phase, depth+1)
			})
			return
		case "=", `\in`:
			lhs := c.resolve(a, depth+1)
			if phase == seed || lhs.kind() == s.Unary && lhs.name() == "'" {
				if phase == transition {
					lhs = c.resolve(lhs.first(), depth+1)
				}
				if slot, ok := c.variable(lhs); ok {
					if n.name() == "=" {
						c.emit(p.Instr{Op: p.Bind, A: slot, B: c.expr(a.next(), phase, depth+1)})
					} else {
						c.choices(slot, c.resolve(a.next(), depth+1), phase, depth)
					}
					return
				}
			}
		}
	}
	c.emit(p.Instr{Op: p.Guard, B: c.expr(n, phase, depth+1)})
}

func (c *compiler) choices(slot int, rhs node, phase mode, depth int) {
	switch {
	case rhs.name() == "Nat":
		rhs.unsupported("Nat enumeration")
	case rhs.kind() == s.Literal && rhs.name() == "BOOLEAN":
		split := c.emit(p.Instr{Op: p.Split})
		c.emit(p.Instr{Op: p.Bind, A: slot, B: c.add(rhs, p.Instr{Value: value.False})})
		jump := c.emit(p.Instr{Op: p.Jump})
		c.out.Flow[split].A = len(c.out.Flow)
		c.emit(p.Instr{Op: p.Bind, A: slot, B: c.add(rhs, p.Instr{Value: value.True})})
		c.out.Flow[jump].A = len(c.out.Flow)
	case rhs.kind() == s.Set:
		items := children(rhs)
		if len(items) == 0 {
			c.emit(p.Instr{Op: p.Guard, B: c.add(rhs, p.Instr{Value: value.False})})
			return
		}
		c.alternatives(items, func(item node) {
			if item.kind() != s.Literal {
				item.unsupported("nonliteral choice")
			}
			c.emit(p.Instr{Op: p.Bind, A: slot, B: c.expr(item, phase, depth+1)})
		})
	default:
		rhs.unsupported("enumeration")
	}
}

func (c *compiler) behavior(ob model.Obligation, phase mode) int {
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
	start := len(c.out.Flow)
	c.out.Steps = append(c.out.Steps, p.Step{Name: strings.Clone(name), At: n.at().Location()})
	c.action(n, phase, 0)
	c.emit(p.Instr{Op: p.Emit})
	return start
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
	if len(m.Assignments) > 0 {
		panic(m.Assignments[0].Setting.At.Error("unsupported", "unsupported:configuration assignment"))
	}
	if len(m.Constraints) > 0 {
		root(m.Constraints[0].Expr).unsupported("constraint")
	}
	for _, x := range m.Assumptions {
		c.out.Assumptions = append(c.out.Assumptions, p.Rule{Expr: c.expr(root(x), predicate, 0)})
	}
	var init, next *model.Obligation
	for j := range m.Behavior {
		ob := &m.Behavior[j]
		switch ob.Kind {
		case "initial":
			if init != nil {
				root(ob.Expr).unsupported("multiple initial predicates")
			}
			init = ob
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
	seen := map[string]bool{}
	for _, ob := range m.Obligations {
		n := root(ob.Expr)
		if seen[ob.Request.Name] {
			n.unsupported("composite property")
		}
		seen[ob.Request.Name] = true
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
		case n.m.Levels[n.i] == r.Constant:
			c.out.Constants = append(c.out.Constants, rule)
		default:
			c.out.Invariants = append(c.out.Invariants, rule)
		}
	}
	c.out.Init = c.behavior(*init, seed)
	c.out.Next = c.behavior(*next, transition)
}

// Lower reports only expected compilation failures. Programmer errors propagate.
func Lower(ctx context.Context, m *model.Model) (out *p.Program, err error) {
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
	c := compiler{ctx: ctx, slots: make(map[*r.Symbol]int), budget: 1 << 18}
	c.build(m)
	// A pointer into c would keep its symbol table and the entire source
	// graph alive for the duration of the search.
	code := c.out
	return &code, nil
}
