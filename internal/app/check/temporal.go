package check

import (
	"context"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
)

// Complete runs only after safety exhausts the frontier. A name with
// several components remains unresolved until all pass or one fails.
func Complete(ctx context.Context, p *program.Program, count int, analyze func(program.Goal) (*result.Trace, error)) (result.Result, error) {
	for i, g := range p.Temporal.Goals {
		if err := ctx.Err(); err != nil {
			return result.Result{}, err
		}
		tr, err := analyze(g)
		if err != nil {
			return result.Result{}, err
		}
		if err = ctx.Err(); err != nil {
			return result.Result{}, err
		}
		if tr == nil {
			continue
		}
		out := result.Result{Outcome: "violation", Kind: "temporal", Property: g.Name, File: g.At.File, Line: g.At.Line, Column: g.At.Column, Trace: tr}
		pending := make(map[string]bool)
		for _, post := range p.Postconditions {
			pending[post.Name] = true
		}
		for _, later := range p.Temporal.Goals[i+1:] {
			pending[later.Name] = true
		}
		for _, name := range p.Checks {
			if name != g.Name && pending[name] {
				out.Pending = append(out.Pending, name)
			} else {
				out.Completed = append(out.Completed, name)
			}
		}
		return out, nil
	}
	return result.Result{Outcome: "pass", Count: count, Exhaustive: true, Completed: p.Checks}, nil
}
