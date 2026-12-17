package parser

import (
	"strings"

	"github.com/korya/gotla/internal/scan"
	s "github.com/korya/gotla/internal/syntax"
)

// Operator precedence intervals follow SANY. Overlap requires parentheses
// except for a chain of the same associative operator.
func precedence(x string) (low, high int, left bool) {
	switch x {
	case "=>":
		return 1, 1, false
	case "~>", "<=>", "\\equiv", "-+->":
		return 2, 2, false
	case "/\\", "\\/", "\\land", "\\lor":
		return 3, 3, true
	case "=", "/=", "#", "<", ">", "<=", ">=", "=<", "\\leq", "\\geq", "\\in", "\\notin", "\\subseteq", "\\supseteq", "\\prec", "\\succ", "\\preceq":
		return 5, 5, false
	case "\\cdot":
		return 5, 14, true
	case ":>":
		return 7, 7, false
	case "@@":
		return 6, 6, true
	case "\\":
		return 8, 8, false
	case "\\cap", "\\cup", "\\union", "\\intersect":
		return 8, 8, true
	case "..", "...":
		return 9, 9, false
	case "|":
		return 10, 11, true
	case "+", "++":
		return 10, 10, true
	case "\\X", "\\times":
		return 10, 13, true
	case "-", "(-)":
		return 11, 11, true
	case "\\o", "\\circ", "*", "**", "&", "%", "\\div":
		return 13, 13, true
	case "/":
		return 13, 13, false
	case "^", "^^":
		return 14, 14, false
	case "'", "^+", "^*", "^#":
		return 15, 15, false
	case "[":
		return 16, 16, true
	case ".":
		return 17, 17, true
	}
	return 0, 0, false
}

// Compare operators without changing the spelling stored in the syntax tree.
func sameOperator(a, b string) bool {
	return a == b ||
		(a == `\cap` || a == `\intersect`) && (b == `\cap` || b == `\intersect`) ||
		(a == `\cup` || a == `\union`) && (b == `\cup` || b == `\union`) ||
		(a == `\o` || a == `\circ`) && (b == `\o` || b == `\circ`) ||
		(a == `\X` || a == `\times`) && (b == `\X` || b == `\times`)
}

func (p *parser) column() int { _, c := p.Span(p.pos).Position(); return c }

func (p *parser) expr(min, indent int) s.ID {
	p.enter()
	defer p.leave()
	a := p.pos
	x := p.atom(indent)
	for {
		op := p.cur()
		lo, hi, left := precedence(op)
		if lo == 0 || lo < min || indent > 0 && p.column() <= indent {
			break
		}
		if p.Nodes[x].Kind == s.Binary {
			prev := p.Name(x)
			low, high, _ := precedence(prev)
			if lo <= high && hi >= low && !(left && sameOperator(op, prev)) {
				p.fail("conflicting operator precedence")
			}
		}
		h := p.take()
		switch op {
		case "[":
			args := p.sequence("]")
			x = p.node(s.Index, a, h, append([]s.ID{x}, args...)...)
		case ".":
			field := p.ident()
			x = p.node(s.Select, a, field, x)
		case "'", "^+", "^*", "^#":
			x = p.node(s.Unary, a, h, x)
		default:
			y := p.expr(hi+1, indent)
			x = p.node(s.Binary, a, h, x, y)
		}
	}
	return x
}

func (p *parser) sequence(end string) []s.ID {
	var args []s.ID
	for {
		if lo, _, _ := precedence(p.cur()); end == ")" && lo != 0 && (p.Text(p.pos+1) == "," || p.Text(p.pos+1) == ")") {
			args = append(args, p.leaf(s.Ref, p.take()))
		} else {
			args = append(args, p.expr(0, 0))
		}
		if !p.eat(",") {
			break
		}
	}
	p.need(end)
	return args
}

func (p *parser) atom(indent int) s.ID {
	a := p.pos
	op := p.cur()
	switch op {
	case "/\\", "\\/":
		col := p.column()
		var kids []s.ID
		for p.cur() == op && p.column() == col {
			p.take()
			kids = append(kids, p.expr(0, col))
		}
		return p.node(s.List, a, a, kids...)
	case "(":
		p.take()
		x := p.expr(0, 0)
		p.need(")")
		return p.node(s.Group, a, a, x)
	case "IF":
		p.take()
		cond := p.expr(0, indent)
		p.need("THEN")
		yes := p.expr(0, indent)
		p.need("ELSE")
		return p.node(s.If, a, a, cond, yes, p.expr(0, indent))
	case "CASE":
		p.take()
		var args []s.ID
		for {
			start := p.pos
			var when s.ID
			if !p.eat("OTHER") {
				when = p.expr(0, indent)
			}
			p.need("->")
			args = append(args, p.node(s.Arm, start, start, when, p.expr(0, indent)))
			if !p.eat("[]") {
				break
			}
		}
		return p.node(s.Case, a, a, args...)
	case "LET":
		p.take()
		var defs []s.ID
		for {
			if p.eat("RECURSIVE") {
				defs = append(defs, p.param(s.Recursive))
				for p.eat(",") {
					defs = append(defs, p.param(s.Recursive))
				}
				continue
			}
			defs = append(defs, p.definition())
			if p.eat("IN") {
				break
			}
		}
		defs = append(defs, p.expr(0, indent))
		return p.node(s.Let, a, a, defs...)
	case "LAMBDA":
		p.take()
		var args []s.ID
		for {
			args = append(args, p.leaf(s.Parameter, p.ident()))
			if !p.eat(",") {
				break
			}
		}
		p.need(":")
		return p.node(s.Lambda, a, a, append(args, p.expr(0, indent))...)
	case "\\A", "\\E", "\\AA", "\\EE", "CHOOSE":
		p.take()
		args := p.bounds(true)
		p.need(":")
		args = append(args, p.expr(0, indent))
		return p.node(s.Quantifier, a, a, args...)
	case "<<":
		p.take()
		var kids []s.ID
		if !p.eat(">>") {
			kids = p.sequence(">>")
		}
		if p.eat("_") {
			if len(kids) != 1 {
				p.fail("expected one action")
			}
			return p.node(s.Action, a, a, kids[0], p.expr(15, indent))
		}
		return p.node(s.Tuple, a, a, kids...)
	case "[":
		return p.bracket(indent)
	case "{":
		p.take()
		if p.eat("}") {
			return p.leaf(s.Set, a)
		}
		first := p.expr(0, 0)
		if p.eat(":") {
			if p.Nodes[first].Kind == s.Binary && p.Name(first) == "\\in" {
				body := p.expr(0, 0)
				p.need("}")
				return p.node(s.Filter, a, a, first, body)
			}
			args := p.bounds(false)
			p.need("}")
			return p.node(s.Image, a, a, append([]s.ID{first}, args...)...)
		}
		args := []s.ID{first}
		for p.eat(",") {
			args = append(args, p.expr(0, 0))
		}
		p.need("}")
		return p.node(s.Set, a, a, args...)
	case "~", "\\neg", "\\lnot", "<>", "[]", "ENABLED", "UNCHANGED", "SUBSET", "DOMAIN", "UNION", "-":
		p.take()
		floor := 4
		switch op {
		case "SUBSET", "DOMAIN", "UNION":
			floor = 14
		case "-":
			floor = 13
		}
		return p.node(s.Unary, a, a, p.expr(floor, indent))
	case "WF_", "SF_":
		p.take()
		var v s.ID
		if scan.Name(p.cur()) {
			// The opening parenthesis belongs to the action, not the
			// subscript, even after a qualified name such as R!vars.
			start := p.pos
			v = p.leaf(s.Ref, p.ident())
			for p.eat("!") {
				v = p.node(s.Qualified, start, p.ident(), v)
			}
		} else {
			p.enter()
			v = p.atom(indent)
			p.leave()
		}
		p.need("(")
		action := p.expr(0, 0)
		p.need(")")
		return p.node(s.Fair, a, a, v, action)
	case "@", "TRUE", "FALSE", "BOOLEAN", "STRING":
		return p.leaf(s.Literal, p.take())
	}
	if strings.HasPrefix(op, "\"") || op != "" && strings.Trim(op, "0123456789") == "" {
		return p.leaf(s.Literal, p.take())
	}
	if step(op) && !strings.HasSuffix(op, ".") && !strings.HasSuffix(op, ">") {
		return p.leaf(s.Ref, p.take())
	}
	name := p.ident()
	if p.eat("::") {
		return p.node(s.Label, a, a, p.expr(0, indent))
	}
	x := p.leaf(s.Ref, name)
	for {
		if p.eat("(") {
			args := p.sequence(")")
			x = p.node(s.Call, a, name, append([]s.ID{x}, args...)...)
		}
		if !p.eat("!") {
			return x
		}
		switch selector := p.cur(); {
		case selector == "(":
			h := p.take()
			x = p.node(s.Subexpression, a, h, append([]s.ID{x}, p.sequence(")")...)...)
		case selector == ":" || selector != "" && strings.Trim(selector, "0123456789") == "":
			x = p.node(s.Subexpression, a, p.take(), x)
		default:
			name = p.ident()
			x = p.node(s.Qualified, a, name, x)
		}
	}
}

func (p *parser) bounds(unbounded bool) []s.ID {
	var groups []s.ID
	for {
		a := p.pos
		var names []s.ID
		tuple := p.eat("<<")
		for {
			names = append(names, p.leaf(s.Parameter, p.ident()))
			if !p.eat(",") {
				break
			}
		}
		if tuple {
			p.need(">>")
		}
		if !unbounded || p.cur() == "\\in" {
			p.need("\\in")
			names = append(names, p.expr(0, 0))
		}
		groups = append(groups, p.node(s.Bound, a, a, names...))
		if !p.eat(",") {
			break
		}
	}
	return groups
}

func (p *parser) bracket(indent int) s.ID {
	a := p.take()
	if scan.Name(p.cur()) && (p.Text(p.pos+1) == "|->" || p.Text(p.pos+1) == ":") {
		sep := p.Text(p.pos + 1)
		var fields []s.ID
		for {
			key := p.ident()
			p.need(sep)
			fields = append(fields, p.node(s.Field, key, key, p.expr(0, 0)))
			if !p.eat(",") {
				break
			}
		}
		p.need("]")
		return p.node(s.Record, a, a, fields...)
	}
	// Distinguish a function constructor from a bracketed action.
	i := p.pos
	if p.Text(i) == "<<" {
		i++
	}
	for scan.Name(p.Text(i)) && p.Text(i+1) == "," {
		i += 2
	}
	if scan.Name(p.Text(i)) {
		i++
		if p.Text(i) == ">>" {
			i++
		}
	}
	if p.Text(i) == "\\in" {
		start := p.pos
		size := len(p.Nodes)
		args := p.bounds(false)
		if p.eat("|->") {
			args = append(args, p.expr(0, 0))
			p.need("]")
			return p.node(s.Function, a, a, args...)
		}
		p.pos = start
		p.Nodes = p.Nodes[:size]
	}
	x := p.expr(0, 0)
	if p.eat("->") {
		y := p.expr(0, 0)
		p.need("]")
		return p.node(s.FunctionSet, a, a, x, y)
	}
	if p.eat("EXCEPT") {
		args := []s.ID{x}
		for {
			h := p.pos
			p.need("!")
			var path []s.ID
			for p.cur() == "[" || p.cur() == "." {
				j := p.take()
				if p.Text(j) == "[" {
					path = append(path, p.node(s.Index, j, j, p.sequence("]")...))
				} else {
					path = append(path, p.leaf(s.Field, p.ident()))
				}
			}
			if len(path) == 0 {
				p.fail("expected update path")
			}
			p.need("=")
			path = append(path, p.expr(0, 0))
			args = append(args, p.node(s.Path, h, h, path...))
			if !p.eat(",") {
				break
			}
		}
		p.need("]")
		return p.node(s.Update, a, a, args...)
	}
	p.need("]")
	p.need("_")
	return p.node(s.Action, a, a, x, p.expr(15, indent))
}
