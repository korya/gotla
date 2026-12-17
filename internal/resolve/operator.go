package resolve

import (
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

// For Use(P(_), a) == P(a), the actual operator determines the maximum
// level of a. Keep the contributing formals until the operator is known.
type operatorInput struct {
	level  r.Level
	params map[*r.Symbol]bool
}

func (w *walker) input(x *r.Symbol, position int) *operatorInput {
	if w.inputs == nil {
		w.inputs = make(map[*r.Symbol][]operatorInput)
	}
	if w.inputs[x] == nil {
		w.inputs[x] = make([]operatorInput, x.Arity)
	}
	return &w.inputs[x][position]
}

func (in *operatorInput) add(w *walker, arg s.ID, level r.Level) {
	in.level = max(in.level, level)
	w.contributors(arg, func(p *r.Symbol) {
		if in.params == nil {
			in.params = make(map[*r.Symbol]bool)
		}
		in.params[p] = true
	})
}

func (w *walker) checkOperators(call s.ID, x *r.Symbol) {
	args := make([]s.ID, 0, x.Arity)
	for a := w.Next(w.First(call)); a != 0; a = w.Next(a) {
		args = append(args, a)
	}
	for i, formal := range x.Formals {
		if formal.Arity == 0 {
			continue
		}
		actual := w.mod.Refs[args[i]].Target
		for j, in := range w.inputs[formal] {
			// Passing an operator parameter on to another definition
			// transfers the constraints into the enclosing scope.
			if actual.Kind == s.Parameter {
				out := w.input(actual, j)
				out.level = max(out.level, in.level)
				for k, p := range x.Formals {
					if in.params[p] {
						out.add(w, args[k], w.mod.Levels[args[k]])
					}
				}
				continue
			}
			if j >= len(actual.Formals) {
				continue
			}
			limit := actual.Formals[j].MaxLevel
			if in.level > limit {
				w.fail(args[i], "input %d of %s exceeds its allowed level", j+1, formal.Name)
			}
			if limit == r.Temporal {
				continue
			}
			for k, p := range x.Formals {
				if !in.params[p] {
					continue
				}
				if w.mod.Levels[args[k]] > limit {
					w.fail(call, "argument %d of %s exceeds its allowed level", k+1, x.Name)
				}
				w.limit(args[k], limit)
			}
		}
	}
}
