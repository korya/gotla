package optimize

import (
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

func filterCode() *p.Program {
	// {r in S : r.a = 1 /\ r.b # k}
	return &p.Program{Composite: true, Locals: 2, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}}, Args: []int{6, 7, 0, 8},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Literal, Value: value.Int(1)}, {Op: p.Local, A: 1},
			{Op: p.Apply, A: 1, B: 2}, {Op: p.Apply, A: 1, B: 2},
			{Op: p.Equal, A: 4, B: 2}, {Op: p.NotEqual, A: 5, B: 3},
			{Op: p.And, B: 2}, {Op: p.Filter, A: 2, B: 4},
		}}
}

func TestFilterPaths(t *testing.T) {
	c := filterCode()
	before := slices.Clone(c.Code)
	plan, err := Analyze(t.Context(), c)
	if err != nil || !slices.Equal(c.Code, before) {
		t.Fatal("changed original program", err)
	}
	code := plan.Program.Code
	if code[9].Path != p.FilterFields || code[6].Path != p.CompareFieldLiteral || code[7].Path != p.CompareFieldLocal || code[7].Test != p.CompareTest {
		t.Fatal(code)
	}
	for _, edit := range []func(*p.Program){
		func(c *p.Program) { c.Code[9].Effect = true },
		func(c *p.Program) { c.Code[8].Op = p.Or },
		func(c *p.Program) { c.Code[7].Effect = true },
		func(c *p.Program) { c.Code[5].A = 3 },
		func(c *p.Program) { c.Bounds[0].Tuple = true },
		func(c *p.Program) { c.Code[0] = p.Instr{Op: p.Range, A: 2, B: 2} },
	} {
		c := filterCode()
		edit(c)
		plan, err := Analyze(t.Context(), c)
		if err != nil || plan.Program.Code[9].Path != p.Generic {
			t.Fatal(plan, err)
		}
	}
}

func TestDispatchPaths(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 2, Code: []p.Instr{
		{Op: p.Current}, {Op: p.Local}, {Op: p.Literal, Value: value.Int(1)},
		{Op: p.Apply, A: 0, B: 1}, {Op: p.Equal, A: 3, B: 2}, {Op: p.Contains, A: 2, B: 3},
		{Op: p.Implies, A: 4, B: 5}, {Op: p.Equal, A: 0, B: 1}, {Op: p.Apply, A: 0, B: 1, Effect: true},
		{Op: p.Contains, A: 1, B: 3}, {Op: p.Set}, {Op: p.Equal, A: 3, B: 10},
	}}
	plan, err := Analyze(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	a := plan.Program.Code
	if a[3].Path != p.CurrentLocal || a[4].Path != p.CompareLookupLiteral || a[5].Test != p.LookupMemberTest || a[6].Test != p.ImplicationTest || a[7].Test != p.GeneralTest || a[8].Path != p.Generic || a[9].Test != p.LookupMemberTest || a[11].Path != p.CompareLookupEmptySet {
		t.Fatal(a)
	}
}

func TestObjectDependencies(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 2, Code: []p.Instr{
		{Op: p.Literal}, {Op: p.Current}, {Op: p.After}, {Op: p.Local}, {Op: p.Local, A: 1},
		{Op: p.Record, B: 10},
	}, Args: []int{0, 1, 0, 2, 0, 3, 0, 1, 0, 1}}
	plan, err := Analyze(t.Context(), c)
	want := [3]p.Input{{Op: p.Current}, {Op: p.After}, {Op: p.Local}}
	if err != nil || len(plan.Objects) != 1 || plan.Objects[0].Keys != want || plan.Program.Code[5].ObjectSlot != 1 {
		t.Fatal(plan, err)
	}
	for _, op := range []p.Op{p.IsFiniteSet, p.IsFiniteSeq} {
		c.Code[4] = p.Instr{Op: op, A: 3}
		c.Args[5] = 4
		plan, err := Analyze(t.Context(), c)
		if err != nil || len(plan.Objects) != 1 || plan.Objects[0].Keys != want {
			t.Fatal("lost finiteness argument", op, err)
		}
	}
	// Every cache key must include the sequence, function keys and element domain.
	c.Code[4] = p.Instr{Op: p.InSequence, A: 1}
	c.SequenceTests = []p.SequenceTest{{Depth: 1, Keys: 2, Element: 3}}
	c.Args = []int{0, 4, 0, 0, 0, 0, 0, 0, 0, 0}
	plan, err = Analyze(t.Context(), c)
	if err != nil || len(plan.Objects) != 1 || plan.Objects[0].Keys != want {
		t.Fatal("lost sequence dependency", plan, err)
	}
	c.Args = []int{0, 1, 0, 2, 0, 3, 0, 1, 0, 1}
	for _, v := range []p.Instr{{Op: p.Local, A: 1}, {Op: p.Current, Effect: true}, {Op: p.Candidate}, {Op: p.Save, A: 1, B: 1, Value: 1}, {Op: p.Print}} {
		c.Code[4] = v
		c.Args[9] = 4
		plan, err := Analyze(t.Context(), c)
		if err != nil || len(plan.Objects) != 0 {
			t.Fatal(v, plan, err)
		}
	}
}

func TestIndexedDependencies(t *testing.T) {
	t.Run("filtered second domain", func(t *testing.T) {
		// A nested filter needs its own binding even when the caller
		// has room for more slots in the enclosing scope.
		c := &p.Program{
			Code:    []p.Instr{{Op: p.Literal}, {Op: p.Filter, B: 2}, {Op: p.Local, A: 1}, {Op: p.IndexCall, B: 0}},
			Args:    []int{2, 0},
			Bounds:  []p.Bound{{Domain: p.DomainInt, Slots: []int{1}}, {Domain: 1, Slots: []int{2}}, {Domain: 0, Slots: []int{3}}},
			Indexed: []p.IndexedFunction{{Frame: p.Frame{Body: 2}, Groups: []int{0, 1}, Width: 2}},
		}
		d := dependencies{plan: &p.Plan{Program: c}, left: 32}
		if !d.visit(3, make([]int, 1, 4)) || d.inputs.Count != 0 {
			t.Fatal("first key escaped its scope", d.inputs)
		}
	})

	// F[n \in D] == {n, x, n+x, n+x+x}. The caller supplies local k.
	c := &p.Program{Composite: true, Locals: 2, Variables: []string{"D", "x"},
		Bounds:  []p.Bound{{Domain: 0, Slots: []int{1}}},
		Indexed: []p.IndexedFunction{{Frame: p.Frame{First: 1, End: 2, Body: 6}, Groups: []int{0}, Width: 1}},
		Args:    []int{2, 3, 4, 5},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Current, A: 1},
			{Op: p.Add, A: 2, B: 3}, {Op: p.Add, A: 4, B: 3}, {Op: p.Set, B: 4},
			{Op: p.IndexCall, B: 1}, {Op: p.Contains, A: 3, B: 7},
		}}
	check := func(inputs []p.Input, predicate bool) {
		t.Helper()
		plan, err := Analyze(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		code := plan.Program.Code
		if (code[8].TestSlot != 0) != predicate || (code[7].ObjectSlot != 0) != (len(inputs) > 0) {
			t.Fatal("unexpected reuse", plan.Tests, plan.Objects)
		}
		if predicate && plan.Tests[code[8].TestSlot-1] != [2]int{0, -1} {
			t.Fatal("wrong free locals", plan.Tests)
		}
		if len(inputs) > 0 {
			got := plan.Objects[code[7].ObjectSlot-1]
			if !slices.Equal(got.Keys[:got.Count], inputs) {
				t.Fatal("wrong inputs", got)
			}
		}
	}
	inputs := []p.Input{{Op: p.Local}, {Op: p.Current}, {Op: p.Current, Slot: 1}}
	check(inputs, true)
	c.Code[0].Op = p.After
	inputs[1].Op = p.After
	check(inputs, false)
	c.Bounds[0].Domain = p.DomainNat
	check([]p.Input{inputs[0], inputs[2]}, true)
	c.Bounds[0].Domain = 0
	c.Code[0].Op = p.Current
	for _, id := range []int{0, 1, 4} {
		c.Code[id].Effect = true
		check(nil, false)
		c.Code[id].Effect = false
	}
	f := &c.Indexed[0]
	f.Recursive = true
	check(nil, false)
	f.Recursive = false
	f.Local = 1
	check(nil, false)
	f.Local = 0
	f.Table = 1
	check(nil, false)
}

func TestGuardDependencies(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 2, Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}, {Domain: 0, Slots: []int{1}}},
		Code: []p.Instr{{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.And, B: 2}, {Op: p.Exists, A: 2, B: 5}},
		Args: []int{1, 2, 0, 1, 3}}
	plan, err := Analyze(t.Context(), c)
	if err != nil || len(plan.Guards[4]) != 1 || !slices.Equal(plan.Guards[4][0].Prefix, []int{1}) || !slices.Equal(plan.Guards[4][0].Tail, []int{2}) {
		t.Fatal(plan, err)
	}
	for _, v := range []p.Instr{{Op: p.After}, {Op: p.Candidate}, {Op: p.Print}, {Op: p.Local, A: 1}} {
		c.Code[1] = v
		plan, err := Analyze(t.Context(), c)
		if err != nil || len(plan.Guards) > 0 {
			t.Fatal(v, plan, err)
		}
	}
}

func BenchmarkPlanFilters(b *testing.B) {
	c := filterCode()
	ctx := b.Context()
	for b.Loop() {
		plan, err := Analyze(ctx, c)
		if err != nil || plan.Program.Code[9].Path != p.FilterFields {
			b.Fatal(err)
		}
	}
}

func TestRelationFilterPaths(t *testing.T) {
	// {y in D : <<x,y>> in R}
	for _, tc := range []struct {
		name string
		edit func(*p.Program)
	}{
		{"independent", nil},
		{"dependent relation", func(c *p.Program) { c.Code[5].B = 1 }},
		{"dependent lookup", func(c *p.Program) {
			c.Bounds[0].Domain = 0
			c.Code[3] = p.Instr{Op: p.Apply, A: 0, B: 1}
			c.Code[5].B = 3
		}},
		{"diagonal", func(c *p.Program) { c.Args[0] = 1 }},
		{"reversed", func(c *p.Program) { c.Args[0], c.Args[1] = 1, 2 }},
		{"effect", func(c *p.Program) { c.Code[5].Effect = true }},
		{"tuple binding", func(c *p.Program) { c.Bounds[0].Tuple = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &p.Program{Composite: true, Locals: 2, Variables: []string{"r", "d"},
				Bounds: []p.Bound{{Domain: 3, Slots: []int{0}}}, Args: []int{2, 1, 0, 5},
				Code: []p.Instr{
					{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Current, A: 1}, {Op: p.Tuple, B: 2},
					{Op: p.Contains, A: 4, B: 0}, {Op: p.Filter, A: 2, B: 4},
				}}
			want := p.FilterRelation
			if tc.edit != nil {
				tc.edit(c)
				want = p.Generic
			}
			plan, err := Analyze(t.Context(), c)
			if err != nil || plan.Program.Code[6].Path != want {
				t.Fatal(plan, err)
			}
		})
	}
}
