// Package syntax describes immutable parsed modules. Index zero means no node.
// Token intervals and byte ranges are half open. Siblings are in source order.
package syntax

import (
	"strings"

	"github.com/korya/gotla/internal/source"
)

type ID = uint32
type Kind uint8

const (
	Module Kind = iota
	Extends
	Constant
	Variable
	Recursive
	Definition
	Function
	Instance
	Substitute
	Parameter
	Local
	Assume
	Theorem
	Proof
	Step
	Sequent
	New
	Ref
	Literal
	Group
	Unary
	Binary
	List
	Tuple
	Set
	Filter
	Image
	Record
	Field
	FunctionSet
	Update
	Path
	Index
	Call
	Select
	Qualified
	Lambda
	Bound
	Quantifier
	Let
	If
	Case
	Arm
	Action
	Fair
	Label
	ProofDef
	Subexpression
	KindCount // Number of distinct syntax kinds.
)

type Node struct {
	First, End, Head uint32
	Child, Next      ID
	Kind             Kind
}

type Comment struct {
	source.Range
	Before uint32
}

type Tokens struct {
	File      *source.File
	Items     []source.Range
	Comments  []Comment
	Ambiguous bool
	Protected []source.Range
}

func (t *Tokens) Text(i uint32) string {
	if i >= uint32(len(t.Items)) {
		return ""
	}
	r := t.Items[i]
	return t.File.Text[r.Start:r.End]
}

func (t *Tokens) Span(i uint32) source.Span {
	if i >= uint32(len(t.Items)) {
		end := uint32(len(t.File.Text))
		return t.File.At(end, end)
	}
	return source.Span{File: t.File, Range: t.Items[i]}
}

// Reconstruct interleaves the original gaps with the token spellings.
// This works even on a partial token stream after a syntax error.
func (t *Tokens) Reconstruct() string {
	var out strings.Builder
	out.Grow(len(t.File.Text))
	var last uint32
	for i, r := range t.Items {
		out.WriteString(t.File.Text[last:r.Start])
		out.WriteString(t.Text(uint32(i)))
		last = r.End
	}
	out.WriteString(t.File.Text[last:])
	return out.String()
}

type Tree struct {
	Tokens
	Nodes      []Node
	Root       ID
	Companions []ID // Other top-level modules in the same source snapshot.
}

func (t *Tree) Name(i ID) string { return t.Text(t.Nodes[i].Head) }

func (t *Tree) At(i ID) source.Span { return t.Span(t.Nodes[i].Head) }

func (t *Tree) First(i ID) ID { return t.Nodes[i].Child }

func (t *Tree) Next(i ID) ID { return t.Nodes[i].Next }

func (t *Tree) Last(i ID) ID {
	j := t.First(i)
	for t.Next(j) != 0 {
		j = t.Next(j)
	}
	return j
}

// DeclaredInfix reports whether the module supplies this infix operator.
func DeclaredInfix(op string) bool {
	switch op {
	case "**", "++", "^^", "&", "|", "(-)", "\\prec", "\\preceq", "\\succ":
		return true
	}
	return false
}
