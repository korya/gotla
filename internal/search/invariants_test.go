package search

import (
	"testing"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

func TestSuccessorChecks(t *testing.T) {
	// Both seeds must be checked in full. The first edge returns to a seed
	// and the last destination is outside the constraint.
	g := graph{seeds: []int{0, 1}, edges: [][]int{{1, 2, 3}, {0}, {0}}}
	var seeds, successors, edges int
	checks := Checks{
		State: func(row state.View, seed bool) (string, program.Rule, error) {
			if !seed {
				t.Fatal("successor called State")
			}
			seeds++
			return valid(row, seed)
		},
		Successor: func(from, row state.View) (string, program.Rule, error) {
			successors++
			if from[0] != 0 || int(row[0]) != 4*(successors+1) {
				t.Fatal(from, row)
			}
			return valid(row, false)
		},
		Admit: func(_, row state.View) (bool, error) { return row[0] != 12, nil },
		Edge:  func(_, row state.View) (program.Rule, error) { edges++; return program.Rule{}, nil },
	}
	r, err := Explore(t.Context(), machine(), g, newDictionary(), checks)
	if err != nil || !r.Exhaustive || r.Count != 3 || seeds != 2 || successors != 2 || edges != 5 {
		t.Fatal(r, err, seeds, successors, edges)
	}
}
