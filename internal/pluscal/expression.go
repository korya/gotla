package pluscal

import (
	"github.com/korya/gotla/internal/syntax"
)

// Bind references by token location, never by replacing identifier text.
// A record key and a field selector are not variable reads. A binder in a
// set image scopes its left-hand expression even though it appears last.
func (b *binder) expression(f *Frame, env scope, t *syntax.Tree) {
	if t == nil {
		return
	}
	var walk func(syntax.ID, scope, int)
	walk = func(id syntax.ID, names scope, depth int) {
		if id == 0 {
			return
		}
		at := t.At(id)
		b.tick(at)
		if depth > 1024 {
			panic(at.Error("unsupported", "expression binding exceeds depth limit"))
		}
		n := t.Nodes[id]
		switch n.Kind {
		case syntax.Ref:
			if decl, ok := names[t.Name(id)]; ok {
				f.References[at] = decl
			}
			return
		case syntax.Filter:
			formula := t.First(id)
			walk(t.Last(formula), names, depth+1)
			local := b.local(names, at)
			target := t.First(formula)
			if t.Nodes[target].Kind == syntax.Tuple {
				for i := t.First(target); i != 0; i = t.Next(i) {
					local[t.Name(i)] = t.At(i)
				}
			} else {
				local[t.Name(target)] = t.At(target)
			}
			walk(t.Last(id), local, depth+1)
			return
		case syntax.Let:
			names = b.local(names, at)
			for i := n.Child; i != 0 && t.Next(i) != 0; i = t.Next(i) {
				names[t.Name(i)] = t.At(i)
			}
		case syntax.Definition, syntax.Lambda, syntax.Quantifier, syntax.Function, syntax.Image:
			local := b.local(names, at)
			start := n.Child
			if n.Kind == syntax.Image {
				start = t.Next(start)
			}
			for i := start; i != 0; i = t.Next(i) {
				switch t.Nodes[i].Kind {
				case syntax.Parameter:
					local[t.Name(i)] = t.At(i)
				case syntax.Bound:
					for j := t.First(i); j != 0; j = t.Next(j) {
						if t.Nodes[j].Kind == syntax.Parameter {
							local[t.Name(j)] = t.At(j)
						} else {
							walk(j, names, depth+1)
						}
					}
				default:
					walk(i, local, depth+1)
				}
			}
			if n.Kind == syntax.Image {
				walk(n.Child, local, depth+1)
			}
			return
		}
		for j := n.Child; j != 0; j = t.Next(j) {
			walk(j, names, depth+1)
		}
	}
	walk(t.Root, env, 0)
}
