// Package model describes the configured obligations before evaluation.
package model

import (
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
)

// Origin distinguishes a configured value from an executable replacement.
// Even a satisfied check retains its name and declaration for binding evidence.
type Origin uint8

const (
	Original Origin = iota
	Replaced
	Satisfied
)

type Obligation struct {
	Origin  Origin
	Kind    string
	Request settings.Entry
	Expr    r.Expr
}

type Assignment struct {
	Setting  settings.Entry
	Scope    *r.Module // nil for a root setting
	From, To r.Reference
}

type Model struct {
	Deferred                           *source.Error // report at lowering after collecting all requested checks
	View, Symmetry, Alias              *r.Expr
	ConstantsOnly                      bool
	Project                            *r.Project
	Settings                           *settings.Config
	Assignments                        []Assignment
	Overrides                          *Overrides
	Assumptions                        []r.Expr
	Behavior, Constraints, Obligations []Obligation
	Postconditions                     []Obligation
	Checks                             []string
	Deadlock                           bool
}
