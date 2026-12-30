// Command gotla translates, formats, validates and checks existing TLA+ projects.
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/korya/gotla/internal/app/check"
	"github.com/korya/gotla/internal/app/formatfile"
	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/app/translate"
	"github.com/korya/gotla/internal/bind"
	"github.com/korya/gotla/internal/cli"
	"github.com/korya/gotla/internal/compile"
	"github.com/korya/gotla/internal/config"
	"github.com/korya/gotla/internal/eval"
	"github.com/korya/gotla/internal/files"
	"github.com/korya/gotla/internal/format"
	"github.com/korya/gotla/internal/optimize"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/pluscal"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/report"
	"github.com/korya/gotla/internal/resolve"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/safety"
	"github.com/korya/gotla/internal/search"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/store"
	"github.com/korya/gotla/internal/temporal"
	"github.com/korya/gotla/internal/trace"
	"github.com/korya/gotla/internal/value"
	"github.com/korya/gotla/internal/verify"
)

func run() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	loader := load.Loader{Inspect: pluscal.Inspect, Read: files.Read, Parse: parser.Parse, Standard: resolve.Standard}
	op := project.Operations{LoadForCheck: loader.ForCheck, Load: loader.Load, Read: files.Read, Resolve: resolve.Project, ParseConfig: config.Parse, Bind: bind.Model}
	c := cli.CLI{Validate: op.Validate, Check: check.Operations{Bind: op.Prepare, Lower: compile.Lower, Explore: explore}.Run, Create: files.Create, Write: report.Write, WriteEvents: report.WriteEvents}
	c.Format = formatfile.Operations{
		Open: files.OpenSource, Parse: parser.Parse, Preflight: verify.Preflight,
		Render: format.Render, Compare: verify.Compare,
	}.Run
	c.Translate = translate.Operations{Open: files.OpenSource, Parse: parser.Parse, Preflight: verify.Preflight, Generate: pluscal.Generate}.Run
	return c.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

func main() { os.Exit(run()) }

func explore(ctx context.Context, p *program.Program, limit uint32) (result.Result, error) {
	plan, err := optimize.Analyze(ctx, p)
	if err != nil {
		return result.Result{}, err
	}
	worker := eval.NewPlanned(plan)
	var batch temporal.EdgeBatch
	if p.Rendering == nil && p.Temporal != nil && !p.Effects && len(p.View) == 0 && p.ComputedView == nil {
		batch = eval.NewEdgeBatch(worker)
	}
	return execute(ctx, p, limit, worker, batch)
}
func execute(ctx context.Context, p *program.Program, limit uint32, worker *eval.Worker, batch temporal.EdgeBatch) (result.Result, error) {
	worker.Context = ctx
	if worker.Pool.Tracking() {
		worker.Pool.SetRenderContext(ctx)
	}
	p, err := worker.PrepareTemporal(p)
	if err != nil {
		return result.Result{}, err
	}
	groups, err := worker.PrepareSymmetry()
	if err != nil {
		return result.Result{}, err
	}
	var events *result.Events
	if p.Effects {
		events = &result.Events{}
		renderer := worker.Pool
		if renderer == nil {
			renderer = &value.Pool{Strings: p.Strings}
		}
		output := func(x value.Word, second *value.Word) error {
			text, ok, err := renderer.ModelText(x, result.MaxOutput, false)
			if err != nil {
				return err
			}
			if ok && second != nil {
				var right string
				right, ok, err = renderer.ModelText(*second, result.MaxOutput, false)
				if err != nil {
					return err
				}
				text += "  " + right
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if !ok {
				return result.ErrOutput
			}
			return events.Append(text, report.QuotedSize(text))
		}
		worker.Print = func(x value.Word) error { return output(x, nil) }
		worker.PrintPair = func(x, y value.Word) error { return output(x, &y) }
	}
	if err := worker.PrepareFunctions(); err != nil {
		return result.Result{Events: events}, err
	}
	predicates := safety.Checks{Code: p, Predicate: worker.Predicate, Pair: worker.Pair}
	if err := predicates.Before(); err != nil {
		return result.Result{Events: events}, err
	}
	visited := store.New(ctx, len(p.Variables), limit)
	var projected *store.Projected
	var storage search.Visited = visited
	if p.Composite {
		composite := store.WithPool(visited, worker.Pool)
		storage = store.WithPacking(composite)
		if len(p.View) > 0 || p.ComputedView != nil {
			if p.ComputedView != nil {
				view := eval.New(p)
				view.Context, view.Pool = ctx, worker.Pool
				projected = store.WithComputedView(composite, view.ViewKey)
			} else {
				projected = store.WithView(composite, p.View)
			}
			if p.Temporal != nil {
				projected.Policy = store.RejectMerge
				if p.TemporalView {
					projected.Policy = store.RetainTarget
				}
			}
			storage = projected
		}
		if len(groups) != 0 && p.Rendering != nil && p.Temporal == nil {
			return renderingFailure(p, value.ErrRenderingEvidence), nil
		}
		if len(groups) != 0 && p.Temporal == nil {
			storage = store.WithSymmetry(composite, groups)
		}
	}
	var rendered *store.Rendered
	if p.Rendering != nil && p.Rendering.Retain {
		rendered = store.WithRendering(storage, worker.Pool, p.Temporal != nil && len(p.Temporal.Actions) > 0)
		storage = rendered
	}
	successors := predicates
	successors.Predicate = worker.SuccessorPredicate
	checks := search.Checks{
		State:     predicates.State,
		Successor: successors.Successor(ctx, worker.InvariantClauses(), worker.ChangedPairs),
	}
	if len(p.Postconditions) > 0 {
		checks.Finished = worker.Finish
	}
	if p.Alias != nil {
		checks.Project = worker.Project
	}
	if len(p.Constraints)+len(p.ActionConstraints) > 0 {
		checks.Admit = predicates.Admit
	}
	if len(p.Actions) > 0 {
		checks.Edge = predicates.Edge
	}
	if t := p.Temporal; t != nil {
		facts := temporal.Evaluator{DirectSelf: p.Rendering != nil, Batch: batch, Lookup: storage.Lookup, Predicate: worker.TemporalPredicate, Occurs: worker.Occurs, Enabled: worker.Enabled}
		graph := new(temporal.Graph)
		checks.Record = graph.Recorder(worker.Generated(t))
		if projected != nil && p.TemporalView {
			checks.Record = func(from, to state.ID, via state.ActionID, fresh bool) error {
				return graph.RecordView(from, to, via, fresh, projected.Target)
			}
		}
		if rendered != nil && rendered.CompareEdges {
			record := checks.Record
			checks.Record = func(from, to state.ID, via state.ActionID, fresh bool) error {
				if from != 0 && rendered.Different {
					return value.ErrRenderingEvidence
				}
				return record(from, to, via, fresh)
			}
		}
		checks.Complete = func(ctx context.Context, count int) (result.Result, error) {
			if err := graph.Label(ctx, t, facts); err != nil {
				return result.Result{}, err
			}
			return check.Complete(ctx, p, count, func(goal program.Goal) (*result.Trace, error) {
				w, err := temporal.Check(ctx, graph, temporal.Monitor{Goal: goal, Assumptions: t.Assumptions, RequiredOnLoop: t.RequiredOnLoop})
				if err != nil || w == nil {
					return nil, err
				}
				actions, targets := graph.Transitions(w)
				return trace.Loop(ctx, p, storage, w.States, actions, w.Loop, checks.Project, targets)
			})
		}
	}
	var out result.Result
	trial := p.Rendering == nil && len(groups) > 0 && temporal.CanProveProgress(p)
	if trial {
		reduced := store.WithSymmetry(store.WithPool(store.New(ctx, len(p.Variables), limit), worker.Pool), groups)
		out, err = proveProgress(ctx, p, worker, reduced, checks)
	}
	if !trial || errors.Is(err, temporal.ErrConcrete) {
		var steps search.Steps = worker
		if worker.ReducesWitnesses() {
			steps = eval.SearchSteps{Worker: worker}
		}
		out, err = search.Explore(ctx, p, steps, storage, checks)
	}
	if err == nil && projected != nil && projected.Merged {
		out.Scope = "view"
		out.Message = "VIEW merged distinct states. This result applies only to the projected graph."
	}
	if worker.Pool.Tracking() && err == nil {
		err = worker.Pool.Charge(0)
	}
	if errors.Is(err, value.ErrRenderingEvidence) || errors.Is(err, value.ErrRenderingWitness) || errors.Is(err, value.ErrRenderingStorage) {
		out = renderingFailure(p, err)
		err = nil
	}
	if errors.Is(err, store.ErrViewCollision) {
		out = result.Result{Outcome: "incomplete", Kind: "unsupported", Cause: "unsupported:" + err.Error() + ". Use --temporal-view to check the projected graph.", Pending: p.Checks,
			File: p.ViewAt.File, Line: p.ViewAt.Line, Column: p.ViewAt.Column}
		err = nil
	}
	if errors.Is(err, store.ErrCapacity) {
		out = result.Result{Outcome: "incomplete", Cause: "state-limit", Pending: p.Checks}
		err = nil
	}
	if out.Outcome == "pass" && worker.Sampled {
		out.Message = "RandomElement was used. This result covers only the sampled inputs."
	}
	if !events.Empty() {
		out.Events = events
	}
	return out, err
}

// Only the reduced pass uses a rank instead of a graph. Keep its visited
// IDs, parent table and callbacks separate from any subsequent full search.
func proveProgress(ctx context.Context, p *program.Program, worker *eval.Worker, reduced *store.Symmetric, checks search.Checks) (result.Result, error) {
	var progress temporal.Progress
	checks.Record = progress.Record
	checks.Complete = func(ctx context.Context, count int) (result.Result, error) {
		facts := temporal.Evaluator{Predicate: worker.TemporalPredicate, Enabled: worker.Enabled}
		if err := progress.Prove(ctx, p.Temporal, reduced.Images, facts); err != nil {
			return result.Result{}, err
		}
		return result.Result{Outcome: "pass", Count: count, Completed: p.Checks, Exhaustive: true}, nil
	}
	return search.Explore(ctx, p, worker, reduced, checks)
}

func renderingFailure(p *program.Program, err error) result.Result {
	r := result.Result{Outcome: "incomplete", Kind: "unsupported", Cause: "unsupported:" + err.Error(), Pending: p.Checks}
	for j, i := range p.Code {
		if i.Op == program.ToString {
			at := p.Locations[j]
			r.File, r.Line, r.Column = at.File, at.Line, at.Column
			break
		}
	}
	return r
}
