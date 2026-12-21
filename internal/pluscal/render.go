package pluscal

import (
	"strings"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

type writes map[string]bool

// Parenthesize indentation-sensitive lists before moving expressions into
// generated formulas. All other delimiters retain their token spelling.
func (c *compiler) expr(f *Frame, t *syntax.Tree, w writes) string {
	return c.tokens(f, t, w, 0)
}

func (c *compiler) tokens(f *Frame, t *syntax.Tree, w writes, start uint32) string {
	var out strings.Builder
	before := map[uint32]string{}
	after := map[uint32]string{}
	for _, n := range t.Nodes {
		if n.Kind != syntax.List {
			continue
		}
		for i := n.Child; i != 0; i = t.Next(i) {
			child := t.Nodes[i]
			if i == n.Child {
				before[n.Head] = "("
			} else {
				before[child.First-1] = " " + t.Text(n.Head) + " "
			}
			before[child.First] += "("
			after[child.End-1] += ")"
		}
		after[n.End-1] += ")"
	}
	for i := start; i < uint32(len(t.Items)); i++ {
		if i > start && t.Items[i-1].End < t.Items[i].Start {
			out.WriteByte(' ')
		}
		text := t.Text(i)
		if s := before[i]; s != "" {
			out.WriteString(s)
			if text == "/\\" || text == "\\/" {
				text = ""
			}
		}
		if decl, ok := f.References[t.Span(i)]; ok {
			if arg := f.Arguments[decl]; arg != nil {
				text = "(" + c.expr(f.Caller, arg, w) + ")"
			} else if name, ok := c.Names[decl]; ok {
				text = name
				if w[name] {
					text += "'"
				}
				text += c.access(name)
			} else if alias := c.aliases[decl]; alias != "" {
				text = alias
			}
		}
		c.charge(len(text) + 1)
		out.WriteString(text)
		out.WriteString(after[i])
	}
	return out.String()
}

// An assignable macro argument can contribute a path of its own. Preserve
// every selector in caller order before appending the callee's selectors.
func (c *compiler) path(f *Frame, t *syntax.Tree, w writes) string {
	id := t.Root
	for t.Nodes[id].Kind == syntax.Index || t.Nodes[id].Kind == syntax.Select {
		id = t.First(id)
	}
	if t.Nodes[id].Head != 0 {
		problem(t.At(id), "unsupported assignment target")
	}
	path := c.tokens(f, t, w, 1)
	if arg := f.Arguments[f.References[t.At(id)]]; arg != nil {
		return c.path(f.Caller, arg, w) + path
	}
	return path
}

func (c *compiler) assign(at source.Span, name, value string, w writes) clause {
	if w[name] {
		problem(at, "multiple updates to %s in one atomic step", name)
	}
	if idx := c.access(name); idx != "" {
		value = "[" + name + " EXCEPT !" + idx + " = " + value + "]"
	}
	w[name] = true
	return leaf(at, name+"' = ("+value+")")
}

func (c *compiler) assignment(s *Step, w writes) clause {
	// Resolve all right-hand sides against the same pre-assignment snapshot.
	values := map[string]string{}
	paths := map[string][]string{}
	var order []string
	for i, update := range s.Source.Writes {
		name := c.Names[s.Writes[i]]
		if _, ok := values[name]; !ok {
			order = append(order, name)
		}
		value := c.expr(s.Frame, update.Value, w)
		values[name] = value
		if path := c.path(s.Frame, update.Target, w); path != "" {
			paths[name] = append(paths[name], "!"+path+" = ("+value+")")
		}
	}
	var terms []clause
	for _, name := range order {
		value := values[name]
		if parts := paths[name]; len(parts) > 0 {
			value = "[" + name + c.access(name) + " EXCEPT " + strings.Join(parts, ", ") + "]"
		}
		terms = append(terms, c.assign(s.Source.At, name, value, w))
	}
	return conjunction(s.Source.At, terms)
}
