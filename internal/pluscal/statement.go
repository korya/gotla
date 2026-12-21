package pluscal

import (
	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/syntax"
)

func (p *reader) sequence() []*Statement {
	var out []*Statement
	for {
		out = append(out, p.statement())
		sep := p.eat(";")
		if p.isEnd() || !p.braces && (p.cur() == "else" || p.cur() == "elsif" || p.cur() == "or") {
			return out
		}
		if !sep {
			p.fail("expected ;")
		}
	}
}

func (p *reader) branch() []*Statement {
	if !p.braces {
		return p.sequence()
	}
	if p.cur() == "{" {
		return p.block()
	}
	return []*Statement{p.statement()}
}

func (p *reader) condition(keyword string) *syntax.Tree {
	if p.braces {
		p.need("(")
	}
	cond := p.expr()
	if p.braces {
		p.need(")")
	} else {
		p.need(keyword)
	}
	return cond
}

func (p *reader) args() []*syntax.Tree {
	p.need("(")
	if p.eat(")") {
		return nil
	}
	var args []*syntax.Tree
	for {
		args = append(args, p.expr())
		if !p.eat(",") {
			break
		}
	}
	p.need(")")
	return args
}

func (p *reader) statement() *Statement {
	p.depth++
	if p.depth > 512 {
		panic(p.at().Error("unsupported", "PlusCal statement nesting exceeds parser limit"))
	}
	defer func() { p.depth-- }()
	st := &Statement{At: p.at()}
	if scan.Name(p.cur()) && p.Text(p.pos+1) == ":" {
		st.Label = p.name()
		p.need(":")
		if p.eat("-") {
			st.Modifier = Excluded
		} else if p.eat("+") {
			st.Modifier = Strong
		}
	}
	switch p.cur() {
	case "skip":
		st.Kind = Skip
		p.take()
	case "return":
		st.Kind = Return
		p.take()
	case "goto":
		st.Kind = Goto
		p.take()
		st.Name = p.name()
	case "call":
		st.Kind = Call
		p.take()
		st.Name = p.name()
		st.Args = p.args()
	case "await", "when", "assert", "print":
		switch p.take().Text() {
		case "assert":
			st.Kind = Assert
		case "print":
			st.Kind = Print
		default:
			st.Kind = Await
		}
		st.Args = []*syntax.Tree{p.expr()}
	case "if":
		st.Kind = If
		p.take()
		for {
			guard := p.condition("then")
			st.Branches = append(st.Branches, Branch{Guard: guard, Body: p.branch()})
			if p.braces || !p.eat("elsif") {
				break
			}
		}
		if p.braces && p.cur() == ";" && p.Text(p.pos+1) == "else" {
			p.take()
		}
		if p.eat("else") {
			st.Branches = append(st.Branches, Branch{Body: p.branch()})
		}
		if !p.braces {
			p.close("if")
		}
	case "while":
		st.Kind = While
		p.take()
		guard := p.condition("do")
		st.Branches = []Branch{{Guard: guard, Body: p.branch()}}
		if !p.braces {
			p.close("while")
		}
	case "either":
		st.Kind = Either
		p.take()
		for {
			st.Branches = append(st.Branches, Branch{Body: p.branch()})
			if p.braces && p.cur() == ";" && p.Text(p.pos+1) == "or" {
				p.take()
			}
			if !p.eat("or") {
				break
			}
		}
		if len(st.Branches) < 2 {
			p.fail("expected or")
		}
		if !p.braces {
			p.close("either")
		}
	case "with":
		st.Kind = With
		p.take()
		if p.braces {
			p.need("(")
		}
		for {
			st.Bindings = append(st.Bindings, p.declaration(true))
			if !p.eat(",") && !p.eat(";") {
				break
			}
		}
		if p.braces {
			p.need(")")
		} else {
			p.need("do")
		}
		st.Branches = []Branch{{Body: p.branch()}}
		if !p.braces {
			p.close("with")
		}
	default:
		if scan.Name(p.cur()) && p.Text(p.pos+1) == "(" {
			st.Kind = MacroCall
			st.Name = p.name()
			st.Args = p.args()
		} else {
			st.Kind = Assign
			for {
				target := p.expr()
				id := target.Root
				for target.Nodes[id].Kind == syntax.Index || target.Nodes[id].Kind == syntax.Select {
					id = target.First(id)
				}
				if target.Nodes[id].Kind != syntax.Ref {
					panic(target.At(id).Error("syntax-error", "invalid assignment target"))
				}
				p.need(":=")
				st.Writes = append(st.Writes, Assignment{Target: target, Value: p.expr()})
				if !p.eat("||") {
					break
				}
			}
		}
	}
	st.At.End = p.Items[p.pos-1].End
	return st
}
