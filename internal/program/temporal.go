package program

import (
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

// Temporal holds facts shared by every monitor. Predicates and actions
// have separate dense indices, independent of the expression tape.
type Temporal struct {
	Predicates  []int
	Actions     []FairAction
	Assumptions []Fairness
	Goals       []Goal
}

// FairDomain lists nested bound groups and their flattened local slots.
// It is shared across all concrete instances of one clause.
type FairDomain struct {
	Groups, Slots []int
	At            source.Location
}

// FairAction separates the existential search for a changing assignment
// from the predicate tested on an actual transition. Projection maps the
// caller's row into the instance's variables, or is nil for the root.
type FairAction struct {
	Entry, Occurs       int
	Projection, Changed []int
	Domain              *FairDomain
	Values              []value.Word // set only on the worker's copy
}

type Fairness struct {
	Action int
	Strong bool
}

type GoalKind uint8

const (
	Eventually GoalKind = iota
	LeadsTo
	Fair
)

type Goal struct {
	Name            string
	At              source.Location
	Kind            GoalKind
	Trigger, Target int
	Fairness        Fairness
}
