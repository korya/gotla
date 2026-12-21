package translate

import (
	"context"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// Compare standalone definition trees to their actual grouping inside the
// module. Reject a marker inserted in the middle of a declaration, including
// a declaration which absorbs the following generated tokens.
func (op Operations) verify(ctx context.Context, t *syntax.Tree, body source.Span, candidate *edit) *source.Error {
	f, e := source.New("Generated.tla", "---- MODULE Generated ----\n"+body.Text()+"====")
	if e != nil {
		return body.Error("execution-error", "invalid generated body: %v", e)
	}
	expected, e := op.Parse(ctx, f)
	if e != nil {
		if e.Kind == "cancelled" {
			return e
		}
		return body.Error("execution-error", "invalid generated definitions: %v", e)
	}
	if len(expected.Companions) != 0 {
		return body.Error("execution-error", "extra generated module")
	}
	actions := map[string]source.Span{}
	for _, action := range candidate.generation.Actions {
		actions[action.Name] = action.At
	}
	arities := map[string]int{}
	names := map[string]source.Span{}
	generated := map[string]bool{}
	want := expected.First(expected.Root)
	for i := t.First(t.Root); i != 0; i = t.Next(i) {
		n := t.Nodes[i]
		inside := body.Start <= t.Items[n.First].Start && t.Items[n.End-1].End <= body.End
		if inside {
			if want == 0 || !same(t, i, expected, want) {
				return body.Error("execution-error", "generated declaration changed grouping")
			}
			want = expected.Next(want)
		}
		decl := i
		if n.Kind == syntax.Local {
			decl = t.First(i)
		}
		switch t.Nodes[decl].Kind {
		case syntax.Extends, syntax.Instance:
			continue
		case syntax.Assume, syntax.Theorem:
			if t.Nodes[decl].First == t.Nodes[decl].Head {
				continue
			}
		}
		name := t.Name(decl)
		at := t.At(decl)
		if inside {
			at = candidate.generation.Comment
			if origin, ok := actions[name]; ok {
				at = origin
			}
			if t.Nodes[decl].Kind == syntax.Definition {
				arity := 0
				for child := t.First(decl); child != 0 && t.Next(child) != 0; child = t.Next(child) {
					arity++
				}
				arities[name] = arity
			}
		} else {
			// Suffix positions in the preview have shifted by the edit size.
			original := candidate.region.Edit.File
			shift := 0
			if at.Start >= body.End {
				shift = len(original.Text) - len(t.File.Text)
			}
			at = original.At(uint32(int(at.Start)+shift), uint32(int(at.End)+shift))
		}
		if earlier, ok := names[name]; ok && (inside || generated[name]) {
			if inside && !generated[name] {
				at, earlier = earlier, at
			}
			line, col := earlier.Position()
			e := at.Error("semantic-error", "conflicting declaration of %s (PlusCal source at %s:%d:%d)", name, earlier.File.Path, line, col)
			e.Related = &earlier
			return e
		}
		names[name] = at
		generated[name] = inside
	}
	for _, action := range candidate.generation.Actions {
		if arity, ok := arities[action.Name]; !ok || arity != action.Arity {
			return action.At.Error("execution-error", "generated action %s must have %d parameters", action.Name, action.Arity)
		}
	}
	if want != 0 || !generated["Init"] || !generated["Next"] || !generated["Spec"] || !generated["vars"] {
		return body.Error("execution-error", "missing generated definitions")
	}
	return nil
}

func same(a *syntax.Tree, x syntax.ID, b *syntax.Tree, y syntax.ID) bool {
	l, r := a.Nodes[x], b.Nodes[y]
	if l.Kind != r.Kind || l.Head-l.First != r.Head-r.First || l.End-l.First != r.End-r.First || a.Name(x) != b.Name(y) {
		return false
	}
	i, j := l.Child, r.Child
	for i != 0 && j != 0 {
		if a.Nodes[i].First-l.First != b.Nodes[j].First-r.First || !same(a, i, b, j) {
			return false
		}
		i, j = a.Next(i), b.Next(j)
	}
	return i == j
}
