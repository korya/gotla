package pluscal

import (
	"maps"
	"strconv"

	"github.com/korya/gotla/internal/source"
)

// Give the last owner the original name, as Java does for conflicting
// process-local names. Avoid consuming any explicitly declared name.
func (b *binder) labels() {
	a := b.Algorithm
	b.auto = a.Options.AddLabels || len(a.Processes) == 0 && len(b.explicit) == 0
	var ordered []source.Span
	for _, rs := range [][]Routine{a.Processes, a.Procedures} {
		for i := range rs {
			r := &rs[i]
			ordered = append(ordered, r.Params...)
			for _, d := range r.Locals {
				ordered = append(ordered, d.Name)
			}
		}
	}
	for _, name := range ordered {
		b.used[name.Text()] = true
	}
	var bodies [][]*Step
	for _, rs := range [][]Routine{a.Processes, a.Procedures} {
		for i := range rs {
			bodies = append(bodies, b.Bodies[&rs[i]])
		}
	}
	if len(b.Main) > 0 {
		bodies = append(bodies, b.Main)
	}
	for _, body := range bodies {
		b.boundaries(body, true, false, map[source.Span]bool{})
		targets := map[string]*Step{}
		var jumps []*Step
		var visit func([]*Step)
		visit = func(seq []*Step) {
			for _, s := range seq {
				if s.Label != "" {
					if targets[s.Label] != nil {
						problem(s.Source.At, "duplicate label %s", s.Label)
					}
					targets[s.Label] = s
					if at := s.LabelAt; at.File != nil {
						ordered = append(ordered, at)
					}
				}
				if s.Source.Kind == Goto {
					jumps = append(jumps, s)
				}
				for _, br := range s.Branches {
					visit(br)
				}
			}
		}
		visit(body)
		for _, s := range jumps {
			at := s.Source.Name
			if at.Text() == "Done" {
				continue
			}
			s.Jump = targets[at.Text()]
			if s.Jump == nil {
				problem(at, "goto to non-existent label %s", at.Text())
			}
		}
	}
	taken := map[string]bool{}
	for _, d := range a.Globals {
		taken[d.Name.Text()] = true
	}
	for _, t := range a.Definitions {
		taken[t.Name(t.Root)] = true
	}
	for i := len(ordered) - 1; i >= 0; i-- {
		at := ordered[i]
		name := at.Text()
		if taken[name] {
			for b.used[name] {
				name += "_"
			}
			b.used[name] = true
		}
		taken[name] = true
		b.Names[at] = name
	}
	for _, st := range b.explicit {
		st.Label = b.Names[st.LabelAt]
	}
}

// A label starts an atomic step. A join inherits all possible writes from
// its incoming branches. Two branches may independently write the same name.
func (b *binder) boundaries(steps []*Step, required, inWith bool, writes map[source.Span]bool) bool {
	boundary := false
	for i, s := range steps {
		b.tick(s.Source.At)
		st := s.Source
		// A call can transfer directly to a goto or return in the same step.
		tail := i > 0 && steps[i-1].Source.Kind == Call && (st.Kind == Return || st.Kind == Goto)
		must := required && !tail || st.Kind == While
		for _, v := range s.Writes {
			must = must || writes[v]
		}
		if must || s.Label != "" {
			if inWith {
				problem(st.At, "label or step boundary inside with")
			}
			if s.Label == "" {
				if !b.auto {
					problem(st.At, "missing label")
				}
				for {
					name := b.Algorithm.Options.LabelRoot + strconv.Itoa(b.next)
					b.next++
					if !b.used[name] {
						s.Label = name
						b.used[name] = true
						break
					}
				}
			}
			clear(writes)
			boundary = true
		}
		required = false
		switch st.Kind {
		case Assign:
			for _, v := range s.Writes {
				writes[v] = true
			}
		case Call, Return, Goto:
			required = true
			boundary = true
		case While:
			b.boundaries(s.Branches[0], false, false, map[source.Span]bool{})
		case If, Either, With:
			before := maps.Clone(writes)
			for _, br := range s.Branches {
				b.work += len(before)
				b.tick(st.At)
				path := maps.Clone(before)
				if b.boundaries(br, false, inWith || st.Kind == With, path) {
					required = true
					boundary = true
				}
				maps.Copy(writes, path)
			}
		}
	}
	return boundary
}
