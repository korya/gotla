// Package formatting supplies development-only differential checks.
package formatting

import (
	"strings"

	"github.com/korya/gotla/internal/syntax"
)

// Variants perturbs spacing and blank lines between adjacent tokens.
// Callers must establish equivalence before comparing canonical output.
func Variants(t *syntax.Tree, yield func(string)) {
	ending := t.LineEnding()
	for _, separator := range []string{"  ", "\t", " ", ending} {
		var out strings.Builder
		var pos uint32
		protected := 0
		for i, r := range t.Items[:t.Nodes[t.Root].End] {
			gap := t.File.Text[pos:r.Start]
			for protected < len(t.Protected) && t.Protected[protected].End <= pos {
				protected++
			}
			frozen := protected < len(t.Protected) && t.Protected[protected].Start < r.Start
			if !frozen && i > 0 {
				switch {
				case separator == ending:
					if strings.HasPrefix(gap, ending) {
						gap = ending + gap
					}
				case gap != "" && strings.Trim(gap, " \t") == "":
					gap = separator
				}
			}
			out.WriteString(gap)
			out.WriteString(t.Text(uint32(i)))
			pos = r.End
		}
		out.WriteString(t.File.Text[pos:])
		if out.String() != t.File.Text {
			yield(out.String())
		}
	}
}
