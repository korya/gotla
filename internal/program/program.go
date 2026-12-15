// Package program describes an immutable scalar program. No instruction
// holds a reference to the module graph, resolver or compiler.
package program

import (
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

type Op uint8

const (
	Literal Op = iota
	Current
	Candidate
	Not
	Boolean
	And
	Or
	Add
	Mod
	Equal
	Less
	LessEqual
	Greater
	GreaterEqual
	// Control instructions use A for a slot or jump target, B for an expression.
	Bind
	Guard
	Split
	Jump
	Emit
	Mark
)

type Instr struct {
	Op    Op
	A, B  int
	Value value.Word
}

type Step struct {
	Name string
	At   source.Location
}

type Rule struct {
	Name string
	Expr int
}

// Program uses separate tapes for expressions (Code) and action control
// (Flow). Init and Next are entry points into Flow. Expression operands
// index Code, except And and Or which reference a range in Args. Locations
// run parallel to Code. Step zero identifies seed generation.
type Program struct {
	Variables, Strings, Checks                  []string
	Deadlock                                    string
	Args                                        []int
	Flow                                        []Instr
	Code                                        []Instr
	Locations                                   []source.Location
	Init, Next                                  int
	Steps                                       []Step
	Assumptions, Constants, Initial, Invariants []Rule
}
