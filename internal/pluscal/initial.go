package pluscal

import (
	"strconv"
	"strings"
)

func (c *compiler) initial(f *Frame, d Declaration, w writes) string {
	if d.Value == nil {
		c.defaults = true
		return "defaultInitValue"
	}
	return c.expr(f, d.Value, w)
}

func (c *compiler) declarations() {
	a := c.Algorithm
	c.self = "self"
	var init []clause
	add := func(f *Frame, d Declaration, domain string) {
		name := c.Names[d.Name]
		value := c.initial(f, d, nil)
		op := " = "
		if d.In {
			op = " \\in "
		}
		if c.indexed[name] {
			if d.In {
				value = "[(" + domain + ") -> (" + value + ")]"
			} else {
				value = "[self \\in (" + domain + ") |-> (" + value + ")]"
			}
		}
		init = append(init, leaf(d.Name, name+op+"("+value+")"))
	}
	for _, v := range a.Globals {
		add(c.Global, v, "")
	}
	for i := range a.Procedures {
		r := &a.Procedures[i]
		for _, p := range r.Params {
			add(c.Frames[r], Declaration{Name: p}, "ProcSet")
		}
		for _, v := range r.Locals {
			add(c.Frames[r], v, "ProcSet")
		}
	}
	if len(a.Procedures) > 0 {
		stack := "<<>>"
		if c.multi {
			stack = "[self \\in ProcSet |-> <<>>]"
		}
		init = append(init, leaf(a.Name, "stack = "+stack))
	}
	var domains, arms []string
	for i := range a.Processes {
		r := &a.Processes[i]
		domain := c.domains[r]
		condition := "self = (" + domain + ")"
		set := "{" + domain + "}"
		if r.In {
			condition = "self \\in (" + domain + ")"
			set = "(" + domain + ")"
		}
		domains = append(domains, set)
		arms = append(arms, condition+" -> "+strconv.Quote(c.Bodies[r][0].Label))
		for _, v := range r.Locals {
			add(c.Frames[r], v, domain)
		}
	}
	if c.pc {
		var pc string
		if c.multi {
			pc = strconv.Quote(c.Bodies[&a.Processes[0]][0].Label)
			if len(arms) > 1 {
				pc = "CASE " + strings.Join(arms, " [] ")
			}
			pc = "[self \\in ProcSet |-> " + pc + "]"
		} else {
			pc = strconv.Quote(c.Main[0].Label)
		}
		init = append(init, leaf(a.Name, "pc = "+pc))
	}
	if c.defaults {
		c.write("CONSTANT defaultInitValue\n")
	}
	if len(c.vars) > 0 {
		c.write("VARIABLES " + strings.Join(c.vars, ", ") + "\n\n")
	}
	for _, t := range a.Definitions {
		c.emit(leaf(t.At(t.Root), c.expr(c.Global, t, nil)), 0)
		c.write("\n\n")
	}
	c.define("vars", leaf(a.Name, "<<"+strings.Join(c.vars, ", ")+">>"))
	if c.multi {
		c.define("ProcSet", leaf(a.Name, strings.Join(domains, " \\cup ")))
	}
	c.define("Init", conjunction(a.Name, init))
}
