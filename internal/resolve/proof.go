package resolve

import (
	"strconv"
	"strings"

	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

func (w *walker) sequent(q *scope, i s.ID) (level r.Level) {
	a := w.First(i)
	for j := a; j != 0; j = w.Next(j) {
		if w.Nodes[j].Kind == s.New {
			p := w.First(j)
			v := w.param(p)
			switch w.Text(w.Nodes[j].First) {
			case "STATE", "VARIABLE":
				v.Level = r.State
			case "ACTION":
				v.Level = r.Action
			case "TEMPORAL":
				v.Level = r.Temporal
			}
			w.visit(q, w.Next(p))
			q.add(v, w.At(p))
		} else {
			level = max(level, w.visit(q, j))
		}
	}
	return level
}

// Each numbered subproof owns its declarations. A BY clause uses the
// scope of the preceding step, including its local ASSUME NEW names.
func (w *walker) proof(outer *scope, i s.ID) {
	type frame struct {
		level    int
		scope    *scope
		previous s.ID
	}
	stack := []frame{{scope: outer.child()}}
	next := stack[0].scope
	for j := w.First(i); j != 0; j = w.Next(j) {
		marker := w.Name(j)
		if !strings.HasPrefix(marker, "<") {
			w.visit(next, j)
			continue
		}
		end := strings.IndexByte(marker, '>')
		level, err := strconv.Atoi(marker[1:end])
		if err != nil {
			level = stack[len(stack)-1].level
			if marker[1:end] == "+" {
				level++
			}
		}
		for len(stack) > 1 && stack[len(stack)-1].level > level {
			stack = stack[:len(stack)-1]
		}
		if stack[len(stack)-1].level < level {
			stack = append(stack, frame{level: level, scope: next.child()})
		}
		top := &stack[len(stack)-1]
		q := top.scope
		next = q
		kind := w.Text(w.Nodes[j].First + 1)
		if kind == "PICK" {
			// The witnesses are introduced for later steps, not for the
			// subproof that establishes their existence.
			q = q.child()
			top.scope = q
		}
		for item := w.First(j); item != 0; item = w.Next(item) {
			switch w.Nodes[item].Kind {
			case s.Binary:
				// In a calculation, @ on the left denotes the previous
				// step's right-hand side. It never enters model execution.
				left := w.First(item)
				if w.Name(left) == "@" && w.Nodes[top.previous].Kind == s.Binary {
					prev := w.mod.Levels[w.Last(top.previous)]
					w.mod.Levels[left] = prev
					w.mod.Levels[item] = max(prev, w.visit(q, w.Last(item)))
				} else {
					w.visit(q, item)
				}
			case s.Definition, s.Function:
				w.declare(q, item)
			case s.Bound:
				w.bound(q, q, item)
			case s.Sequent:
				if kind != "SUFFICES" {
					next = q.child()
				}
				w.mod.Levels[item] = w.sequent(next, item)
			default:
				w.visit(q, item)
			}
		}
		top.previous = w.First(j)
		if label := strings.TrimSuffix(marker, "."); !strings.HasSuffix(label, ">") {
			v := w.symbol(j)
			v.Name = label
			q.names[label] = v
		}
	}
}
