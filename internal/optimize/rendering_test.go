package optimize

import (
	"context"
	"reflect"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
)

func TestRenderingPlan(t *testing.T) {
	for _, mode := range []p.Rendering{{Retain: true}, {Ordered: true}, {Retain: true, Ordered: true}} {
		for _, tc := range []struct {
			name string
			edit func(*p.Program)
		}{
			{"eligible", nil},
			{"body effect", func(c *p.Program) { c.Code[4].Effect = true }},
			{"argument effect", func(c *p.Program) { c.Code[0].Effect = true }},
			{"captured local", func(c *p.Program) { c.Code[2].A = 0 }},
			{"state read", func(c *p.Program) { c.Code[4].Op = p.Current }},
			{"hidden recursion", func(c *p.Program) { c.Indexed[0].Recursive = true }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := lookupProgram()
				c.Rendering = &mode
				if tc.edit != nil {
					tc.edit(c)
				}
				before := slices.Clone(c.Code)
				got, err := Analyze(t.Context(), c)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(c.Code, before) {
					t.Fatal("changed the control program")
				}
				// All fields except Program and Calls must keep their zero values.
				want := &p.Plan{Program: c}
				if tc.edit == nil {
					clone := *c
					clone.Code = before
					clone.Code[8].Op = p.CachedCall
					want.Program = &clone
					want.Calls = map[int][]int{8: {0}}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("unexpected tracked plan: %+v", got)
				}
			})
		}
	}
}

func BenchmarkRenderingPlan(b *testing.B) {
	c := lookupProgram()
	c.Rendering = &p.Rendering{Ordered: true}
	b.ReportAllocs()
	for b.Loop() {
		if plan, err := Analyze(b.Context(), c); err != nil || len(plan.Calls) != 1 {
			b.Fatal(err)
		}
	}
}

func TestRenderingPlanBounded(t *testing.T) {
	c := lookupProgram()
	c.Rendering = &p.Rendering{Retain: true}
	a := analysis{ctx: t.Context(), original: c, plan: &p.Plan{Program: c}, budget: 1}
	a.calls()
	if len(a.plan.Calls) != 0 || a.plan.Program != c {
		t.Fatal("published an incomplete proof")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if plan, err := Analyze(ctx, c); plan != nil || err != context.Canceled {
		t.Fatal(plan, err)
	}
}

func TestRenderingProductPlan(t *testing.T) {
	for _, mode := range []*p.Rendering{nil, {Ordered: true}, {Retain: true}, {Ordered: true, Retain: true}} {
		c := projectionProgram(p.Filter)
		c.Rendering = mode
		c.Code[1].Op = p.Product
		plan, err := Analyze(t.Context(), c)
		if err != nil || plan.FilterInputs[12].Count != 4 {
			t.Fatal(err, plan)
		}
		if mode != nil {
			want := &p.Plan{Program: c, FilterInputs: plan.FilterInputs}
			if !reflect.DeepEqual(plan, want) {
				t.Fatal(plan)
			}
		}
		c.Code[11].Effect = true
		plan, err = Analyze(t.Context(), c)
		if err != nil || len(plan.FilterInputs) != 0 {
			t.Fatal(err, plan)
		}
	}
}
