package resolve

import (
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

// Standard module signatures are data. No reference tool or evaluator runs
// when importing a standard module.
var catalog = map[string][][]string{
	"Naturals":   {{"Nat"}, {}, {"+", "-", "*", "^", "%", "\\div", "..", "<", ">", "<=", ">=", "=<", "\\leq", "\\geq"}},
	"Integers":   {{"Int"}},
	"Sequences":  {{}, {"Seq", "Len", "Head", "Tail"}, {"Append", "SelectSeq", "\\o", "\\circ"}, {"SubSeq"}},
	"FiniteSets": {{}, {"IsFiniteSet", "Cardinality"}},
	"TLC":        {{"JavaTime", "Any"}, {"PrintT", "TLCGet", "Permutations", "TLCEval", "RandomElement", "ToString"}, {"Print", "Assert", "TLCSet", "SortSeq", ":>", "@@"}},
}

func Standard(n string) bool { return catalog[n] != nil }

func standard(n string, scope map[string]*r.Symbol) {
	if n == "Integers" {
		standard("Naturals", scope)
	}
	if n == "TLC" {
		standard("Sequences", scope)
		standard("FiniteSets", scope)
	}
	for arity, names := range catalog[n] {
		for _, name := range names {
			x := &r.Symbol{Name: name, Arity: arity, Kind: s.Definition}
			switch name {
			case "SelectSeq":
				x.Parameters = []int{0, 1}
			case "SortSeq":
				x.Parameters = []int{0, 2}
			}
			scope[name] = x
		}
	}
}
