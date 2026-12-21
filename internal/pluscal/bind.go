package pluscal

import (
	"context"
	"maps"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// Bound keeps generated names separate from the immutable source. A span
// identifies a declaration even when two processes reuse a local name.
type Bound struct {
	Algorithm *Algorithm
	Names     map[source.Span]string
	Global    *Frame
	Main      []*Step
	Bodies    map[*Routine][]*Step
	Frames    map[*Routine]*Frame
}

// Each macro invocation gets a new frame. Unbound expression references
// remain for the enclosing TLA+ resolver. Assignment targets must resolve here.
type Frame struct {
	Caller     *Frame
	Invocation *Statement
	Arguments  map[source.Span]*syntax.Tree
	References map[source.Span]source.Span
}

type Step struct {
	LabelAt  source.Span
	Source   *Statement
	Frame    *Frame
	Label    string
	Modifier Fairness
	Callee   *Routine
	Jump     *Step // nil for goto Done
	Writes   []source.Span
	Branches [][]*Step
}

type scope map[string]source.Span
type binder struct {
	ctx context.Context
	*Bound
	macros, procedures map[string]*Routine
	active             map[*Routine]bool
	mutable            map[source.Span]bool
	used               map[string]bool
	explicit           []*Step
	auto               bool
	next               int
	work               int
}

func problem(at source.Span, format string, args ...any) {
	panic(at.Error("semantic-error", format, args...))
}

func declare(env scope, at source.Span) {
	name := at.Text()
	if old, ok := env[name]; ok {
		e := at.Error("semantic-error", "duplicate declaration of %s", name)
		e.Related = &old
		panic(e)
	}
	env[name] = at
}

func newFrame() *Frame { return &Frame{References: map[source.Span]source.Span{}} }

func Bind(ctx context.Context, a *Algorithm) (out *Bound, err *source.Error) {
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			if err, ok = v.(*source.Error); !ok {
				panic(v)
			}
			out = nil
		}
	}()
	out = &Bound{Algorithm: a, Names: map[source.Span]string{}, Global: newFrame(), Bodies: map[*Routine][]*Step{}, Frames: map[*Routine]*Frame{}}
	b := binder{ctx: ctx, Bound: out, macros: map[string]*Routine{}, procedures: map[string]*Routine{}, active: map[*Routine]bool{}, mutable: map[source.Span]bool{}, used: map[string]bool{}, next: 1}
	b.tick(a.Name)
	globals := scope{}
	for _, d := range a.Globals {
		declare(globals, d.Name)
		b.variable(d.Name)
	}
	for _, t := range a.Definitions {
		declare(globals, t.At(t.Root))
	}
	for _, t := range a.Definitions {
		b.expression(out.Global, globals, t)
	}
	for _, v := range a.Globals {
		b.expression(out.Global, globals, v.Value)
	}
	routines := scope{}
	for i := range a.Macros {
		m := &a.Macros[i]
		declare(routines, m.Name)
		b.macros[m.Name.Text()] = m
		params := scope{}
		for _, p := range m.Params {
			declare(params, p)
		}
	}
	for i := range a.Procedures {
		r := &a.Procedures[i]
		declare(routines, r.Name)
		b.procedures[r.Name.Text()] = r
	}
	for i := range a.Processes {
		declare(routines, a.Processes[i].Name)
	}
	for name := range routines {
		b.used[name] = true
	}
	for name := range globals {
		b.used[name] = true
	}
	for _, rs := range [][]Routine{a.Processes, a.Procedures} {
		for i := range rs {
			r := &rs[i]
			f := newFrame()
			out.Frames[r] = f
			b.expression(f, globals, r.Domain)
			env := b.local(globals, r.Name)
			for _, at := range r.Params {
				declare(env, at)
				b.variable(at)
			}
			for _, d := range r.Locals {
				declare(env, d.Name)
				b.variable(d.Name)
			}
			for _, d := range r.Locals {
				b.expression(f, env, d.Value)
			}
			out.Bodies[r] = b.steps(f, env, r.Body, r.Domain == nil, 0)
		}
	}
	out.Main = b.steps(out.Global, globals, a.Body, false, 0)
	b.labels()
	return out, nil
}

// Charge for copying visible declarations as well as visiting statements.
// Otherwise a small macro in a large scope can exhaust memory before the
// expansion limit is reached.
func (b *binder) local(env scope, at source.Span) scope {
	b.work += len(env)
	b.tick(at)
	return maps.Clone(env)
}

func (b *binder) tick(at source.Span) {
	if b.ctx.Err() != nil {
		panic(at.Error("cancelled", "PlusCal binding cancelled"))
	}
	b.work++
	if b.work > 1_000_000 {
		panic(at.Error("unsupported", "PlusCal expansion exceeds work limit"))
	}
}

func (b *binder) variable(at source.Span) {
	if at.Text() == "pc" || at.Text() == "self" || at.Text() == "stack" && len(b.Algorithm.Procedures) > 0 {
		problem(at, "reserved PlusCal variable %s", at.Text())
	}
	b.mutable[at] = true
	b.Names[at] = at.Text()
}

func (b *binder) steps(f *Frame, env scope, body []*Statement, procedure bool, depth int) []*Step {
	var steps []*Step
	for _, st := range body {
		b.tick(st.At)
		if depth > 512 {
			panic(st.At.Error("unsupported", "nested PlusCal expansion exceeds limit"))
		}
		if f.Caller != nil && st.Label.File != nil {
			problem(st.Label, "label inside macro")
		}
		for _, arg := range st.Args {
			b.expression(f, env, arg)
		}
		current := &Step{Source: st, Frame: f, Modifier: st.Modifier}
		switch st.Kind {
		case Return:
			if !procedure {
				problem(st.At, "return outside procedure")
			}
		case Call, MacroCall:
			target := b.procedures[st.Name.Text()]
			if st.Kind == MacroCall {
				target = b.macros[st.Name.Text()]
			}
			if target == nil {
				problem(st.Name, "undefined %s", st.Name.Text())
			}
			if len(target.Params) != len(st.Args) {
				problem(st.Name, "%s expects %d arguments", st.Name.Text(), len(target.Params))
			}
			if st.Kind == MacroCall {
				if b.active[target] {
					problem(st.Name, "recursive macro %s", st.Name.Text())
				}
				b.active[target] = true
				nested := newFrame()
				nested.Caller = f
				nested.Invocation = st
				nested.Arguments = map[source.Span]*syntax.Tree{}
				local := b.local(env, st.At)
				for i, param := range target.Params {
					local[param.Text()] = param
					nested.Arguments[param] = st.Args[i]
				}
				expanded := b.steps(nested, local, target.Body, procedure, depth+1)
				delete(b.active, target)
				current = expanded[0]
				steps = append(steps, expanded...)
			} else {
				current.Callee = target
			}
		case Assign:
			whole := map[source.Span]bool{}
			for _, w := range st.Writes {
				b.expression(f, env, w.Target)
				b.expression(f, env, w.Value)
				at, part := b.target(f, w.Target)
				if prior, ok := whole[at]; ok && (prior || !part) {
					problem(w.Target.Span(0), "multiple assignment to %s", at.Text())
				}
				whole[at] = !part
				current.Writes = append(current.Writes, at)
			}
		}
		if st.Label.File != nil {
			current.Label = st.Label.Text()
			if current.Label == "Done" || current.Label == "Error" {
				problem(st.Label, "reserved label %s", current.Label)
			}
			current.Modifier = st.Modifier
			current.LabelAt = st.Label
			b.explicit = append(b.explicit, current)
			b.used[current.Label] = true
		}
		if st.Kind == MacroCall {
			continue
		}
		inner := env
		if len(st.Bindings) > 0 {
			inner = b.local(env, st.At)
			names := scope{}
			for _, d := range st.Bindings {
				b.expression(f, inner, d.Value)
				declare(names, d.Name)
				inner[d.Name.Text()] = d.Name
			}
		}
		for _, branch := range st.Branches {
			b.expression(f, inner, branch.Guard)
			current.Branches = append(current.Branches, b.steps(f, inner, branch.Body, procedure, depth+1))
		}
		steps = append(steps, current)
	}
	return steps
}

// Follow assignable macro arguments back through their callers, preserving
// whether the target updates only one field or function entry.
func (b *binder) target(f *Frame, t *syntax.Tree) (source.Span, bool) {
	part := false
	for {
		id := t.Root
		for t.Nodes[id].Kind == syntax.Index || t.Nodes[id].Kind == syntax.Select {
			part = true
			id = t.First(id)
		}
		if t.Nodes[id].Kind != syntax.Ref {
			problem(t.At(id), "macro argument is not assignable")
		}
		at := t.At(id)
		decl := f.References[at]
		if b.mutable[decl] {
			return decl, part
		}
		for f != nil && f.Arguments[decl] == nil {
			f = f.Caller
		}
		if f == nil {
			problem(at, "assignment to undeclared or read-only name %s", at.Text())
		}
		t = f.Arguments[decl]
		f = f.Caller
	}
}
