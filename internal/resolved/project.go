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
	Name        string
	Kind        s.Kind
	Arity       int
	Level       Level
	Module      *Module
	ID          s.ID
	Instance    *Instance
	Context     *Instance
	Imported    *Symbol // source export of an anonymous import
	Substituted bool    // this import supplies its own bindings
	Parameters  []int
	Recursive   bool // declared with RECURSIVE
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
	Supplier *Reference // implicit WITH can name an export without a syntax reference
	Module   *Module
	ID       s.ID
	Env      *Instance
}

type Instance struct {
	Module    *Module
	Bindings  map[*Symbol]Expr
	Parent    *Instance
	Arguments bool // binds formals at a qualified use, leaving other names in scope
}

// Substitute looks through argument frames to the enclosing module boundary.
// Return the environment of the actual, outside the matched binding.
func (env *Instance) Substitute(x *Symbol) (Expr, bool) {
	for ; env != nil; env = env.Parent {
		if sub, ok := env.Bindings[x]; ok {
			sub.Env = Compose(sub.Env, env.Parent)
			return sub, true
		}
		if !env.Arguments {
			break
		}
	}
	return Expr{}, false
}

// Path records lexical qualifiers, innermost first. Only a use site has
// actual arguments. Neither argument values nor dynamic frames identify an export.
type Path struct {
	Depth     int
	Outer     *Path
	Namespace *Symbol
	Call      s.ID
	Arity     int
}

func (p *Path) Qualify(ns *Symbol, call s.ID) *Path {
	depth := 1
	if p != nil {
		depth += p.Depth
	}
	return &Path{Depth: depth, Outer: p, Namespace: ns, Call: call, Arity: p.Arguments() + ns.Arity}
}

func (p *Path) Arguments() int {
	if p == nil {
		return 0
	}
	return p.Arity
}

type Reference struct {
	Path   *Path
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
