// Package parser constructs a lossless syntax tree. It does not load imports.
package parser

import (
	"context"
	"strings"

	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

type parser struct {
	*s.Tree
	ctx   context.Context
	pos   uint32
	depth int
}

func Parse(ctx context.Context, f *source.File) (*s.Tree, *source.Error) {
	tokens, e := scan.Scan(ctx, f, true)
	if e != nil {
		return &s.Tree{Tokens: tokens}, e
	}
	return Tokens(ctx, tokens)
}

func Tokens(ctx context.Context, t s.Tokens) (tree *s.Tree, err *source.Error) {
	tree = &s.Tree{Tokens: t, Nodes: make([]s.Node, 1, len(t.Items)+1)}
	p := parser{Tree: tree, ctx: ctx}
	// Only unwind a located parse failure. Programming errors propagate.
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			err, ok = v.(*source.Error)
			if !ok {
				panic(v)
			}
		}
	}()
	tree.Root = p.module()
	for strings.HasPrefix(p.cur(), "----") && p.Text(p.pos+1) == "MODULE" {
		tree.Companions = append(tree.Companions, p.module())
	}
	if p.cur() != "" {
		p.fail("unexpected token after module")
	}
	return
}

func (p *parser) fail(msg string) {
	panic(p.Span(p.pos).Error("syntax-error", "%s, found %q", msg, p.cur()))
}

func (p *parser) enter() {
	if p.ctx.Err() != nil {
		panic(p.Span(p.pos).Error("cancelled", "parsing cancelled"))
	}
	p.depth++
	if p.depth > 512 {
		panic(p.Span(p.pos).Error("unsupported", "nesting exceeds parser limit"))
	}
}

func (p *parser) leave() { p.depth-- }

func (p *parser) cur() string { return p.Text(p.pos) }

func (p *parser) take() uint32 {
	if p.cur() == "" {
		p.fail("unexpected end of input")
	}
	p.pos++
	return p.pos - 1
}

func (p *parser) eat(x string) bool {
	if p.cur() != x {
		return false
	}
	p.take()
	return true
}

func (p *parser) need(x string) {
	if !p.eat(x) {
		p.fail("expected " + x)
	}
}

func (p *parser) ident() uint32 {
	if !scan.Name(p.cur()) {
		p.fail("expected identifier")
	}
	switch p.cur() {
	case "MODULE", "EXTENDS", "CONSTANT", "CONSTANTS", "VARIABLE", "VARIABLES", "ASSUME", "PROVE", "THEOREM", "INSTANCE", "WITH", "EXCEPT", "THEN", "ELSE", "IN", "LET", "IF", "CASE", "PROOF", "QED", "BY", "LAMBDA", "LOCAL", "RECURSIVE", "OTHER", "NEW", "OBVIOUS", "OMITTED":
		p.fail("reserved word")
	}
	return p.take()
}

func (p *parser) node(k s.Kind, start, head uint32, kids ...s.ID) s.ID {
	n := s.Node{First: start, End: p.pos, Head: head, Kind: k}
	var prev s.ID
	for _, id := range kids {
		if id == 0 {
			continue
		}
		if prev == 0 {
			n.Child = id
		} else {
			p.Nodes[prev].Next = id
		}
		prev = id
	}
	p.Nodes = append(p.Nodes, n)
	return uint32(len(p.Nodes) - 1)
}

func (p *parser) leaf(k s.Kind, i uint32) s.ID { return p.node(k, i, i) }

func (p *parser) module() s.ID {
	p.enter()
	defer p.leave()
	a := p.pos
	if !strings.HasPrefix(p.cur(), "----") {
		p.fail("expected module header")
	}
	p.take()
	p.need("MODULE")
	name := p.ident()
	if !strings.HasPrefix(p.cur(), "----") {
		p.fail("expected module header separator")
	}
	p.take()
	var items []s.ID
	if p.eat("EXTENDS") {
		for {
			items = append(items, p.leaf(s.Extends, p.ident()))
			if !p.eat(",") {
				break
			}
		}
	}
	for !strings.HasPrefix(p.cur(), "====") {
		start := p.pos
		switch p.cur() {
		case "CONSTANT", "CONSTANTS", "VARIABLE", "VARIABLES", "RECURSIVE":
			k := s.Constant
			if strings.HasPrefix(p.cur(), "VAR") {
				k = s.Variable
			} else if p.cur() == "RECURSIVE" {
				k = s.Recursive
			}
			p.take()
			for {
				items = append(items, p.param(k))
				if !p.eat(",") {
					break
				}
			}
		case "ASSUME", "ASSUMPTION", "AXIOM", "THEOREM", "LEMMA", "COROLLARY", "PROPOSITION":
			k := s.Theorem
			if p.cur() == "ASSUME" || p.cur() == "ASSUMPTION" || p.cur() == "AXIOM" {
				k = s.Assume
			}
			h := p.take()
			if p.Text(p.pos+1) == "==" {
				h = p.ident()
				p.take()
			}
			body := p.sequent()
			var proof s.ID
			if k == s.Theorem {
				proof = p.proof()
			}
			items = append(items, p.node(k, start, h, body, proof))
		default:
			if strings.HasPrefix(p.cur(), "----") {
				if p.Text(p.pos+1) == "MODULE" {
					items = append(items, p.module())
				} else {
					p.take()
				}
				continue
			}
			local := p.eat("LOCAL")
			var id s.ID
			if p.cur() == "INSTANCE" {
				id = p.instance()
			} else {
				id = p.definition()
			}
			if local {
				id = p.node(s.Local, start, start, id)
			}
			items = append(items, id)
		}
	}
	p.take()
	return p.node(s.Module, a, name, items...)
}

func (p *parser) param(k s.Kind) s.ID {
	if k != s.Variable && p.eat("_") {
		a := p.pos
		if lo, _, _ := precedence(p.cur()); lo == 0 {
			p.fail("expected infix operator")
		}
		p.take()
		p.need("_")
		return p.node(k, a-1, a)
	}
	a := p.ident()
	if k != s.Variable && p.eat("(") {
		for {
			p.need("_")
			if !p.eat(",") {
				break
			}
		}
		p.need(")")
	}
	return p.leaf(k, a)
}

func (p *parser) definition() s.ID {
	a := p.ident()
	k := s.Definition
	head := a
	var kids []s.ID
	if s.DeclaredInfix(p.cur()) {
		kids = append(kids, p.leaf(s.Parameter, a))
		head = p.take()
		kids = append(kids, p.leaf(s.Parameter, p.ident()))
	} else if p.eat("(") {
		for {
			kids = append(kids, p.param(s.Parameter))
			if !p.eat(",") {
				break
			}
		}
		p.need(")")
	} else if p.eat("[") {
		k = s.Function
		kids = p.bounds(false)
		p.need("]")
	}
	p.need("==")
	if p.cur() == "INSTANCE" {
		kids = append(kids, p.instance())
	} else {
		kids = append(kids, p.expr(0, 0))
	}
	return p.node(k, a, head, kids...)
}

func (p *parser) instance() s.ID {
	a := p.take()
	m := p.ident()
	var sub []s.ID
	if p.eat("WITH") {
		for {
			n := p.ident()
			p.need("<-")
			sub = append(sub, p.node(s.Substitute, n, n, p.expr(0, 0)))
			if !p.eat(",") {
				break
			}
		}
	}
	return p.node(s.Instance, a, m, sub...)
}

func (p *parser) sequent() s.ID {
	p.enter()
	defer p.leave()
	a := p.pos
	if !p.eat("ASSUME") {
		return p.expr(0, 0)
	}
	var args []s.ID
	for {
		start := p.pos
		newVar := p.eat("NEW")
		switch p.cur() {
		case "STATE", "ACTION", "TEMPORAL", "CONSTANT", "VARIABLE":
			p.take()
			newVar = true
		}
		if newVar {
			n := p.param(s.Parameter)
			var domain s.ID
			if p.eat("\\in") {
				domain = p.expr(0, 0)
			}
			args = append(args, p.node(s.New, start, p.Nodes[n].Head, n, domain))
		} else {
			args = append(args, p.sequent())
		}
		if !p.eat(",") {
			break
		}
	}
	p.need("PROVE")
	args = append(args, p.expr(0, 0))
	return p.node(s.Sequent, a, a, args...)
}

func step(x string) bool {
	// The scanner keeps a complete proof marker in one token. Its label
	// and trailing period are optional. Exclude operators such as <> and <=>.
	if len(x) < 3 || x[0] != '<' {
		return false
	}
	end := strings.IndexByte(x, '>')
	if end < 2 {
		return false
	}
	level := x[1:end]
	if level == "*" || level == "+" {
		return true
	}
	return strings.Trim(level, "0123456789") == ""
}

// A definition step may omit DEFINE. Look past its formal argument list
// without consuming calls that begin an ordinary proof obligation.
func (p *parser) startsDefinition() bool {
	if !scan.Name(p.cur()) {
		return false
	}
	j := p.pos + 1
	if p.Text(j) == "(" || p.Text(j) == "[" {
		depth := 0
		for ; ; j++ {
			switch p.Text(j) {
			case "":
				return false
			case "(", "[":
				depth++
			case ")", "]":
				depth--
			}
			if depth == 0 {
				j++
				break
			}
		}
	}
	return p.Text(j) == "=="
}

func (p *parser) proof() s.ID {
	a := p.pos
	explicit := p.eat("PROOF")
	var steps []s.ID
	for {
		start := p.pos
		switch {
		case len(steps) > 0 && p.eat("PROOF"):
			if !step(p.cur()) && p.cur() != "BY" && p.cur() != "OMITTED" && p.cur() != "OBVIOUS" {
				p.fail("expected proof")
			}
		case step(p.cur()):
			p.take()
			var body []s.ID
			switch {
			case p.eat("QED"):
			case p.eat("USE"), p.eat("HIDE"):
				body = p.proofRefs()
			case p.eat("SUFFICES"):
				body = []s.ID{p.sequent()}
			case p.eat("CASE"), p.eat("HAVE"):
				body = []s.ID{p.expr(0, 0)}
			case p.eat("TAKE"):
				body = p.bounds(true)
			case p.eat("PICK"):
				body = p.bounds(true)
				p.need(":")
				body = append(body, p.expr(0, 0))
			case p.eat("DEFINE"), p.startsDefinition():
				_, column := p.Span(start).Position()
				body = append(body, p.definition())
				for p.column() > column && p.startsDefinition() {
					body = append(body, p.definition())
				}
			case p.eat("WITNESS"):
				body = append(body, p.expr(0, 0))
				for p.eat(",") {
					body = append(body, p.expr(0, 0))
				}
			default:
				body = []s.ID{p.sequent()}
			}
			steps = append(steps, p.node(s.Step, start, start, body...))
		case p.eat("BY"):
			p.eat("ONLY")
			refs := p.proofRefs()
			steps = append(steps, p.node(s.Step, start, start, refs...))
		case p.eat("OMITTED"), p.eat("OBVIOUS"):
			steps = append(steps, p.leaf(s.Step, start))
		default:
			if len(steps) == 0 {
				if explicit {
					p.fail("expected proof")
				}
				return 0
			}
			return p.node(s.Proof, a, a, steps...)
		}
	}
}

func (p *parser) proofRefs() []s.ID {
	var refs []s.ID
	definitions := false
	for {
		if p.eat("DEF") || p.eat("DEFS") {
			definitions = true
		}
		if definitions {
			a := p.pos
			var name s.ID
			if s.DeclaredInfix(p.cur()) {
				name = p.leaf(s.Ref, p.take())
			} else {
				name = p.expr(0, 0)
			}
			if k := p.Nodes[name].Kind; k != s.Ref && k != s.Qualified {
				p.fail("expected definition name")
			}
			refs = append(refs, p.node(s.ProofDef, a, a, name))
		} else if step(p.cur()) {
			refs = append(refs, p.leaf(s.Ref, p.take()))
		} else {
			refs = append(refs, p.expr(0, 0))
		}
		if !p.eat(",") && p.cur() != "DEF" && p.cur() != "DEFS" {
			break
		}
	}
	return refs
}
