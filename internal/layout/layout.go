// Package layout renders an ordered document. Pieces own the gap to their left.
// Groups share a decision, so a collection breaks at all separators or none.
package layout

import (
	"context"
	"strings"
)

// A zero Gap joins adjacent text. Lines is the number of newlines when
// broken. A nonzero Group makes that break conditional on fitting the group.
type Gap struct {
	Space          bool
	Lines, Indent  int
	Group, Through int
}

type Piece struct {
	Gap
	Text string
	// Paragraph marks a block that needs blank lines between adjacent
	// paragraphs when either block spans multiple lines.
	Paragraph bool
	Boundary  bool
}

// advance uses the same one-based UTF-16 column convention as source.Position,
// represented here as the number of occupied columns.
func advance(column int, text string) int {
	for _, r := range text {
		switch {
		case r == '\n' || r == '\r':
			column = 0
		case r == '\t':
			column += 8 - column%8
		case r > 0xffff:
			column += 2
		default:
			column++
		}
	}
	return column
}

// fits looks through the fixed suffix (e.g. a closing bracket) but stops at
// the next independent break. Lookahead is limited by the column budget.
func fits(doc []Piece, i, end, col, width int) bool {
	for ; i < len(doc); i++ {
		p := doc[i]
		if p.Lines > 0 {
			if i > end {
				return true
			}
			if p.Group == 0 {
				return false
			}
		}
		if p.Space {
			col++
		}
		if strings.ContainsAny(p.Text, "\r\n") {
			return false
		}
		col = advance(col, p.Text)
		if col > width {
			return false
		}
	}
	return true
}

func Render(ctx context.Context, doc []Piece, width int, ending string) ([]byte, error) {
	ends := map[int]int{}
	for i, p := range doc {
		if p.Group != 0 {
			ends[p.Group] = max(ends[p.Group], i, p.Through)
		}
	}
	broken := map[int]bool{}
	lines := make([]int, len(doc))
	col := 0
	prev, prior := -1, -1
	multi := false
	finish := func() {
		if prev >= 0 && doc[prev].Paragraph && multi {
			if prior >= 0 && doc[prior].Paragraph {
				lines[prev] = max(2, lines[prev])
			}
		}
	}
	for i, p := range doc {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p.Boundary {
			finish()
			if multi && prev >= 0 && doc[prev].Paragraph && p.Paragraph {
				lines[i] = 2
			}
			prior, prev = prev, i
			multi = false
		}
		br := p.Lines > 0
		if p.Group != 0 {
			var ok bool
			br, ok = broken[p.Group]
			if !ok {
				br = !fits(doc, i, ends[p.Group], col, width)
				broken[p.Group] = br
			}
		}
		if br {
			lines[i] = max(lines[i], p.Lines)
			col = p.Indent
			if !p.Boundary {
				multi = true
			}
		} else if p.Space {
			col++
		}
		col = advance(col, p.Text)
	}
	finish()
	var out strings.Builder
	for i, p := range doc {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if lines[i] > 0 {
			out.WriteString(strings.Repeat(ending, lines[i]))
			out.WriteString(strings.Repeat(" ", p.Indent))
		} else if p.Space {
			out.WriteByte(' ')
		}
		out.WriteString(p.Text)
	}
	return []byte(out.String()), nil
}
