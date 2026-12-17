// Package resolved holds identities and bindings for one immutable project.
package resolved

import (
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

type Level uint8

const (
	Constant Level = iota
	State
	Action
	Temporal
)

type Symbol struct {
	Name       string
	Kind       s.Kind
	Arity      int
	Level      Level
	Module     *Module
	ID         s.ID
	Instance   *Instance
	Context    *Instance
	Parameters []int
	Recursive  bool // declared with RECURSIVE
	// Formal parameters carry level limits inferred from their uses.
	Formals  []*Symbol
	MaxLevel Level
}

func (x *Symbol) At() source.Span {
	if x.Module == nil {
		return source.Span{}
	}
	return x.Module.Unit.Tree.At(x.ID)
}

type Expr struct {
	Module *Module
	ID     s.ID
	Env    *Instance
}

type Instance struct {
	Module   *Module
	Bindings map[*Symbol]Expr
	Parent   *Instance
}

type Reference struct {
	Target *Symbol
	Env    *Instance
}

type Module struct {
	Unit               *s.Unit
	Exports            map[string]*Symbol
	LocalStandard      map[string]*Symbol // visible to module-qualified configuration overrides
	Refs               map[s.ID]Reference
	RecursiveFunctions map[s.ID]bool // function declarations referenced in their own bodies
	Levels             []Level
	Assumptions        []Expr
}

type Project struct {
	Graph   *s.Graph
	Root    *Module
	Modules map[*s.Unit]*Module
}

// Compose attaches an outer environment to a nested reference without
// changing the shared declarations or any existing binding.
func Compose(inner, outer *Instance) *Instance {
	if inner == nil {
		return outer
	}
	if outer == nil {
		return inner
	}
	copy := *inner
	copy.Parent = Compose(inner.Parent, outer)
	return &copy
}
