package compile

import (
	"context"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

func comparisonModel(ctx context.Context) compiler {
	return compiler{ctx: ctx, out: p.Program{
		Composite: true, Locals: 1, Variables: []string{"x", "s"}, Args: []int{0, 1, 2},
		Code: []p.Instr{
			{Value: value.String(0)}, {Op: p.Tuple, B: 1}, {Op: p.Tuple, A: 1, B: 2},
			{Op: p.Current}, {Op: p.Set, A: 2, B: 3}, {Op: p.Current, A: 1},
			{Op: p.Union, A: 5, B: 4}, {Op: p.Set}, {Op: p.Save, B: 4}, {Op: p.Save, B: 4},
			{Op: p.Equal, A: 3, B: 1}, {Op: p.Function}, {Op: p.Contains, A: 0, B: 5},
		},
		Flow: []p.Instr{{Op: p.Bind, B: 2}, {Op: p.Bind, B: 3}, {Op: p.Bind, A: 1, B: 7}, {Op: p.Bind, A: 1, B: 6}, {Op: p.Bind, B: 11}},
	}, comparisonInputs: comparisonInputs{tentative: map[int]bool{4: true}}}
}

func TestComparisonAnalysis(t *testing.T) {
	c := comparisonModel(t.Context())
	c.comparisons(nil)
	facts := c.out.Comparisons
	if !facts.State[0].Part(0).IsTuple() || !facts.State[1].Member().IsTuple() || !c.out.Mixed(10) || !c.out.Mixed(12) {
		t.Fatal("lost nested tuple or union writer")
	}
	if facts.State[1].Order != p.Normalized || facts.Code[8].Order != p.Fresh || facts.Code[9].Order != p.UnknownOrder {
		t.Fatal("stored, first and repeated uses must stay distinct")
	}
	c = comparisonModel(t.Context())
	c.tentative = nil
	c.comparisons(nil)
	if c.out.Comparisons.State[0].IsTuple() {
		t.Fatal("ignored a competing function writer")
	}
	c = comparisonModel(t.Context())
	c.out.Code[0].Value = value.Int(1)
	c.comparisons(nil)
	if c.out.Comparisons != nil {
		t.Fatal("unnecessary facts on a text-free model")
	}
}

func TestComparisonFallback(t *testing.T) {
	c := comparisonModel(t.Context())
	c.out.Flow = append(c.out.Flow, p.Instr{Op: p.Bind, B: 1})
	c.out.Temporal = &p.Temporal{Actions: []p.FairAction{{FullNext: true}}}
	c.out.Generators = map[int]p.Generator{0: {}}
	c.comparisons(nil)
	if c.out.Temporal.Actions[0].FullNext || c.out.Generators != nil {
		t.Fatal("nested change bypasses pair checks")
	}
	// Even a cycle consisting entirely of copies is not a tuple proof.
	c = comparisonModel(t.Context())
	c.out.Flow = c.out.Flow[1:2]
	c.comparisons(nil)
	if c.out.Comparisons.State[0] != nil || !c.out.Mixed(10) {
		t.Fatal("unseeded self-copy")
	}
	a := origins{}
	if a.join(textShape, tupleShape, 0) != nil {
		t.Fatal("spent budget")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c = comparisonModel(ctx)
	defer func() {
		if recover() != context.Canceled {
			t.Fatal("missing cancellation")
		}
	}()
	c.comparisons(nil)
}

func BenchmarkComparisonAnalysis(b *testing.B) {
	c := comparisonModel(b.Context())
	b.ReportAllocs()
	for b.Loop() {
		c.comparisons(nil)
	}
}
