package model

import (
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
)

// Overrides is built once after binding all settings. Each leaf of the
// reverse path I!J!F can have independent root and module settings.
// Start with F and keep the most specific hit while walking J, then I.
type Overrides struct {
	entries map[*r.Symbol]*export
	all     []Assignment
}

type export struct {
	root   *Assignment
	module *Assignment
	outer  map[*r.Symbol]*export
}

func (o *Overrides) Assignments() []Assignment {
	if o == nil {
		return nil
	}
	return o.all
}

// Without substitutions an anonymous import shares the original identity.
// A substituted export still inherits a setting on its source module.
func identity(x *r.Symbol) *r.Symbol {
	for x != nil && x.Imported != nil && !x.Substituted {
		x = x.Imported
	}
	return x
}

func entry(m map[*r.Symbol]*export, x *r.Symbol) *export {
	if e := m[x]; e != nil {
		return e
	}
	e := new(export)
	m[x] = e
	return e
}

// Index retains the ordered assignments. Callers must freeze the slice
// before publishing the configured model.
func Index(all []Assignment) (*Overrides, *source.Error) {
	if len(all) == 0 {
		return nil, nil
	}
	o := &Overrides{entries: make(map[*r.Symbol]*export, len(all)), all: all}
	for i := range all {
		a := &all[i]
		x := a.From.Target
		if x == nil {
			return nil, &source.Error{Kind: "config-error", Message: "missing assignment target"}
		}
		outermost := identity(x)
		e := entry(o.entries, outermost)
		for p := a.From.Path; p != nil; p = p.Outer {
			if e.outer == nil {
				e.outer = make(map[*r.Symbol]*export)
			}
			outermost = identity(p.Namespace)
			e = entry(e.outer, outermost)
		}
		if a.Scope == nil {
			if e.root != nil {
				return nil, a.Setting.At.Error("config-error", "duplicate override %s", a.Setting.Name)
			}
			e.root = a
		} else if old := e.module; old == nil {
			e.module = a
		} else if old.Scope == a.Scope {
			return nil, a.Setting.At.Error("config-error", "duplicate override %s", a.Setting.Name)
		} else if old.Scope == outermost.Module {
			// A module that re-exports a shared declaration can override the
			// source module's setting, in either configuration order.
			e.module = a
		} else if a.Scope != outermost.Module {
			return nil, a.Setting.At.Error("unsupported", "conflicting re-export settings for %s", a.Setting.Name)
		}
	}
	return o, nil
}

// Lookup uses only the path written at the reference. In particular,
// expanding I!Use does not turn an internal F into a reference to I!F.
func (o *Overrides) Lookup(ref r.Reference) *Assignment {
	if o == nil || ref.Target == nil {
		return nil
	}
	x := identity(ref.Target)
	e := o.entries[x]
	var best *Assignment
	for p := ref.Path; e != nil; p = p.Outer {
		if e.module != nil {
			best = e.module
		}
		if p == nil {
			if e.root != nil {
				return e.root
			}
			break
		}
		e = e.outer[identity(p.Namespace)]
	}
	// A substituted import can inherit a source-module setting. Never
	// inherit an exact root setting made on another exported copy.
	for best == nil && x.Imported != nil {
		x = identity(x.Imported)
		if e := o.entries[x]; e != nil {
			best = e.module
		}
	}
	return best
}

// Has reports whether a shortcut for this declaration could bypass any
// configured use. A conservative miss of an optimization is safe.
func (o *Overrides) Has(x *r.Symbol) bool {
	if o == nil {
		return false
	}
	for ; x != nil; x = x.Imported {
		if o.entries[x] != nil {
			return true
		}
	}
	return false
}
