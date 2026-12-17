package eval

import "github.com/korya/gotla/internal/source"

type runStats struct{ count, diameter int }

// Finish evaluates each model-wide postcondition once after a successful
// search. There is no distinguished final state in a branching graph.
func (w *Worker) Finish(count, diameter int) error {
	w.stats = &runStats{count, diameter}
	defer func() { w.stats = nil }()
	for _, rule := range w.code.Postconditions {
		ok, err := w.Predicate(rule.Expr, nil)
		if err != nil {
			return err
		}
		if !ok {
			return &source.Error{Kind: "postcondition", Property: rule.Name, Location: w.code.Locations[rule.Expr], Message: "false postcondition"}
		}
	}
	return nil
}
