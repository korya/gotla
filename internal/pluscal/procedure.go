package pluscal

import (
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/source"
)

func (c *compiler) fields(r *Routine) []string {
	var fields []string
	for _, d := range r.Locals {
		fields = append(fields, c.Names[d.Name])
	}
	for _, p := range r.Params {
		fields = append(fields, c.Names[p])
	}
	return fields
}

func (c *compiler) pop(at source.Span, w writes) []clause {
	var terms []clause
	for _, name := range c.fields(c.owner) {
		terms = append(terms, c.assign(at, name, "Head(stack"+c.access("stack")+")."+name, w))
	}
	return terms
}

func (c *compiler) restore(at source.Span, w writes) clause {
	stack := "stack" + c.access("stack")
	terms := []clause{c.assign(at, "pc", "Head("+stack+").pc", w)}
	terms = append(terms, c.pop(at, w)...)
	terms = append(terms, c.assign(at, "stack", "Tail("+stack+")", w))
	return conjunction(at, terms)
}

func (c *compiler) call(s *Step, exit string, tail bool, w writes) clause {
	at := s.Source.At
	r := s.Callee
	var terms []clause
	var args []string
	for _, arg := range s.Source.Args {
		args = append(args, c.expr(s.Frame, arg, w))
	}
	// A tail call reuses its caller's return address. For self recursion
	// retain the frame intact. For a different callee replace the top frame.
	if !tail || r != c.owner {
		stack := "stack" + c.access("stack")
		pc := strconv.Quote(exit)
		if tail {
			// Java restores only the outgoing locals on a cross-procedure
			// tail call. The outgoing parameters retain their current values.
			for _, d := range c.owner.Locals {
				n := c.Names[d.Name]
				terms = append(terms, c.assign(at, n, "Head("+stack+")."+n, w))
			}
			pc = "Head(" + stack + ").pc"
			stack = "Tail(" + stack + ")"
		}
		fields := []string{"procedure |-> " + strconv.Quote(r.Name.Text()), "pc |-> " + pc}
		for _, name := range c.fields(r) {
			fields = append(fields, name+" |-> "+name+c.access(name))
		}
		record := "<<[" + strings.Join(fields, ", ") + "]>> \\o " + stack
		terms = append(terms, c.assign(at, "stack", record, w))
	}
	for i, p := range r.Params {
		terms = append(terms, c.assign(at, c.Names[p], args[i], w))
	}
	for _, d := range r.Locals {
		if d.In {
			problem(d.Name, "procedure local requires a deterministic initializer")
		}
		terms = append(terms, c.assign(at, c.Names[d.Name], c.initial(c.Frames[r], d, w), w))
	}
	terms = append(terms, c.assign(at, "pc", strconv.Quote(c.Bodies[r][0].Label), w))
	return conjunction(at, terms)
}
