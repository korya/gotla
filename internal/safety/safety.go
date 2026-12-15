// Package safety checks named predicates without controlling exploration.
package safety

import (
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

type Checks struct {
	Code      *program.Program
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

func (c Checks) State(row state.View, seed bool) (kind, property string, err error) {
	for _, rule := range c.Code.Invariants {
		ok, err := c.Predicate(rule.Expr, row)
		if err != nil {
			return "", "", err
		}
		if !ok {
			return "invariant", rule.Name, nil
		}
	}
	if seed {
		for _, rule := range c.Code.Initial {
			ok, err := c.Predicate(rule.Expr, row)
			if err != nil {
				return "", "", err
			}
			if !ok {
				return "initial", rule.Name, nil
			}
		}
	}
	return "", "", nil
}
