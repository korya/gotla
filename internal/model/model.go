// Package model describes the configured obligations before evaluation.
package model

import (
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
)

type Obligation struct {
	Kind    string
	Request settings.Entry
	Expr    r.Expr
}

type Assignment struct {
	Setting             settings.Entry
	Target, Replacement *r.Symbol
}

type Model struct {
	View, Symmetry, Alias              *r.Expr
	ConstantsOnly                      bool
	Project                            *r.Project
	Settings                           *settings.Config
	Assignments                        []Assignment
	Assumptions                        []r.Expr
	Behavior, Constraints, Obligations []Obligation
	Postconditions                     []Obligation
	Checks                             []string
	Deadlock                           bool
}
