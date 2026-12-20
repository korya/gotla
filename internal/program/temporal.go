package program

import (
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

// Temporal holds facts shared by every monitor. Predicates and actions
// have separate dense indices, independent of the expression tape.
type Temporal struct {
	Predicates     []StatePredicate
	Actions        []FairAction
	Assumptions    []Fairness
	RequiredOnLoop []int // indices of [A]_v in <>[][A]_v behavior assumptions
	Goals          []Goal
}

// StatePredicate pairs one state test with its per-run quantifier binding.
type StatePredicate struct {
	Expr   int
	Domain *TemporalDomain
	Values []value.Word
}

// TemporalDomain lists nested bound groups and their flattened local slots.
// It is shared across all concrete instances of one clause.
type TemporalDomain struct {
	Groups, Slots []int
	Guard         *int // Optional pure test over the current binding.
	At            source.Location
}

// Generator identifies one complete alternative and the local holding
// its argument. Slot -1 matches all instances of an unparameterized action.
type Generator struct{ Group, Slot int }

// FairAction separates the existential search for a changing assignment
// from the predicate tested on an actual transition. Projection maps the
// caller's row into the instance's variables, or is nil for the root.
type FairAction struct {
	Generation          int  // one-based group of equivalent complete Next alternatives
	FullNext            bool // each changing concrete edge witnesses this action
	Entry, Occurs       int
	Disabled            *int // explicit state disjunct in []<>P \/ []<><<A>>_v
	OccurrenceOnly      bool // a recurring action tests edges without an enabledness search
	Projection, Changed []int
	Domain              *TemporalDomain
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
	Recurs            // []<>Q
	Stabilizes        // <>[]Q
	RecurringAction   // []<><<A>>_v
	InitialEventually // P => <>Q
	InitialAlways     // P => []Q
	AlwaysAfter       // [](P => []Q)
	SomeStabilizes    // [](\E i : P(i) => <>[]Q(i))
	StabilizesAfter   // [](P => <>[]Q)
)

type Goal struct {
	Name            string
	At              source.Location
	Kind            GoalKind
	Domain          *TemporalDomain // state goal template, expanded before exploration
	Trigger, Target int
	Alternatives    int      // Consecutive trigger and target columns for SomeStabilizes.
	Fairness        Fairness // also identifies the action for RecurringAction
}
