// Package verify checks a formatting candidate independently of the renderer.
package verify

import (
	"fmt"
	"strings"

	"github.com/korya/gotla/internal/syntax"
)

// Preflight rejects uncertain boundaries before any source is rendered.
func Preflight(t *syntax.Tree) error {
	if t == nil || t.Root == 0 || t.Ambiguous {
		return fmt.Errorf("missing tree or ambiguous translation markers")
	}
	end := t.PrimaryEnd()
	var last uint32
	for _, r := range t.Protected {
		if r.Start < last || r.Start < end && r.End > end {
			return fmt.Errorf("overlapping protected regions at byte %d", r.Start)
		}
		last = r.End
	}
	p := 0
	for _, c := range t.Comments {
		text := t.File.Text[c.Start:c.End]
		marker := syntax.Marker(text)
		if marker == syntax.NoMarker {
			// Unusual whitespace can disguise a marker. Refuse it even
			// when the scanner cannot establish an exact boundary.
			if strings.HasPrefix(text, "\\*") {
				fields := strings.Fields(strings.TrimLeft(text[2:], "*"))
				if len(fields) >= 2 && fields[1] == "TRANSLATION" && (fields[0] == "BEGIN" || fields[0] == "END") {
					return fmt.Errorf("uncertain translation boundary on line %d", t.File.Line(c.Start))
				}
			}
			continue
		}
		for p < len(t.Protected) && t.Protected[p].End <= c.Start {
			p++
		}
		if p == len(t.Protected) || marker == syntax.BeginTranslation && t.Protected[p].Start != c.Start || marker == syntax.EndTranslation && t.Protected[p].End != c.End {
			return fmt.Errorf("uncertain translation boundary on line %d", t.File.Line(c.Start))
		}
	}
	return nil
}

// Equal trees may use different arena indices and byte offsets.
func structure(a, b *syntax.Tree, x, y syntax.ID) error {
	for x != 0 && y != 0 {
		l, r := a.Nodes[x], b.Nodes[y]
		if l.Kind != r.Kind || l.Head != r.Head || l.First != r.First || l.End != r.End {
			return fmt.Errorf("grouping changed near token %d", l.First)
		}
		if err := structure(a, b, l.Child, r.Child); err != nil {
			return err
		}
		x, y = l.Next, r.Next
	}
	if x != y {
		return fmt.Errorf("child count changed")
	}
	return nil
}

func Compare(a, b *syntax.Tree) error {
	if err := Preflight(a); err != nil {
		return err
	}
	if err := Preflight(b); err != nil {
		return err
	}
	if len(a.Items) != len(b.Items) || len(a.Companions) != len(b.Companions) {
		return fmt.Errorf("token or module count changed")
	}
	for i := range a.Items {
		j := uint32(i)
		if a.Text(j) != b.Text(j) {
			return fmt.Errorf("token %d changed", j)
		}
	}
	if err := structure(a, b, a.Root, b.Root); err != nil {
		return err
	}
	for i, x := range a.Companions {
		if err := structure(a, b, x, b.Companions[i]); err != nil {
			return err
		}
	}
	if a.File.Text[:a.Items[0].Start] != b.File.Text[:b.Items[0].Start] || a.File.Text[a.PrimaryEnd():] != b.File.Text[b.PrimaryEnd():] {
		return fmt.Errorf("preamble or module suffix changed")
	}
	if len(a.Protected) != len(b.Protected) || len(a.Comments) != len(b.Comments) {
		return fmt.Errorf("protected range or comment count changed")
	}
	for i, r := range a.Protected {
		s := b.Protected[i]
		if a.File.Text[r.Start:r.End] != b.File.Text[s.Start:s.End] {
			return fmt.Errorf("protected region %d changed", i)
		}
	}
	for i, c := range a.Comments {
		d := b.Comments[i]
		if c.Before != d.Before || a.File.Text[c.Start:c.End] != b.File.Text[d.Start:d.End] || attachment(a, i) != attachment(b, i) {
			return fmt.Errorf("comment changed near line %d", a.File.Line(c.Start))
		}
	}
	ending := a.LineEnding()
	var err error
	b.Breaks(func(s string) bool {
		if s != ending {
			err = fmt.Errorf("line ending changed")
			return false
		}
		return true
	})
	return err
}

// Each comment has two edges. Either neighbour can itself be a comment.
func attachment(t *syntax.Tree, i int) [2]bool {
	c := t.Comments[i]
	var edges [2]bool
	if i > 0 && t.Comments[i-1].Before == c.Before {
		edges[0] = t.File.Line(t.Comments[i-1].End) == t.File.Line(c.Start)
	} else if c.Before > 0 {
		edges[0] = t.File.Line(t.Items[c.Before-1].End) == t.File.Line(c.Start)
	}
	if i+1 < len(t.Comments) && t.Comments[i+1].Before == c.Before {
		edges[1] = t.File.Line(c.End) == t.File.Line(t.Comments[i+1].Start)
	} else if int(c.Before) < len(t.Items) {
		edges[1] = t.File.Line(c.End) == t.File.Line(t.Items[c.Before].Start)
	}
	return edges
}
