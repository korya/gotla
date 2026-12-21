package pluscal

import (
	"context"
	"strings"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/translation"
)

type Translation = translation.Translation
type Mapping = translation.Mapping

// A clause is a leaf or a parenthesized combination of child clauses.
// The emitter records locations after the control flow has been lowered.
type clause struct {
	at           source.Span
	prefix, join string
	children     []clause
}

func leaf(at source.Span, text string) clause { return clause{at: at, prefix: text} }

func conjunction(at source.Span, parts []clause) clause {
	if len(parts) == 0 {
		return leaf(at, "TRUE")
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return clause{at: at, join: " /\\ ", children: parts}
}

type compiler struct {
	*Bound
	ctx                             context.Context
	output                          strings.Builder
	mappings                        []Mapping
	vars                            []string
	aliases                         map[source.Span]string
	indexed                         map[string]bool
	multi, pc, terminates, defaults bool
	self                            string
	owner                           *Routine
	entry                           *Step
	serial                          int
	blocks                          map[*Routine][]block
	domains                         map[*Routine]string
	budget                          int
}

// Compile translates a bound algorithm without writing files or changing the
// tree. Each invocation owns its control flow, expression state and output.
func Compile(ctx context.Context, b *Bound) (result *Translation, err *source.Error) {
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			if err, ok = v.(*source.Error); !ok {
				panic(v)
			}
			result = nil
		}
	}()
	c := compiler{
		Bound: b, ctx: ctx, multi: len(b.Algorithm.Processes) > 0,
		aliases: map[source.Span]string{}, indexed: map[string]bool{},
		blocks: map[*Routine][]block{}, domains: map[*Routine]string{},
		budget: 64 << 20,
	}
	c.charge(0)
	c.plan()
	actions := c.signatures()
	c.declarations()
	c.actions()
	c.specification()
	return &Translation{Body: c.output.String(), Mappings: c.mappings, Actions: actions}, nil
}

func (c *compiler) charge(n int) {
	if c.ctx.Err() != nil {
		panic(c.Algorithm.Name.Error("cancelled", "PlusCal translation cancelled"))
	}
	c.budget -= n
	if c.budget < 0 {
		panic(c.Algorithm.Name.Error("unsupported", "PlusCal translation exceeds work limit"))
	}
}

func (c *compiler) write(s string) {
	c.charge(len(s))
	c.output.WriteString(s)
}

func (c *compiler) emit(x clause, level int) {
	start := c.output.Len()
	c.write(x.prefix)
	if x.join == " /\\ " || x.join == " \\/ " {
		c.list(x, level)
	} else {
		for i, child := range x.children {
			if i > 0 {
				c.write(x.join)
			}
			c.write("(")
			c.emit(child, level+1)
			c.write(")")
		}
	}
	if x.at.File != nil {
		c.mappings = append(c.mappings, Mapping{Generated: source.Range{Start: uint32(start), End: uint32(c.output.Len())}, Original: x.at})
	}
}

func (c *compiler) define(name string, x clause) {
	c.write(name + " ==")
	if x.join != " /\\ " && x.join != " \\/ " {
		c.write(" ")
	}
	c.emit(x, 0)
	c.write("\n\n")
}

// Each block ends at the next label in its enclosing sequence. Nested labels
// inherit the join of an if/either or the loop head of a while.
type block struct {
	steps []*Step
	next  string
}

func (c *compiler) index(r *Routine, steps []*Step, exit string) {
	for len(steps) > 0 {
		c.charge(1)
		i := 1
		for i < len(steps) && steps[i].Label == "" {
			i++
		}
		next := exit
		if i < len(steps) {
			next = steps[i].Label
		}
		if steps[0].Label != "" {
			c.blocks[r] = append(c.blocks[r], block{steps[:i], next})
		}
		for _, s := range steps[:i] {
			if s.Modifier != Default || s.Source.Kind == Goto || s.Source.Kind == Call {
				c.pc = true
			}
			if s.Source.Kind == Goto && s.Jump == nil {
				c.terminates = true
			}
			target := next
			if s.Source.Kind == While {
				target = s.Label
			}
			for _, br := range s.Branches {
				c.index(r, br, target)
			}
		}
		steps = steps[i:]
	}
}

func (c *compiler) plan() {
	a := c.Algorithm
	endless := false
	roots := func(r *Routine, steps []*Step) {
		c.index(r, steps, "Done")
		loop := false
		if len(steps) == 1 && steps[0].Source.Kind == While {
			guard := steps[0].Source.Branches[0].Guard
			loop = len(guard.Items) == 1 && guard.Text(0) == "TRUE"
		}
		endless = endless || loop
		if !loop || len(c.blocks[r]) != 1 {
			c.pc = true
		}
	}
	if !c.multi {
		roots(nil, c.Main)
	}
	for i := range a.Processes {
		r := &a.Processes[i]
		roots(r, c.Bodies[r])
		c.domains[r] = c.expr(c.Global, r.Domain, nil)
	}
	for i := range a.Procedures {
		r := &a.Procedures[i]
		c.index(r, c.Bodies[r], "Error")
		c.pc = true
	}
	c.terminates = c.terminates || !endless
	add := func(name string, indexed bool) {
		c.vars = append(c.vars, name)
		c.indexed[name] = indexed
	}
	for _, v := range a.Globals {
		add(v.Name.Text(), false)
	}
	if c.pc {
		add("pc", c.multi)
	}
	if len(a.Procedures) > 0 {
		add("stack", c.multi)
	}
	for _, rs := range [][]Routine{a.Procedures, a.Processes} {
		for i := range rs {
			r := &rs[i]
			indexed := c.multi && (r.In || r.Domain == nil)
			for _, p := range r.Params {
				add(c.Names[p], indexed)
			}
			for _, v := range r.Locals {
				add(c.Names[v.Name], indexed)
			}
		}
	}
}

func (c *compiler) access(name string) string {
	if c.indexed[name] {
		return "[" + c.self + "]"
	}
	return ""
}

// PlusCal proofs may address a conjunct by position. A TLA+ bullet list
// retains n-ary operands where an infix chain would create a binary tree.
func (c *compiler) list(x clause, level int) {
	for _, child := range x.children {
		if x.join == child.join && x.join == " /\\ " {
			c.list(child, level)
			continue
		}
		c.write("\n" + strings.Repeat("    ", level+1) + strings.TrimLeft(x.join, " ") + "(")
		c.emit(child, level+1)
		c.write(")")
	}
}

// Derive the required interface from planned control flow independently
// of the action emitter. A single endless loop can omit the pc dispatch.
func (c *compiler) signatures() []translation.Action {
	var result []translation.Action
	add := func(r *Routine) {
		for _, block := range c.blocks[r] {
			start := block.steps[0]
			act := translation.Action{Name: start.Label, At: start.Source.At}
			if !c.pc {
				act.Name = "Next"
				if r != nil {
					act.Name = r.Name.Text()
				}
			}
			if c.multi && (r.In || r.Domain == nil) {
				act.Arity = 1
			}
			result = append(result, act)
		}
	}
	for i := range c.Algorithm.Procedures {
		add(&c.Algorithm.Procedures[i])
	}
	for i := range c.Algorithm.Processes {
		add(&c.Algorithm.Processes[i])
	}
	if !c.multi {
		add(nil)
	}
	return result
}
