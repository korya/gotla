package pluscal

import (
	"regexp"
	"strings"

	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

type Options struct {
	At                                     source.Span
	Fairness                               string // wf, sf, wfNext, nof or empty
	Termination, NoDoneDisjunct, AddLabels bool
	LabelRoot                              string
}

var directive = regexp.MustCompile("\\bPlusCal[ \\t\\r\\n]+options[ \\t\\r\\n]*\\(")

// Java uses the first options directive, including preamble and postscript.
// Do not mistake a TLA+ string literal in the module for an option.
func options(t syntax.Tokens, algorithm uint32) Options {
	o := Options{LabelRoot: "Lbl_"}
	read := func(start, end uint32) bool {
		s := t.File.Text[start:end]
		loc := directive.FindStringIndex(s)
		if loc == nil {
			return false
		}
		body, _, ok := strings.Cut(s[loc[1]:], ")")
		o.At = t.File.At(start+uint32(loc[0]), start+uint32(loc[1]+len(body)))
		if !ok {
			panic(o.At.Error("syntax-error", "unterminated PlusCal options"))
		}
		o.At.End++
		fields := strings.Fields(strings.ReplaceAll(body, ",", " "))
		for i := 0; i < len(fields); i++ {
			k := strings.TrimPrefix(fields[i], "-")
			switch k {
			case "wf", "sf", "wfNext", "nof":
				if o.Fairness != "" {
					panic(o.At.Error("syntax-error", "conflicting PlusCal fairness options"))
				}
				o.Fairness = k
			case "termination":
				o.Termination = true
			case "noDoneDisjunct":
				o.NoDoneDisjunct = true
			case "label", "reportLabels":
				o.AddLabels = true
			case "labelRoot":
				i++
				if i == len(fields) || !scan.Name(fields[i]) {
					panic(o.At.Error("syntax-error", "expected PlusCal label root"))
				}
				o.LabelRoot = fields[i]
			case "nocfg": // The native translator never modifies configurations.
			default:
				panic(o.At.Error("unsupported", "unsupported PlusCal option %q", fields[i]))
			}
		}
		if o.Termination && o.Fairness == "" {
			o.Fairness = "wf"
		}
		return true
	}
	if len(t.Items) > 0 && read(0, t.Items[0].Start) {
		return o
	}
	for _, c := range t.Comments {
		end := c.End
		if c.Start <= algorithm && algorithm < end {
			end = algorithm
		}
		if read(c.Start, end) {
			return o
		}
	}
	if n := len(t.Items); n > 0 {
		read(t.Items[n-1].End, uint32(len(t.File.Text)))
	}
	return o
}
