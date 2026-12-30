package compile

import (
	"slices"
	"strconv"
	"strings"

	p "github.com/korya/gotla/internal/program"
	s "github.com/korya/gotla/internal/syntax"
)

// Work on the final tape, including calls expanded from imported definitions.
// Reading a scalar can still observe the order of a quantified producer.
func (c *compiler) rendering(root *s.Unit) {
	code := &c.out
	// First check for any demand. Most programs need no extra analysis.
	var render, composite, enumerate bool
	for _, i := range code.Code {
		switch i.Op {
		case p.ToString:
			render = true
		case p.Record, p.RecordSpace, p.Set, p.Function, p.Tuple, p.Product, p.FunctionSpace, p.Cartesian,
			p.Append, p.Concat, p.SelectSeq, p.Tail, p.SubSeq, p.Override, p.Update, p.Domain, p.LocalDomain, p.Range,
			p.GetRegister, p.Image, p.Filter, p.Power, p.Union, p.Intersect, p.Difference, p.BigUnion:
			composite = true
		}
	}
	if !render || !composite {
		return
	}
	for _, b := range code.Bounds {
		if b.Domain >= 0 && code.Code[b.Domain].Op != p.Range {
			enumerate = true
			break
		}
	}
	retain := false
	budget := len(code.Code)*8 + 256
	for _, i := range code.Code {
		if i.Op == p.ToString && code.Code[i.A].Op != p.Range && (c.unknown[i.A] || !scalarResult(code, i.A, &budget)) {
			retain = true
			break
		}
	}
	if !retain && !enumerate {
		return
	}
	code.Rendering = &p.Rendering{Retain: retain, Ordered: enumerate, Ranks: tokenRanks(root)}
	code.FiniteFilters = nil
	code.Generators = nil
	if code.Temporal != nil {
		for j := range code.Temporal.Actions {
			code.Temporal.Actions[j].FullNext = false
		}
	}
}

// The native resolver has no syntax trees for standard modules. These
// relative identifier ranks come from the pinned TLC 2.19 modules and
// reversed-literal probes. Include formal parameters, not just exports.
// A module without a reviewed ordering ends the known prefix.
var standardOrder = map[string]struct{ names, imports string }{
	"Integers":   {"EXTENDS Naturals Int a", "Naturals"},
	"Naturals":   {"Nat a b CHOOSE n", ""},
	"Sequences":  {"LOCAL INSTANCE Naturals Seq S n Nat Len s CHOOSE t i IF THEN ELSE Append e Head Tail CASE SubSeq m SelectSeq Test _ LET F IN", "Naturals"},
	"FiniteSets": {"LOCAL INSTANCE Naturals Sequences IsFiniteSet S seq Seq s n Len Cardinality LET CS T IF THEN ELSE CHOOSE x IN", "Naturals Sequences"},
	"TLC":        {"LOCAL INSTANCE Naturals Sequences FiniteSets Print out val PrintT Assert IF THEN ELSE CHOOSE v JavaTime n Nat TLCGet i TLCSet d e x f g Permutations S w SortSeq s Op _ LET Perm p Len j IN RandomElement Any ToString a b TLCEval", "Naturals Sequences FiniteSets"},
}

// TLC interns identifiers while parsing the root, before discovering
// imports. Quoted strings acquire their value tokens separately.
func tokenRanks(root *s.Unit) map[string]int {
	ranks := make(map[string]int)
	put := func(k string) {
		if _, ok := ranks[k]; !ok {
			ranks[k] = len(ranks)
		}
	}
	for name := range strings.FieldsSeq("SUBSET UNION DOMAIN STRING FALSE TRUE BOOLEAN") {
		put(name)
	}
	type module struct {
		unit     *s.Unit
		standard string
	}
	seen := make(map[module]bool)
	queue := []module{{unit: root}}
	var quoted []string
	for len(queue) > 0 {
		mod := queue[0]
		queue = queue[1:]
		if seen[mod] {
			continue
		}
		seen[mod] = true
		u := mod.unit
		if u == nil {
			std, ok := standardOrder[mod.standard]
			if !ok {
				return ranks
			}
			for name := range strings.FieldsSeq(std.names) {
				put(name)
			}
			for dep := range strings.FieldsSeq(std.imports) {
				queue = append(queue, module{standard: dep})
			}
			continue
		}
		t := u.Tree
		for i := range t.Items {
			k := t.Text(uint32(i))
			if k == "" {
				continue
			}
			if k[0] == '"' {
				if v, err := strconv.Unquote(k); err == nil {
					quoted = append(quoted, v)
				}
				continue
			}
			if k[0] == '_' || k[0] >= 'a' && k[0] <= 'z' || k[0] >= 'A' && k[0] <= 'Z' {
				put(k)
			}
		}
		var imports []s.ID
		for i, node := range t.Nodes {
			if node.Kind == s.Extends || node.Kind == s.Instance {
				imports = append(imports, s.ID(i))
			}
		}
		slices.SortFunc(imports, func(a, b s.ID) int { return int(t.Nodes[a].Head) - int(t.Nodes[b].Head) })
		for _, id := range imports {
			if next := u.Imports[id]; next != nil {
				queue = append(queue, module{unit: next})
			} else {
				queue = append(queue, module{standard: t.Name(id)})
			}
		}
	}
	for _, k := range quoted {
		put(k)
	}
	return ranks
}

// A direct range has its own printer. Other producers need facts unless
// the compiler can prove a scalar result for every possible writer.
func scalarResult(c *p.Program, id int, budget *int) bool {
	i := c.Code[id]
	if i.Op != p.Current && i.Op != p.After && i.Op != p.Candidate {
		return scalarProducer(c, id, budget)
	}
	found := false
	for _, step := range c.Flow {
		*budget--
		if *budget < 0 {
			return false
		}
		if step.Op != p.Bind || step.A != i.A {
			continue
		}
		a := c.Code[step.B]
		if a.Op == p.Current && a.A == i.A {
			continue
		}
		if !scalarProducer(c, step.B, budget) {
			return false
		}
		found = true
	}
	return found
}

func scalarProducer(c *p.Program, id int, budget *int) bool {
	i := c.Code[id]
	switch i.Op {
	case p.Literal, p.Size, p.Length, p.Add, p.Sub, p.Mul, p.Mod, p.Div, p.Exp, p.ToString:
		return true
	case p.Apply:
		// The field of a record drawn from a finite literal can be scalar
		// even though the order of those records remains observable.
		a, k := c.Code[i.A], c.Code[i.B]
		if a.Op != p.Local || k.Op != p.Literal {
			return false
		}
		for _, b := range c.Bounds {
			*budget--
			if *budget < 0 {
				return false
			}
			if b.Tuple || b.Domain < 0 || len(b.Slots) != 1 || b.Slots[0] != a.A {
				continue
			}
			set := c.Code[b.Domain]
			if set.Op != p.Set || set.A == set.B {
				return false
			}
			for _, e := range c.Args[set.A:set.B] {
				record := c.Code[e]
				if record.Op != p.Record {
					return false
				}
				found := false
				for j := record.A; j < record.B; j += 2 {
					*budget--
					if *budget < 0 {
						return false
					}
					key := c.Code[c.Args[j]]
					if key.Op == p.Literal && key.Value == k.Value {
						found = c.Code[c.Args[j+1]].Op == p.Literal
						break
					}
				}
				if !found {
					return false
				}
			}
			return true
		}
	}
	return false
}
