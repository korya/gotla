// Package optimize prepares immutable execution plans for compiled models.
package optimize

import (
	"context"
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// Analyze never changes code. A plan can be shared across independent workers.
func Analyze(ctx context.Context, code *p.Program) (*p.Plan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	plan := &p.Plan{Program: code}
	a := analysis{ctx: ctx, original: code, plan: plan, budget: 16 * len(code.Code)}
	if code.Rendering != nil {
		// The call cache replays fresh results. Other rewrites can discard
		// constructor order or bypass a required comparison.
		a.calls()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return plan, nil
	}
	plan.DirectSets = true
	if !code.Composite && code.Locals == 0 {
		a.scalarActions()
		a.generation()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return plan, nil
	}
	a.recursion()
	a.functions()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.calls()
	a.operands()
	a.paths()
	a.actions()
	a.dependencies()
	a.choices()
	a.threadJumps()
	a.invariantMemo()
	a.projectionBudget = 64 * len(code.Code)
	a.invariants()
	a.filters()
	a.generation()
	a.quantifiedActions()
	a.identities()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return plan, nil
}

// Each lexical application gets its own frame. Its self-references precede
// the body on the instruction tape, while the outer application follows it.
// Leave single-call recursion and effectful bodies on the ordinary path.
func (a *analysis) recursion() {
	c := a.original
	var remaining []uint8
	for j, f := range c.Indexed {
		if !f.Recursive || f.Width != 1 || len(f.Groups) != 1 || c.Code[f.Body].Effect {
			continue
		}
		b := c.Bounds[f.Groups[0]]
		if b.Tuple || b.Domain != p.DomainNat && b.Domain != p.DomainInt {
			continue
		}
		if remaining == nil {
			remaining = make([]uint8, len(c.Indexed))
		}
		remaining[j] = 2 // require at least two self-references
	}
	if remaining == nil {
		return
	}
	for id, i := range c.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.IndexCall || remaining[i.A] == 0 || id >= c.Indexed[i.A].Body {
			continue
		}
		remaining[i.A]--
		if remaining[i.A] == 0 {
			if a.plan.RecursiveMemo == nil {
				a.plan.RecursiveMemo = make([]bool, len(c.Indexed))
			}
			a.plan.RecursiveMemo[i.A] = true
		}
	}
}

type analysis struct {
	ctx              context.Context
	original         *p.Program
	plan             *p.Plan
	budget           int
	projectionBudget int
}

// Clone the instruction slice only when the first replacement is known.
func (a *analysis) replace(id int, instr p.Instr) {
	if a.plan.Program == a.original {
		view := *a.original
		view.Code = slices.Clone(view.Code)
		a.plan.Program = &view
	}
	a.plan.Program.Code[id] = instr
}

// Recursive entry installs actuals in the original formal slots. Never
// bypass them, even if the outer call supplied a literal.
func (a *analysis) operands() {
	c := a.original
	if c.Locals == 0 {
		return
	}
	protected := make([]bool, c.Locals)
	for id, i := range c.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op == p.Recur {
			f := c.Frames[c.Args[i.A]]
			for k := range i.B - i.A - 1 {
				protected[f.First+k] = true
			}
		}
	}
	// Operands precede their uses. A forwarded Save still addresses its
	// original slot, whose own scope must remain in place.
	for id, orig := range c.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if orig.Effect {
			if orig.Op == p.Save {
				protected[orig.A] = true
			}
			continue
		}
		code := a.plan.Program.Code
		i := code[id]
		switch i.Op {
		case p.Save:
			x := code[i.B]
			if !protected[i.A] && i.Value == 0 && !x.Effect &&
				(x.Op == p.Local || x.Op == p.Literal || x.Op == p.Fixed || x.Op == p.Save && x.Value == 0) {
				a.replace(id, x)
			} else {
				protected[i.A] = true
			}
		case p.Scope:
			if slices.Contains(protected[i.A:i.B], true) {
				continue
			}
			// Keep the body ID for diagnostics and avoid exposing a constructor
			// to special treatment by membership or enumeration.
			body := int(i.Value)
			if code[body].Op == p.Forward {
				body = code[body].A
			}
			a.replace(id, p.Instr{Op: p.Forward, A: body})
		case p.Apply:
			x, k := code[i.A], code[i.B]
			if x.Op == p.Local && k.Op == p.Literal && value.KindOf(k.Value) < value.Set {
				a.plan.Fields = true
				a.replace(id, p.Instr{Op: p.Field, A: x.A, Value: k.Value})
			}
		}
	}
}

// The compiler emits each body contiguously. References outside it must
// be fixed constants or formal arguments. Reject reads of enclosing frames.
func (a *analysis) calls() {
	for _, call := range a.original.Calls {
		if a.ctx.Err() != nil {
			return
		}
		c := a.original
		i := c.Code[call.Site]
		if i.Effect || len(call.Args) == 0 || len(call.Args) > 4 {
			continue
		}
		if call.Site-call.Start > a.budget {
			continue
		}
		a.budget -= call.Site - call.Start
		if !a.closedLoop(call, i.A) {
			continue
		}
		if a.plan.Calls == nil {
			a.plan.Calls = make(map[int][]int)
		}
		a.plan.Calls[call.Site] = call.Args
		i.Op = p.CachedCall
		a.replace(call.Site, i)
	}
}

// The resolver binds every function domain in the enclosing scope. Only
// the body sees the function binders. The compiler emits an ordinary
// lookup inline, so closedLoop checks those reads in the same tape scan.
// Shared fixed constants can precede the call. Other external operands,
// prepared tables and functions carrying their own environment cannot.
func (a *analysis) closedLookup(call p.Call, first int, x p.Instr) bool {
	c := a.original
	f := &c.Indexed[x.A]
	if f.Recursive || f.Local != 0 || f.Table != 0 || f.First < first ||
		f.Body < call.Start || f.Body >= call.Site || len(f.Groups) > a.budget {
		return false
	}
	a.budget -= len(f.Groups)
	covered := func(id int) bool {
		if id >= call.Start && id < call.Site {
			return true
		}
		i := c.Code[id]
		return i.Op == p.Fixed && !i.Effect
	}
	if !covered(x.B) {
		return false
	}
	for _, g := range f.Groups {
		d := c.Bounds[g].Domain
		switch d {
		case p.DomainInt, p.DomainNat, p.DomainString:
		default:
			if d < 0 || !covered(d) {
				return false
			}
		}
	}
	return true
}

func (a *analysis) closedLoop(call p.Call, first int) bool {
	c := a.original
	for _, id := range call.Args {
		if c.Code[id].Effect {
			return false
		}
	}
	loop := false
	for _, x := range c.Code[call.Start:call.Site] {
		if x.Effect {
			return false
		}
		switch x.Op {
		case p.IndexCall:
			if !a.closedLookup(call, first, x) {
				return false
			}
		case p.Recur:
			if c.Frames[c.Args[x.A]].First < first {
				return false
			}
			loop = true
		case p.Image, p.Filter, p.BigUnion, p.Choose, p.ForAll, p.Exists, p.Function:
			loop = true
		case p.Current, p.After, p.Candidate, p.Print, p.PrintValue:
			return false
		case p.Local, p.Save:
			if x.A < first || x.Value != 0 {
				return false
			}
		case p.Literal, p.Fixed, p.Not, p.Boolean, p.And, p.Or, p.Add, p.Mod, p.Equal, p.Less, p.LessEqual, p.Greater, p.GreaterEqual,
			p.Scope, p.Conditional, p.Implies, p.Equivalent, p.NotEqual, p.Sub, p.Mul, p.Div, p.Set, p.Tuple, p.Record, p.RecordSpace,
			p.FunctionSpace, p.Range, p.Contains, p.InNat, p.InInt, p.Subset, p.Intersect, p.Union, p.Difference, p.Power, p.Product, p.Domain,
			p.Apply, p.Update, p.Size, p.IsFiniteSet, p.IsFiniteSeq, p.InSequence, p.Length, p.Append, p.Concat, p.Head, p.Tail:
		default:
			return false
		}
	}
	return loop
}

// threadJumps visits forward targets before their callers. Keep instruction
// addresses stable so existing action tables and trace locations remain valid.
func (a *analysis) threadJumps() {
	flow := a.plan.Program.Flow
	copied := false
	for pc := len(flow) - 1; pc >= 0; pc-- {
		if pc%256 == 0 && a.ctx.Err() != nil {
			return
		}
		j := flow[pc]
		if j.Op != p.Jump || j.A <= pc || j.A >= len(flow) {
			continue
		}
		target := flow[j.A]
		if target.Op != p.Jump || target.A <= j.A || target.A >= len(flow) {
			continue
		}
		if !copied {
			view := *a.plan.Program
			view.Flow = slices.Clone(flow)
			flow = view.Flow
			a.plan.Program = &view
			copied = true
		}
		flow[pc].A = target.A
	}
}

// Generation relies on exhaustive, concrete enumeration of every binding.
// A dispatched or pruned alternative could bypass an assignment site.
func (a *analysis) generation() {
	c := a.plan.Program
	a.plan.Generation = len(c.Generators) != 0 && !c.Effects && !c.PostArgs &&
		len(c.View) == 0 && c.ComputedView == nil && len(c.Symmetry) == 0 &&
		len(c.Constraints) == 0 && len(c.ActionConstraints) == 0 &&
		len(a.plan.Actions) == 0 && len(a.plan.SubsetGuards) == 0
}
