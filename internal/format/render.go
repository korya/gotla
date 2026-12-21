// Package format maps syntax to a document. It never opens files or resolves names.
package format

import (
	"context"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/layout"
	s "github.com/korya/gotla/internal/syntax"
)

const indent = 4

// Each rule owns the gaps between its children. Tokens retain their exact
// source spellings, including parentheses and operator aliases.
type builder struct {
	*s.Tree
	pieces []layout.Piece
	group  int
}

func Render(ctx context.Context, t *s.Tree) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b := builder{Tree: t, pieces: make([]layout.Piece, t.Nodes[t.Root].End)}
	for i := range b.pieces {
		j := uint32(i)
		b.pieces[i].Text = t.Text(j)
		if i > 0 {
			b.pieces[i].Space = b.pieces[i].Space || space(t.Text(j-1), t.Text(j))
			// Higher-order operator arguments must not become a comment
			// opener or the single infix token "(-)".
			if t.Text(j-1) == "(" && (strings.HasPrefix(t.Text(j), "*") || t.Text(j) == "-" && t.Text(j+1) == ")") {
				b.pieces[i].Space = true
				if t.Text(j+1) == ")" {
					b.pieces[i+1].Space = true
				}
			}
		}
	}
	b.visit(t.Root, 0)
	return layout.Render(ctx, b.document(), 80, t.LineEnding())
}

func space(prev, cur string) bool {
	switch cur {
	case ",", ")", "]", "}", ">>", "'", "^+", "^*", "^#", ".", "..":
		return false
	}
	switch prev {
	case "(", "[", "{", "<<", "~", "[]", "<>", "WF_", "SF_", ".", "..", "!":
		return false
	}
	return true
}

func (b *builder) hard(i uint32, n int) { b.pieces[i].Gap = layout.Gap{Lines: 1, Indent: n} }

func (b *builder) soft(i uint32, n, group int, end uint32) {
	p := &b.pieces[i]
	if p.Lines == 0 {
		p.Lines = 1
		p.Indent = n
		p.Group = group
		p.Through = int(end - 1)
	}
}

func (b *builder) optional(i uint32, n int, end uint32) {
	b.group++
	b.soft(i, n, b.group, end)
}

func (b *builder) module(id s.ID, n int) {
	node := b.Nodes[id]
	start := node.First + 4 // skip the opening header
	boundary := func(i uint32) {
		b.hard(i, n)
		b.pieces[i].Boundary = true
	}
	for child := node.Child; child != 0; child = b.Next(child) {
		c := b.Nodes[child]
		// Declaration keywords and horizontal rules have no node of their own.
		for i := start; i < c.First; i++ {
			if b.Text(i) != "," {
				boundary(i)
			}
		}
		switch c.Kind {
		case s.Constant, s.Variable, s.Extends, s.Recursive:
			if b.Text(c.First-1) == "," {
				b.optional(c.First, n+indent, c.End)
			}
		default:
			boundary(c.First)
			b.pieces[c.First].Paragraph = c.Kind == s.Definition || c.Kind == s.Function || c.Kind == s.Local
		}
		b.visit(child, n)
		start = c.End
	}
	for i := start; i < node.End; i++ {
		boundary(i)
	}
}

func (b *builder) visit(id s.ID, n int) {
	v := b.Nodes[id]
	first, end := v.First, v.End
	if b.pieces[first].Lines == 0 {
		b.pieces[first].Indent = n
	}
	inner := n + indent
	child := v.Child
	last := b.Last(id)
	switch v.Kind {
	case s.Module:
		b.module(id, n)
		return
	case s.List:
		b.hard(first, n)
		for j := child; j != 0; j = b.Next(j) {
			c := b.Nodes[j]
			bullet := c.First - 1
			if bullet != first {
				b.hard(bullet, n)
			}
			b.visit(j, inner)
		}
		return
	case s.Definition, s.Function:
		if last != 0 && b.Text(b.Nodes[last].First-1) == "==" {
			body := b.Nodes[last].First
			b.optional(body, inner, end)
			for j := child; j != 0; j = b.Next(j) {
				if j == last {
					b.visit(j, inner)
				} else {
					b.visit(j, n)
				}
			}
			if b.Text(first+1) == "(" || b.Text(first+1) == "[" {
				b.pieces[first+1].Space = false
			}
			return
		}
	case s.Quantifier, s.Lambda:
		pos := b.Nodes[last].First
		b.optional(pos, inner, end)
		for j := child; j != 0; j = b.Next(j) {
			b.visit(j, inner)
		}
		return
	case s.Binary:
		// Dedent an infix operator past its left list. Otherwise the parser
		// consumes it as part of the list's final item (or another bullet).
		if b.Nodes[child].Kind == s.List {
			b.hard(v.Head, n)
			b.visit(child, inner)
			b.visit(last, inner)
			return
		}
		if b.Text(v.Head) != ".." {
			b.optional(v.Head, inner, end)
		}
	case s.If:
		for j := child; j != 0; j = b.Next(j) {
			c := b.Nodes[j]
			if j != child {
				b.hard(c.First-1, n)
			}
			if c.Kind == s.List || c.Kind == s.If || c.Kind == s.Let {
				b.hard(c.First, inner)
			}
			b.visit(j, inner)
		}
		return
	case s.Case:
		for j := child; j != 0; j = b.Next(j) {
			if j != child {
				i := b.Nodes[j].First - 1
				b.hard(i, n+2)
				b.pieces[i+1].Space = true
			}
			b.visit(j, inner)
		}
		return
	case s.Let:
		for j := child; j != 0; j = b.Next(j) {
			i := b.Nodes[j].First
			switch {
			case j == last:
				b.hard(i-1, n)
				if b.Nodes[j].Kind == s.List || b.Nodes[j].Kind == s.If {
					b.hard(i, inner)
				}
			case j != child && b.Nodes[j].Kind != s.Recursive:
				b.hard(i, inner)
			}
			b.visit(j, inner)
		}
		return
	case s.Proof:
		b.hard(first, n)
		depth := 0
		for j := child; j != 0; j = b.Next(j) {
			c := b.Nodes[j]
			marker := b.Text(c.First)
			offset := depth + 1
			if strings.HasPrefix(marker, "<") {
				num, _, _ := strings.Cut(marker[1:], ">")
				if level, err := strconv.Atoi(num); err == nil && level > 0 && level <= 512 {
					depth = level - 1
				}
				offset = depth
			}
			b.hard(c.First, n+indent*offset)
			b.visit(j, n+indent*offset)
		}
		return
	case s.Step:
		for j := child; j != 0; j = b.Next(j) {
			c := b.Nodes[j]
			if j != child && c.Kind == s.Definition || c.Kind == s.List {
				b.hard(c.First, inner)
			}
			b.visit(j, inner)
		}
		return
	case s.Unary:
		if b.Text(first) == "-" && v.Head == first && b.Text(first+1) != "-" {
			b.pieces[first+1].Space = false
		}
	case s.Action:
		sub := b.Nodes[last].First
		b.pieces[sub-1].Space = false
		b.pieces[sub].Space = false
	case s.Fair:
		b.pieces[b.Nodes[last].First-1].Space = false
	case s.Path:
		for j := child; j != 0 && j != last; j = b.Next(j) {
			b.pieces[b.Nodes[j].First].Space = false
		}
	case s.Qualified, s.Subexpression:
		b.pieces[b.Nodes[child].End].Space = false
	case s.Call, s.Index:
		if child != 0 && b.Nodes[child].First == first {
			b.pieces[b.Nodes[child].End].Space = false
		}
	case s.Parameter, s.Constant, s.Recursive:
		if first+1 < end && b.Text(first+1) == "(" {
			b.pieces[first+1].Space = false
		}
	}
	// Delimiters and comma-separated elements share one layout decision.
	switch v.Kind {
	case s.Set, s.Tuple, s.Record, s.Function, s.FunctionSet, s.Image, s.Filter, s.Update, s.Group, s.Index, s.Call:
		open := first
		if (v.Kind == s.Index || v.Kind == s.Call) && child != 0 && b.Nodes[child].First == first {
			open = b.Nodes[child].End
		}
		if open+2 < end {
			b.group++
			g := b.group
			b.soft(open+1, inner, g, end)
			for j := child; j != 0; j = b.Next(j) {
				i := b.Nodes[j].First
				if i > open+1 && b.Text(i-1) == "," {
					b.soft(i, inner, g, end)
				}
			}
			b.soft(end-1, n, g, end)
			for j := child; j != 0; j = b.Next(j) {
				if b.Nodes[j].First < open {
					b.visit(j, n)
				} else {
					b.visit(j, inner)
				}
			}
			return
		}
	}
	for j := child; j != 0; j = b.Next(j) {
		c := b.Nodes[j]
		if c.Kind == s.List && c.First != first {
			b.hard(c.First, inner)
			b.visit(j, inner)
		} else {
			b.visit(j, n)
		}
	}
}

// Merge comments and protected spans into token order. A protected
// translation replaces every token and comment it covers with a single piece.
func (b *builder) document() []layout.Piece {
	text := b.File.Text
	doc := make([]layout.Piece, 0, len(b.pieces)+len(b.Comments))
	positions := make([]int, len(b.pieces))
	ci, pi := 0, 0
	var prev uint32
	comment := false
	for i, p := range b.pieces {
		token := b.Items[i]
		for ci < len(b.Comments) && int(b.Comments[ci].Before) == i {
			c := b.Comments[ci]
			ci++
			if c.Start < prev {
				continue
			}
			for pi < len(b.Protected) && b.Protected[pi].End <= c.Start {
				pi++
			}
			end := c.End
			if pi < len(b.Protected) && b.Protected[pi].Start == c.Start {
				end = b.Protected[pi].End
			}
			q := layout.Piece{Text: text[c.Start:end]}
			if b.File.Line(prev) == b.File.Line(c.Start) {
				q.Space = true
			} else {
				q.Lines = 1
				q.Indent = p.Indent
				// A standalone comment between declarations does not extend
				// the preceding definition into a multiline paragraph.
				q.Boundary = p.Boundary
			}
			doc = append(doc, q)
			prev = end
			comment = true
		}
		positions[i] = len(doc)
		if token.Start < prev {
			positions[i]--
			continue
		}
		if comment {
			if b.File.Line(prev) == b.File.Line(token.Start) {
				p.Gap = layout.Gap{Space: true}
				p.Paragraph = false
			} else {
				p.Gap = layout.Gap{Lines: 1, Indent: p.Indent}
			}
		}
		doc = append(doc, p)
		prev = token.End
		comment = false
	}
	for i := range doc {
		if doc[i].Group != 0 {
			doc[i].Through = positions[doc[i].Through]
		}
	}
	doc[0].Text = text[:b.Items[0].Start] + doc[0].Text
	doc[len(doc)-1].Text += text[b.PrimaryEnd():]
	return doc
}
