package compile

import (
	"strconv"

	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

var binary = map[string]p.Op{
	"+": p.Add, "-": p.Sub, "*": p.Mul, "^": p.Exp, "%": p.Mod, `\div`: p.Div,
	"=": p.Equal, "#": p.NotEqual, "/=": p.NotEqual,
	"<": p.Less, "<=": p.LessEqual, "=<": p.LessEqual, `\leq`: p.LessEqual, ">": p.Greater, ">=": p.GreaterEqual, `\geq`: p.GreaterEqual,
	"=>": p.Implies, "<=>": p.Equivalent, `\equiv`: p.Equivalent,
	"..": p.Range, `\in`: p.Contains, `\notin`: p.Contains, `\subseteq`: p.Subset,
	`\cap`: p.Intersect, `\intersect`: p.Intersect, `\cup`: p.Union, `\union`: p.Union, `\`: p.Difference, `\X`: p.Product, `\times`: p.Product, `\o`: p.Concat,
}
var standard = map[string]p.Op{
	"PrintT": p.Print, "Print": p.PrintValue, "Cardinality": p.Size, "Append": p.Append, "Len": p.Length, "Head": p.Head, "Tail": p.Tail,
}

func (c *compiler) list(n node, op p.Op, args []int) int {
	a := len(c.out.Args)
	c.out.Args = append(c.out.Args, args...)
	return c.add(n, p.Instr{Op: op, A: a, B: len(c.out.Args)})
}
func (c *compiler) literal(n node, v settings.Literal) int {
	text := v.Text
	var x value.Word
	switch {
	case text == "":
		c.out.Composite = true
		var ids []int
		for _, item := range v.Items {
			ids = append(ids, c.literal(n, item))
		}
		return c.list(n, p.Set, ids)
	case text == "TRUE" || text == "FALSE":
		x = value.Bool(text == "TRUE")
	case text[0] == '"':
		raw, err := strconv.Unquote(text)
		if err != nil {
			n.unsupported("string escape")
		}
		x = value.String(c.intern(raw))
	case text[0] >= '0' && text[0] <= '9':
		num, err := strconv.ParseInt(text, 10, 62)
		if err != nil {
			n.unsupported("integer range")
		}
		x, _ = value.Integer(num)
	default:
		c.out.Composite = true
		x = value.Model(c.intern(text))
	}
	return c.add(n, p.Instr{Value: x})
}
func (c *compiler) expr(n node, phase mode, depth int) int {
	before := c.effects
	id := c.cached(n, phase, depth)
	if c.effects != before {
		c.out.Code[id].Effect = true
	}
	return id
}

// independent checks every branch after substitution, including lazy
// arguments. Slots allocated from firstLocal onward belong to this scope.
func independent(code []p.Instr, firstLocal int) bool {
	for _, op := range code {
		switch op.Op {
		case p.Current, p.After, p.Candidate, p.Print, p.PrintValue:
			return false
		case p.Save, p.Local:
			if op.A < firstLocal {
				return false
			}
		}
	}
	return true
}

func (c *compiler) cached(n node, phase mode, depth int) int {
	// Compile a closed, pure module constant once. The first demand, not
	// compilation, evaluates it so an unreachable error stays unreachable.
	x := c.symbol(n)
	if x == nil || x.Module == nil || x.Level != r.Constant || x.Module.Exports[x.Name] != x ||
		x.Arity != 0 || n.env != nil || n.ref().Env != nil || x.Kind != s.Definition && x.Kind != s.Constant {
		return c.expression(n, phase, depth)
	}
	if id, ok := c.fixed[x]; ok {
		return id
	}
	start, locals := len(c.out.Code), c.out.Locals
	id := c.expression(n, phase, depth)
	if c.out.Code[id].Op == p.Literal {
		return id
	}
	if !independent(c.out.Code[start:], locals) {
		return id
	}
	if c.fixed == nil {
		c.fixed = map[*r.Symbol]int{}
	}
	ref := c.add(n, p.Instr{Op: p.Fixed, A: id, B: c.out.Fixed})
	c.out.Fixed++
	c.fixed[x] = ref
	return ref
}

func (c *compiler) infiniteDomain(n node) bool {
	if n.kind() == s.Literal {
		return n.name() == "STRING"
	}
	x := c.symbol(n)
	if x == nil || x.Module != nil || x.Name != "Nat" && x.Name != "Int" {
		return false
	}
	_, assigned := c.assignments[x]
	return !assigned
}

func (c *compiler) natDifference(n node, depth int) bool {
	if n.kind() != s.Binary || n.name() != "\\" {
		return false
	}
	base := c.resolve(n.first(), depth+1)
	return base.name() == "Nat" && c.infiniteDomain(base)
}

// Lower finiteness in the scope of the inspected expression. Infinite
// domains can answer this question even though they have no runtime value.
func (c *compiler) finiteness(call, arg node, phase mode, depth int) int {
	n := c.resolve(arg, depth)
	if c.infiniteDomain(n) {
		return c.add(call, p.Instr{Value: value.False})
	}
	switch n.kind() {
	case s.If:
		cond := n.first()
		return c.list(n, p.Conditional, []int{
			c.expr(cond, phase, depth+1),
			c.finiteness(call, cond.next(), phase, depth+1),
			c.finiteness(call, n.last(), phase, depth+1),
		})
	case s.Unary:
		if n.name() == "SUBSET" {
			return c.finiteness(call, n.first(), phase, depth+1)
		}
	case s.Call:
		if c.sequenceCall(n) {
			if c.infiniteDomain(c.resolve(n.last(), depth+1)) {
				return c.add(call, p.Instr{Value: value.False})
			}
			return c.add(call, p.Instr{Op: p.IsFiniteSeq, A: c.expr(n.last(), phase, depth+1)})
		}
	}
	return c.add(call, p.Instr{Op: p.IsFiniteSet, A: c.expr(arg, phase, depth)})
}

func (c *compiler) expression(n node, phase mode, depth int) int {
	n = c.resolve(n, depth)
	a := n.first()
	sub := func(v node) int { return c.expr(v, phase, depth+1) }
	many := func(v node) []int {
		var out []int
		for ; v.i != 0; v = v.next() {
			out = append(out, sub(v))
		}
		return out
	}
	keyFor := func(field node) int { return c.add(field, p.Instr{Value: value.String(c.intern(field.name()))}) }
	switch n.kind() {
	case s.Ref, s.Qualified, s.Variable, s.Constant, s.Definition:
		x := c.symbol(n)
		if x == nil {
			n.unsupported(n.name())
		}
		if b, ok := c.bindings[key{x.Module, x.ID}]; ok {
			if b.expr < 0 {
				return c.add(n, p.Instr{Op: p.Local, A: b.slot})
			}
			if c.out.Code[b.expr].Effect {
				c.effects++
			}
			ins := p.Instr{Op: p.Save, A: b.slot, B: b.expr}
			if phase == post && b.phase != post || phase == seed && b.phase == transition {
				// A substituted state expression must be demanded in the post-state.
				if b.target >= 0 {
					op := p.After
					if phase == seed {
						op = p.Candidate
					}
					return c.add(n, p.Instr{Op: op, A: b.target})
				}
				ins.Value = 1
				c.out.PostArgs = true
			}
			return c.add(n, ins)
		}
		if a, ok := c.assignments[x]; ok && a.Setting.Literal != nil {
			return c.literal(n, *a.Setting.Literal)
		}
		slot, ok := c.variable(n)
		if !ok {
			n.unsupported(n.name())
		}
		op := p.Current
		if phase == seed {
			op = p.Candidate
		}
		if phase == post {
			op = p.After
		}
		return c.add(n, p.Instr{Op: op, A: slot})
	case s.Literal:
		switch n.name() {
		case "@":
			if c.prior < 0 {
				n.unsupported("@")
			}
			return c.add(n, p.Instr{Op: p.Local, A: c.prior})
		case "BOOLEAN":
			return c.literal(n, settings.Literal{Items: []settings.Literal{{Text: "FALSE"}, {Text: "TRUE"}}})
		case "STRING":
			n.unsupported("STRING enumeration")
		}
		return c.literal(n, settings.Literal{Text: n.name()})
	case s.Call:
		x := a.ref().Target
		if x == nil {
			n.unsupported("unresolved call")
		}
		if x.Module != nil || c.assignments[x].Replacement != nil {
			return c.scope(n, phase, depth, false)
		}
		if x.Name == "IsFiniteSet" {
			return c.finiteness(n, a.next(), phase, depth+1)
		}
		op := standard[x.Name]
		if op == 0 {
			n.unsupported(x.Name)
		}
		if op == p.Print || op == p.PrintValue {
			c.effects++
			c.out.Effects = true
		} else {
			c.out.Composite = true
		}
		args := many(a.next())
		ins := p.Instr{Op: op, A: args[0]}
		if len(args) > 1 {
			ins.B = args[1]
		}
		return c.add(n, ins)
	case s.Subexpression:
		// The statement selector of a theorem denotes its formula. A
		// sequent with NEW bindings cannot be evaluated as a predicate.
		if n.name() == ":" && a.kind() == s.Ref {
			if x := c.symbol(a); x != nil && x.Kind == s.Theorem && x.Module.Unit.Tree.Nodes[x.Module.Unit.Tree.First(x.ID)].Kind != s.Sequent {
				return sub(a)
			}
		}
		// Numeric selectors are one-based in a bulleted list. Restrict
		// them to lists where the selection introduces no new binders.
		if index, err := strconv.Atoi(n.name()); err == nil && index > 0 {
			list := c.resolve(a, depth+1)
			if list.kind() == s.List {
				for child := list.first(); child.i != 0; child = child.next() {
					index--
					if index == 0 {
						return sub(child)
					}
				}
			}
		}
		n.unsupported("subexpression selector")
	case s.Let:
		return c.scope(n, phase, depth, false)
	case s.Unary:
		switch n.name() {
		case "'":
			if phase == pair {
				return c.expr(a, post, depth+1)
			}
			if phase != transition {
				n.unsupported("prime")
			}
			return c.expr(a, seed, depth+1)
		case "UNCHANGED":
			if phase != pair {
				n.unsupported("UNCHANGED expression")
			}
			return c.add(n, p.Instr{Op: p.Equal, A: sub(a), B: c.expr(a, post, depth+1)})
		case "-":
			return c.add(n, p.Instr{Op: p.Sub, A: c.add(n, p.Instr{}), B: sub(a)})
		case "~", `\neg`, `\lnot`:
			return c.add(n, p.Instr{Op: p.Not, A: sub(a)})
		case "SUBSET", "DOMAIN", "UNION":
			c.out.Composite = true
			return c.add(n, p.Instr{Op: map[string]p.Op{"SUBSET": p.Power, "DOMAIN": p.Domain, "UNION": p.BigUnion}[n.name()], A: sub(a)})
		}
	case s.Action:
		if n.name() != "[" || phase != pair {
			n.unsupported("action")
		}
		act := sub(a)
		v := a.next()
		same := c.add(v, p.Instr{Op: p.Equal, A: sub(v), B: c.expr(v, post, depth+1)})
		return c.list(n, p.Or, []int{act, same})
	case s.Binary, s.List:
		if n.kind() == s.Binary && n.ref().Target != nil {
			return c.scope(n, phase, depth, false)
		}
		switch n.name() {
		case `/\`:
			return c.list(n, p.And, many(a))
		case `\/`:
			return c.list(n, p.Or, many(a))
		case `\in`, `\notin`, `\subseteq`:
			rhs := c.resolve(a.next(), depth+1)
			ins := p.Instr{Op: binary[n.name()], A: sub(a)}
			test, seq := c.sequenceTest(rhs, ins.Op == p.Subset, phase, depth+1)
			switch {
			case seq:
				ins.Op, ins.B = p.InSequence, test
			case ins.Op == p.Subset:
				c.out.Composite = true
				switch {
				case c.infiniteDomain(rhs) && rhs.name() == "Nat":
					ins.Op = p.SubsetNat
				case c.infiniteDomain(rhs) && rhs.name() == "Int":
					ins.Op = p.SubsetInt
				case c.natDifference(rhs, depth):
					ins.Op = p.SubsetNatExcept
					ins.B = sub(rhs.last())
				default:
					ins.B = sub(a.next())
				}
			case rhs.name() == "BOOLEAN":
				ins.Op = p.Boolean
			case rhs.name() == "Nat" && c.infiniteDomain(rhs):
				ins.Op = p.InNat
			case rhs.name() == "Int" && c.infiniteDomain(rhs):
				ins.Op = p.InInt
			default:
				if c.natDifference(rhs, depth) && rhs.last().kind() == s.Set {
					for _, item := range children(rhs.last()) {
						if item.kind() != s.Literal {
							rhs.unsupported("Nat exclusion")
						}
					}
					ins.Op = p.NatExcept
					ins.B = sub(rhs.last())
				} else {
					ins.B = sub(rhs)
				}
			}
			id := c.add(n, ins)
			if n.name() == `\notin` {
				return c.add(n, p.Instr{Op: p.Not, A: id})
			}
			return id
		}
		op := binary[n.name()]
		if op == 0 {
			n.unsupported(n.name())
		}
		if op >= p.Range {
			c.out.Composite = true
		}
		return c.add(n, p.Instr{Op: op, A: sub(a), B: sub(a.next())})
	case s.If:
		return c.list(n, p.Conditional, many(a))
	case s.Case:
		var args []int
		fallback := -1
		for v := a; v.i != 0; v = v.next() {
			if v.name() == "OTHER" {
				fallback = sub(v.last())
			} else {
				args = append(args, sub(v.first()), sub(v.last()))
			}
		}
		if fallback >= 0 {
			args = append(args, fallback)
		}
		return c.list(n, p.Conditional, args)
	case s.Set, s.Tuple:
		c.out.Composite = true
		op := p.Set
		if n.kind() == s.Tuple {
			op = p.Tuple
		}
		return c.list(n, op, many(a))
	case s.Record:
		c.out.Composite = true
		op := p.Record
		if a.tree().Text(a.tree().Nodes[a.i].Head+1) == ":" {
			op = p.RecordSpace
		}
		var args []int
		for f := a; f.i != 0; f = f.next() {
			args = append(args, keyFor(f), sub(f.first()))
		}
		return c.list(n, op, args)
	case s.FunctionSet:
		c.out.Composite = true
		return c.add(n, p.Instr{Op: p.FunctionSpace, A: sub(a), B: sub(a.next())})
	case s.Quantifier, s.Function, s.Filter, s.Image:
		return c.bound(n, phase, depth, false)
	case s.Select:
		c.out.Composite = true
		return c.add(n, p.Instr{Op: p.Apply, A: sub(a), B: keyFor(n)})
	case s.Index:
		c.out.Composite = true
		if a.next().i == 0 {
			return sub(a)
		}
		args := many(a.next())
		key := args[0]
		if len(args) > 1 {
			key = c.list(n, p.Tuple, args)
		}
		return c.add(n, p.Instr{Op: p.Apply, A: sub(a), B: key})
	case s.Update:
		c.out.Composite = true
		base := sub(a)
		for path := a.next(); path.i != 0; path = path.next() {
			last := path.last()
			ids := []int{base}
			for j := path.first(); j.i != last.i; j = j.next() {
				if j.kind() == s.Field {
					ids = append(ids, keyFor(j))
				} else {
					args := many(j.first())
					key := args[0]
					if len(args) > 1 {
						key = c.list(j, p.Tuple, args)
					}
					ids = append(ids, key)
				}
			}
			old := c.prior
			c.prior = c.local()
			ids = append(ids, c.prior, sub(last))
			c.prior = old
			base = c.list(path, p.Update, ids)
		}
		return base
	}
	n.unsupported(n.name())
	return 0
}
