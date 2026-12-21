// Package pluscal parses and binds an embedded algorithm without changing
// the enclosing TLA+ module or its saved translation.
package pluscal

import (
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

type Algorithm struct {
	Name                          source.Span
	Comment                       source.Span
	Braces, Fair                  bool
	Options                       Options
	Globals                       []Declaration
	Definitions                   []*syntax.Tree
	Macros, Procedures, Processes []Routine
	Body                          []*Statement
}

type Declaration struct {
	Name  source.Span
	In    bool         // \in rather than =.
	Value *syntax.Tree // nil means defaultInitValue.
}

type Fairness uint8

const (
	Default Fairness = iota
	Weak
	Strong
	Excluded
)

type Routine struct {
	Name   source.Span
	Fair   Fairness
	Domain *syntax.Tree // Only a process has an id or a set of ids.
	In     bool
	Params []source.Span
	Locals []Declaration
	Body   []*Statement
}

type Kind uint8

const (
	Assign Kind = iota
	If
	While
	Either
	With
	Await
	Assert
	Print
	Skip
	Goto
	Call
	Return
	MacroCall
)

type Assignment struct {
	Target, Value *syntax.Tree
}

type Branch struct {
	Guard *syntax.Tree // nil for else, either and with.
	Body  []*Statement
}

// All expression nodes retain token offsets into the original module.
type Statement struct {
	Kind            Kind
	At, Label, Name source.Span
	Modifier        Fairness
	Args            []*syntax.Tree
	Writes          []Assignment
	Bindings        []Declaration
	Branches        []Branch
}
