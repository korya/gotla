package pluscal

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/source"
)

// For each successor, balance the writes of the other paths. Later reads
// can then use a primed variable regardless of which branch executed.
func (c *compiler) join(at source.Span, paths []clause, sets []writes, w writes) {
	for _, set := range sets {
		maps.Copy(w, set)
	}
	for i, set := range sets {
		paths[i] = c.preserve(at, paths[i], set, w)
	}
}

func (c *compiler) preserve(at source.Span, body clause, w, needed writes) clause {
	var unchanged []string
	for _, name := range c.vars {
		if !w[name] && (needed == nil || needed[name]) {
			unchanged = append(unchanged, name)
		}
	}
	if len(unchanged) == 0 {
		return body
	}
	return conjunction(at, []clause{body, leaf(at, "UNCHANGED <<"+strings.Join(unchanged, ", ")+">>")})
}

func (c *compiler) branch(s *Step, rest []*Step, exit string, w writes) clause {
	st := s.Source
	var paths []clause
	var sets []writes
	var guards []string
	run := func(seq []*Step, target string) {
		c.charge(len(w) + len(c.vars))
		set := maps.Clone(w)
		paths = append(paths, c.sequence(seq, target, set))
		sets = append(sets, set)
	}
	for i, br := range st.Branches {
		if br.Guard != nil {
			guards = append(guards, c.expr(s.Frame, br.Guard, w))
		}
		if st.Kind == While {
			run(s.Branches[i], s.Label)
		} else {
			run(s.Branches[i], exit)
		}
	}
	if st.Kind == While && guards[0] == "TRUE" {
		maps.Copy(w, sets[0])
		return paths[0]
	}
	if len(guards) == len(paths) {
		run(rest, exit)
	}
	c.join(st.At, paths, sets, w)
	if st.Kind == Either {
		return clause{at: st.At, join: " \\/ ", children: paths}
	}
	result := paths[len(paths)-1]
	for i := len(guards) - 1; i >= 0; i-- {
		result = clause{at: st.At, prefix: "IF (" + guards[i] + ") THEN ", join: " ELSE ", children: []clause{paths[i], result}}
	}
	return result
}

func (c *compiler) with(s *Step, exit string, w writes) clause {
	var heads []string
	for _, d := range s.Source.Bindings {
		value := c.expr(s.Frame, d.Value, w)
		// Use a fresh binder so macro arguments keep the caller's lexical scope.
		name := "PcalWith" + strconv.Itoa(c.serial)
		c.serial++
		for strings.Contains(c.Algorithm.Comment.Text(), name) {
			c.charge(len(c.Algorithm.Comment.Text()))
			name += "_"
		}
		c.aliases[d.Name] = name
		if d.In {
			heads = append(heads, "\\E "+name+" \\in ("+value+"): ")
		} else {
			heads = append(heads, "LET "+name+" == ("+value+") IN ")
		}
	}
	body := c.sequence(s.Branches[0], exit, w)
	for i := len(heads) - 1; i >= 0; i-- {
		body = clause{at: s.Source.Bindings[i].Name, prefix: heads[i], children: []clause{body}}
	}
	return body
}

// The first step may carry the label of the current action. Encountering
// another label ends execution before its statement. An empty exit joins
// the enclosing expression without writing the program counter.
func (c *compiler) sequence(steps []*Step, exit string, w writes) clause {
	var terms []clause
	var at source.Span
	for i, s := range steps {
		c.charge(1)
		st := s.Source
		at = st.At
		if s.Label != "" && (i > 0 || c.entry != s) {
			exit = s.Label
			break
		}
		rest := steps[i+1:]
		if len(rest) > 0 && rest[0].Label != "" {
			exit = rest[0].Label
			rest = nil
		}
		end := ""
		if len(rest) == 0 {
			end = exit
		}
		var term clause
		switch st.Kind {
		case Assign:
			term = c.assignment(s, w)
		case Assert, Print, Await:
			v := c.expr(s.Frame, st.Args[0], w)
			switch st.Kind {
			case Assert:
				line, col := st.At.Position()
				v = fmt.Sprintf("Assert((%s), \"Failure of assertion at line %d, column %d.\")", v, line, col)
			case Print:
				v = "PrintT(" + v + ")"
			}
			term = leaf(at, v)
		case Skip:
			term = leaf(at, "TRUE")
		case If, Either:
			if !transfers(s) {
				end = ""
			}
			term = c.branch(s, nil, end, w)
			if end != "" {
				exit = ""
			}
		case With:
			if !transfers(s) {
				end = ""
			}
			term = c.with(s, end, w)
			if end != "" {
				exit = ""
			}
		case While:
			term = c.branch(s, rest, exit, w)
			exit = ""
			rest = nil
		case Goto:
			exit = "Done"
			if s.Jump != nil {
				exit = s.Jump.Label
			}
		case Call:
			var tail bool
			if len(rest) > 0 {
				switch rest[0].Source.Kind {
				case Goto:
					exit = "Done"
					if rest[0].Jump != nil {
						exit = rest[0].Jump.Label
					}
				case Return:
					tail = true
				default:
					problem(at, "missing continuation label after call")
				}
			}
			term = c.call(s, exit, tail, w)
			exit = ""
			rest = nil
		case Return:
			term = c.restore(at, w)
			exit = ""
		default:
			problem(at, "unsupported statement")
		}
		if term.at.File != nil {
			terms = append(terms, term)
		}
		if len(rest) == 0 {
			break
		}
	}
	if c.pc && exit != "" {
		if at.File == nil {
			at = c.entry.Source.At
		}
		terms = append(terms, c.assign(at, "pc", strconv.Quote(exit), w))
	}
	return conjunction(at, terms)
}

// Ordinary choices and bindings share a single continuation. A branch
// containing a label or a control transfer needs its own continuation.
func transfers(s *Step) bool {
	for _, branch := range s.Branches {
		for _, child := range branch {
			if child.Label != "" {
				return true
			}
			switch child.Source.Kind {
			case Goto, Return, Call, While:
				return true
			}
			if transfers(child) {
				return true
			}
		}
	}
	return false
}
