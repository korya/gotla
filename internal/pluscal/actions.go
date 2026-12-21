package pluscal

import (
	"strconv"
	"strings"
)

func (c *compiler) actions() {
	a := c.Algorithm
	group := func(r *Routine) {
		c.owner = r
		c.self = "self"
		suffix := ""
		if r != nil && c.multi {
			if r.In || r.Domain == nil {
				suffix = "(self)"
			} else {
				c.self = c.domains[r]
			}
		}
		var labels []string
		for _, b := range c.blocks[r] {
			c.entry = b.steps[0]
			label := c.entry.Label
			at := c.entry.Source.At
			w := writes{}
			body := c.sequence(b.steps, b.next, w)
			body = c.preserve(at, body, w, nil)
			if c.pc {
				guard := leaf(at, "pc"+c.access("pc")+" = "+strconv.Quote(label))
				body = conjunction(at, []clause{guard, body})
			} else if r == nil {
				label = "Next"
			} else {
				label = r.Name.Text()
			}
			c.define(label+suffix, body)
			labels = append(labels, label+suffix)
		}
		if c.pc && r != nil {
			c.define(r.Name.Text()+suffix, leaf(r.Name, strings.Join(labels, " \\/ ")))
		}
	}
	for i := range a.Procedures {
		group(&a.Procedures[i])
	}
	for i := range a.Processes {
		group(&a.Processes[i])
	}
	if !c.multi {
		group(nil)
	}
}

func (c *compiler) specification() {
	a := c.Algorithm
	var next []string
	for i := range a.Procedures {
		name := a.Procedures[i].Name.Text()
		if c.multi {
			name = "(\\E self \\in ProcSet: " + name + "(self))"
		}
		next = append(next, name)
	}
	if !c.multi {
		for _, b := range c.blocks[nil] {
			next = append(next, b.steps[0].Label)
		}
	}
	for _, indexed := range []bool{false, true} {
		for i := range a.Processes {
			r := &a.Processes[i]
			if indexed != r.In {
				continue
			}
			name := r.Name.Text()
			if indexed {
				name = "(\\E self \\in (" + c.domains[r] + "): " + name + "(self))"
			}
			next = append(next, name)
		}
	}
	done := "pc = \"Done\""
	if c.multi {
		done = "\\A self \\in ProcSet: pc[self] = \"Done\""
	}
	if c.terminates && !a.Options.NoDoneDisjunct {
		c.define("Terminating", leaf(a.Name, "("+done+") /\\ UNCHANGED vars"))
		next = append(next, "Terminating")
	}
	if c.pc || c.multi {
		c.define("Next", leaf(a.Name, strings.Join(next, " \\/ ")))
	}
	terms := []clause{leaf(a.Name, "Init /\\ [][Next]_vars")}
	opt := a.Options.Fairness
	if a.Fair || opt == "wfNext" || !c.multi && (opt == "wf" || opt == "sf") {
		terms = append(terms, leaf(a.Name, "WF_vars(Next)"))
	}
	for i := range a.Processes {
		r := &a.Processes[i]
		if r.Fair != Default {
			terms = append(terms, c.fairness(r))
		}
	}
	c.define("Spec", conjunction(a.Name, terms))
	if c.terminates {
		c.define("Termination", leaf(a.Name, "<>("+done+")"))
	}
}

// A fair process also schedules every procedure it can call, including
// transitive calls. Visit each procedure once even under mutual recursion.
func (c *compiler) fairness(p *Routine) clause {
	self := c.domains[p]
	if p.In {
		self = "self"
	}
	op := "WF_vars"
	if p.Fair == Strong {
		op = "SF_vars"
	}
	var terms []clause
	seen := map[*Routine]bool{}
	var add func(*Routine)
	add = func(r *Routine) {
		if seen[r] {
			return
		}
		seen[r] = true
		suffix := ""
		if r != p || p.In {
			suffix = "(" + self + ")"
		}
		var guards, strong []string
		for _, b := range c.blocks[r] {
			step := b.steps[0]
			switch step.Modifier {
			case Excluded:
				guards = append(guards, "pc["+self+"] # "+strconv.Quote(step.Label))
			case Strong:
				strong = append(strong, step.Label+suffix)
			}
		}
		guards = append(guards, r.Name.Text()+suffix)
		terms = append(terms, leaf(r.Name, op+"("+strings.Join(guards, " /\\ ")+")"))
		if p.Fair == Weak {
			for _, label := range strong {
				terms = append(terms, leaf(r.Name, "SF_vars("+label+")"))
			}
		}
		var visit func([]*Step)
		visit = func(steps []*Step) {
			for _, s := range steps {
				if s.Callee != nil {
					add(s.Callee)
				}
				for _, br := range s.Branches {
					visit(br)
				}
			}
		}
		visit(c.Bodies[r])
	}
	add(p)
	body := conjunction(p.Name, terms)
	if p.In {
		body = clause{at: p.Name, prefix: "\\A self \\in (" + c.domains[p] + "): ", children: []clause{body}}
	}
	return body
}
