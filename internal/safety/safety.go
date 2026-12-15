// Package safety checks named predicates without controlling exploration.
package safety

import (
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

type Checks struct {
	Code      *program.Program
	Pair      func(int, state.View, state.View) (bool, error)
	Predicate func(int, state.View) (bool, error)
}

func (c Checks) Before() error {
	for _, group := range []struct {
		rules     []program.Rule
		kind, msg string
	}{
		{c.Code.Assumptions, "assumption", "false assumption"},
		{c.Code.Constants, "constant-false", "constant invariant is false"},
	} {
		for _, rule := range group.rules {
			ok, err := c.Predicate(rule.Expr, nil)
			if err != nil {
				return err
			}
			if !ok {
				return &source.Error{Kind: group.kind, Message: group.msg, Property: rule.Name, Location: c.Code.Locations[rule.Expr]}
			}
		}
	}
	return nil
}

func (c Checks) State(row state.View, seed bool) (string, program.Rule, error) {
	for _, rule := range c.Code.Invariants {
		ok, err := c.Predicate(rule.Expr, row)
		if err != nil || !ok {
			return "invariant", rule, err
		}
	}
	if seed {
		for _, rule := range c.Code.Initial {
			ok, err := c.Predicate(rule.Expr, row)
			if err != nil || !ok {
				return "initial", rule, err
			}
		}
	}
	return "", program.Rule{}, nil
}
func (c Checks) Admit(from, to state.View) (bool, error) {
	for _, r := range c.Code.Constraints {
		if ok, err := c.Predicate(r.Expr, to); err != nil || !ok {
			return false, err
		}
	}
	if from != nil {
		for _, r := range c.Code.ActionConstraints {
			if ok, err := c.Pair(r.Expr, from, to); err != nil || !ok {
				return false, err
			}
		}
	}
	return true, nil
}
func (c Checks) Edge(from, to state.View) (program.Rule, error) {
	for _, r := range c.Code.Actions {
		if ok, err := c.Pair(r.Expr, from, to); err != nil || !ok {
			return r, err
		}
	}
	return program.Rule{}, nil
}
