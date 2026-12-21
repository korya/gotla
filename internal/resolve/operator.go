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
	if level > in.level {
		in.level = level
		w.revision++
	}
	w.contributors(arg, func(p *r.Symbol) {
		if in.params == nil {
			in.params = make(map[*r.Symbol]bool)
		}
		if !in.params[p] {
			in.params[p] = true
			w.revision++
		}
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
				if in.level > out.level {
					out.level = in.level
					w.revision++
				}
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

// RECURSIVE declares only the argument count. Read the parameter shapes
// from the matching definition without making later names visible.
func (w *walker) recursiveSignature(x *r.Symbol) {
	for id := w.Next(x.ID); id != 0; id = w.Next(id) {
		def := id
		if w.Nodes[id].Kind == s.Local {
			def = w.First(id)
		}
		if w.Nodes[def].Kind != s.Definition || w.Name(def) != x.Name {
			continue
		}
		end := w.Last(def)
		for a := w.First(def); a != end; a = w.Next(a) {
			x.Parameters = append(x.Parameters, w.param(a).Arity)
		}
		return
	}
}

// Recursive uses can precede the expressions that constrain their
// parameters. Revisit those edges until no level or dependency changes.
func (w *walker) finishRecursive(x *r.Symbol) {
	calls := w.pending[x]
	if len(calls) == 0 {
		return
	}
	delete(w.pending, x)
	for {
		before := w.revision
		for _, call := range calls {
			if w.ctx.Err() != nil {
				panic(w.At(call).Error("cancelled", "resolution cancelled"))
			}
			if w.Nodes[call].First < w.Nodes[x.ID].First && x.Level > w.mod.Levels[call] {
				panic(w.At(call).Error("unsupported", "forward recursive level inference"))
			}
			a := w.Next(w.First(call))
			for j, f := range x.Formals {
				if w.mod.Levels[a] > f.MaxLevel {
					w.fail(call, "argument %d of %s exceeds its allowed level", j+1, x.Name)
				}
				if f.MaxLevel < r.Temporal {
					w.limit(a, f.MaxLevel)
				}
				a = w.Next(a)
			}
			w.checkOperators(call, x)
		}
		if before == w.revision {
			return
		}
	}
}
