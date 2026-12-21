package syntax

import (
	"strings"

	"github.com/korya/gotla/internal/source"
)

// PrimaryEnd excludes all following prose and companion modules.
func (t *Tree) PrimaryEnd() uint32 { return t.Items[t.Nodes[t.Root].End-1].End }

// Breaks visits line endings in editable whitespace, never inside a token,
// comment, translation, preamble or suffix. Stop when visit returns false.
func (t *Tree) Breaks(visit func(string) bool) {
	var end uint32
	ci, pi := 0, 0
	gap := func(next source.Range) bool {
		start := end
		end = next.End
		for pi < len(t.Protected) && t.Protected[pi].End <= start {
			pi++
		}
		if pi < len(t.Protected) && t.Protected[pi].Start < next.Start {
			return true
		}
		text := t.File.Text[start:next.Start]
		for {
			i := strings.IndexAny(text, "\r\n")
			if i < 0 {
				return true
			}
			n := 1
			if strings.HasPrefix(text[i:], "\r\n") {
				n++
			}
			if !visit(text[i : i+n]) {
				return false
			}
			text = text[i+n:]
		}
	}
	for i, r := range t.Items[:t.Nodes[t.Root].End] {
		for ci < len(t.Comments) && t.Comments[ci].Before == uint32(i) {
			if !gap(t.Comments[ci].Range) {
				return
			}
			ci++
		}
		if !gap(r) {
			return
		}
	}
}

func (t *Tree) LineEnding() string {
	e := "\n"
	t.Breaks(func(v string) bool { e = v; return false })
	return e
}
