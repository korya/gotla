package compile

import (
	"context"
	"runtime"
	"strconv"
	"testing"
	"weak"

	"github.com/korya/gotla/internal/model"
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

// Build the resolved input directly so lowering tests cannot accidentally
// depend on changes in parsing, resolution or file discovery.
func fixture() *model.Model {
	file, _ := source.New("Unit.tla", "x = 0\nx' = 1")
	tree := &s.Tree{Tokens: s.Tokens{File: file, Items: []source.Range{{Start: 0, End: 1}, {Start: 2, End: 3}, {Start: 4, End: 5}, {Start: 6, End: 7}, {Start: 7, End: 8}, {Start: 9, End: 10}, {Start: 11, End: 12}}},
		Nodes: []s.Node{{}, {Kind: s.Variable}, {Kind: s.Binary, Head: 1, Child: 3}, {Kind: s.Ref, Next: 4}, {Kind: s.Literal, Head: 2}, {Kind: s.Binary, Head: 5, Child: 6}, {Kind: s.Unary, Head: 4, Child: 7, Next: 8}, {Kind: s.Ref, Head: 3}, {Kind: s.Literal, Head: 6}}}
	mod := &r.Module{Unit: &s.Unit{Tree: tree}, Levels: make([]r.Level, len(tree.Nodes))}
	mod.Levels[2] = r.State
	mod.Levels[5] = r.Action
	x := &r.Symbol{Kind: s.Variable, Name: "x", ID: 1, Module: mod}
	mod.Exports = map[string]*r.Symbol{"x": x}
	mod.Refs = map[s.ID]r.Reference{3: {Target: x}, 7: {Target: x}}
	return &model.Model{Project: &r.Project{Root: mod}, Behavior: []model.Obligation{
		{Kind: "initial", Request: settings.Entry{Name: "Init"}, Expr: r.Expr{Module: mod, ID: 2}},
		{Kind: "next", Request: settings.Entry{Name: "Next"}, Expr: r.Expr{Module: mod, ID: 5}},
	}}
}

// Build in a separate frame so only the returned program can keep the
// resolver's symbol table and source file reachable.
func compileOnce(t *testing.T) (*p.Program, weak.Pointer[source.File]) {
	t.Helper()
	m := fixture()
	file := weak.Make(m.Project.Root.Unit.Tree.File)
	code, err := Lower(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	return code, file
}

func TestLower(t *testing.T) {
	t.Run("release source graph", func(t *testing.T) {
		code, file := compileOnce(t)
		runtime.GC()
		if file.Value() != nil {
			t.Fatal("program retained the source graph")
		}
		runtime.KeepAlive(code)
	})
	ctx := t.Context()
	m := fixture()
	code, err := Lower(ctx, m)
	if err != nil || len(code.Variables) != 1 || code.Variables[0] != "x" || code.Next != 2 || code.Flow[2].Op != p.Bind || code.Steps[1].At.Line != 2 || code.Steps[1].At.Column != 4 {
		t.Fatal(code, err)
	}
	m.Project.Root.Unit.Tree.File.Text = ""
	if code.Variables[0] != "x" || code.Steps[1].At.File != "Unit.tla" {
		t.Fatal("borrowed source")
	}
	for _, edit := range []func(*model.Model){
		func(m *model.Model) { m.Behavior[0].Expr.Env = &r.Instance{} },
		func(m *model.Model) { m.Constraints = m.Behavior },
		func(m *model.Model) { m.Behavior = append(m.Behavior, m.Behavior[0]) },
		func(m *model.Model) { m.Behavior = m.Behavior[:1] },
		func(m *model.Model) { m.Assignments = []model.Assignment{{}} },
		func(m *model.Model) { m.Behavior[1].Kind = "fairness" },
		func(m *model.Model) { m.Project.Root.Unit.Tree.Nodes[4] = s.Node{Kind: s.Group, Child: 4} },
	} {
		m = fixture()
		edit(m)
		if out, e := Lower(ctx, m); out != nil || e == nil {
			t.Fatal("expected compilation error")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = Lower(cancelled, fixture()); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestInitialConjuncts(t *testing.T) {
	m := fixture()
	init := m.Behavior[0]
	init.Request.Directive = "SPECIFICATION"
	m.Behavior[0] = init
	m.Behavior = append(m.Behavior, init)
	code, err := Lower(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	if code.Init != 0 || code.Next != 3 || len(code.Steps) != 2 ||
		code.Flow[0].Op != p.Bind || code.Flow[1].Op != p.Bind || code.Flow[2].Op != p.Emit {
		t.Fatal(code.Flow, code.Steps)
	}
	m.Project.Root.Levels[init.Expr.ID] = r.Constant
	if _, err := Lower(t.Context(), m); err == nil {
		t.Fatal("constant predicates cannot supply the initial state")
	}
}

// Pass the action x'=1 through Wrap(A) == A. Its use must bind x,
// not test a candidate that the caller has not yet assigned.
func wrappedAction() *model.Model {
	m := fixture()
	mod := m.Project.Root
	tree := mod.Unit.Tree
	tree.Nodes = append(tree.Nodes,
		s.Node{Kind: s.Definition, Child: 10},
		s.Node{Kind: s.Parameter, Next: 11},
		s.Node{Kind: s.Ref},
		s.Node{Kind: s.Call, Child: 13},
		s.Node{Kind: s.Ref, Next: 5},
	)
	mod.Levels = append(mod.Levels, r.Constant, r.Constant, r.Constant, r.Action, r.Constant)
	arg := &r.Symbol{Module: mod, ID: 10, Kind: s.Parameter}
	mod.Refs[11] = r.Reference{Target: arg}
	mod.Refs[13] = r.Reference{Target: &r.Symbol{Module: mod, ID: 9, Kind: s.Definition, Arity: 1, Formals: []*r.Symbol{arg}}}
	m.Behavior[1].Expr.ID = 12
	return m
}

func TestActionArgument(t *testing.T) {
	code, err := Lower(t.Context(), wrappedAction())
	if err != nil {
		t.Fatal(err)
	}
	flow := code.Flow[code.Next:]
	if len(flow) != 3 || flow[0].Op != p.Reset || flow[1].Op != p.Bind || flow[1].A != 0 || flow[2].Op != p.Emit {
		t.Fatal(flow)
	}
}

func BenchmarkActionArgument(b *testing.B) {
	m := wrappedAction()
	ctx := b.Context()
	for b.Loop() {
		if code, err := Lower(ctx, m); err != nil || len(code.Steps) != 2 {
			b.Fatal(code, err)
		}
	}
}

func BenchmarkLower(b *testing.B) {
	m := fixture()
	ctx := b.Context()
	for b.Loop() {
		p, err := Lower(ctx, m)
		if err != nil || len(p.Code)+len(p.Flow) != 6 {
			b.Fatal(err)
		}
	}
	b.ReportMetric(6, "instructions/op")
}

// Resolve two instance substitutions into the same external constant.
// A single assignment supplies the value used by the inner constraint.
func nestedModel() *model.Model {
	m := fixture()
	mod := m.Project.Root
	tree := mod.Unit.Tree
	add := func(name string) *r.Symbol {
		id := s.ID(len(tree.Nodes))
		tree.Nodes = append(tree.Nodes, s.Node{Kind: s.Ref, Head: 2})
		mod.Levels = append(mod.Levels, r.Constant)
		v := &r.Symbol{Kind: s.Constant, Name: name, ID: id, Module: mod}
		mod.Refs[id] = r.Reference{Target: v}
		return v
	}
	a, b, k := add("A"), add("B"), add("K")
	asExpr := func(x *r.Symbol) r.Expr { return r.Expr{Module: mod, ID: x.ID} }
	env := &r.Instance{Module: mod, Bindings: map[*r.Symbol]r.Expr{a: asExpr(b)}, Parent: &r.Instance{Module: mod, Bindings: map[*r.Symbol]r.Expr{b: asExpr(k)}}}
	tree.Nodes[4] = tree.Nodes[a.ID]
	mod.Refs[4] = r.Reference{Target: a, Env: env}
	m.Assignments = []model.Assignment{{From: r.Reference{Target: k}, Setting: settings.Entry{Literal: &settings.Literal{Text: "3"}}}}
	m.Overrides, _ = model.Index(m.Assignments)
	m.Constraints = []model.Obligation{{Kind: "CONSTRAINT", Expr: m.Behavior[0].Expr}, {Kind: "ACTION_CONSTRAINT", Expr: m.Behavior[1].Expr}}
	return m
}

func TestSubstitutions(t *testing.T) {
	code, err := Lower(t.Context(), nestedModel())
	if err != nil {
		t.Fatal(err)
	}
	if len(code.Constraints) != 1 || len(code.ActionConstraints) != 1 {
		t.Fatal(code)
	}
	state := code.Code[code.Constraints[0].Expr]
	step := code.Code[code.ActionConstraints[0].Expr]
	if code.Code[state.B].Value != 12 || code.Code[step.A].Op != p.After {
		t.Fatal(code.Code)
	}
}
func BenchmarkSubstitutions(b *testing.B) {
	m := nestedModel()
	ctx := b.Context()
	for b.Loop() {
		if _, err := Lower(ctx, m); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(2, "constraints/op")
}

func TestInstructionGrowth(t *testing.T) {
	n := node{m: fixture().Project.Root, i: 2}
	var c compiler
	for j := range 33000 {
		c.add(n, p.Instr{A: j})
	}
	if len(c.out.Code) != len(c.out.Locations) {
		t.Fatal("misaligned locations")
	}
	for j, i := range c.out.Code {
		if i.A != j || c.out.Locations[j] != n.at().Location() {
			t.Fatal(j)
		}
	}
}

func BenchmarkInstructionGrowth(b *testing.B) {
	n := node{m: fixture().Project.Root, i: 2}
	b.ReportAllocs()
	for b.Loop() {
		var c compiler
		for j := range 31000 {
			c.add(n, p.Instr{A: j})
		}
		if len(c.out.Code) != 31000 {
			b.Fatal("missing instruction")
		}
	}
}

func temporalFixture() *model.Model {
	m := fixture()
	mod := m.Project.Root
	tr := mod.Unit.Tree
	f, _ := source.New("Unit.tla", tr.File.Text+" WF_ <>")
	tr.File = f
	tr.Items = append(tr.Items, source.Range{Start: 13, End: 16}, source.Range{Start: 17, End: 19})
	tr.Nodes = append(tr.Nodes, s.Node{Kind: s.Fair, Head: 7, Child: 10}, s.Node{Kind: s.Ref, Next: 5}, s.Node{Kind: s.Unary, Head: 8, Child: 2})
	mod.Refs[10] = r.Reference{Target: mod.Exports["x"]}
	mod.Levels = append(mod.Levels, r.Temporal, r.State, r.Temporal)
	fair := model.Obligation{Kind: "fairness", Expr: r.Expr{Module: mod, ID: 9}}
	m.Behavior = append(m.Behavior, fair)
	fair.Request.Name = "Correct"
	m.Obligations = []model.Obligation{fair, {Kind: "temporal", Request: fair.Request, Expr: r.Expr{Module: mod, ID: 11}}}
	m.Checks = []string{"Correct"}
	return m
}
func TestResponseLower(t *testing.T) {
	// Build [](x => <>x) around the existing eventuality.
	m := temporalFixture()
	mod := m.Project.Root
	tree := mod.Unit.Tree
	start := uint32(len(tree.File.Text))
	tree.File, _ = source.New("Unit.tla", tree.File.Text+"[]=>")
	tree.Items = append(tree.Items, source.Range{Start: start, End: start + 2}, source.Range{Start: start + 2, End: start + 4})
	tree.Nodes = append(tree.Nodes, s.Node{Kind: s.Unary, Head: 9, Child: 13}, s.Node{Kind: s.Binary, Head: 10, Child: 14}, s.Node{Kind: s.Ref, Next: 11})
	mod.Refs[14] = r.Reference{Target: mod.Exports["x"]}
	mod.Levels = append(mod.Levels, r.Temporal, r.Temporal, r.State)
	m.Obligations[1].Expr.ID = 12
	code, err := Lower(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	g := code.Temporal.Goals[1]
	if g.Kind != p.LeadsTo || g.Trigger == g.Target || len(code.Temporal.Predicates) != 2 {
		t.Fatal(g)
	}
}

func TestTemporalLower(t *testing.T) {
	m := temporalFixture()
	c, err := Lower(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	plan := c.Temporal
	if len(c.Steps) != 2 || c.Steps[0].Name != "Init" || c.Steps[1].Name != "Next" || len(plan.Assumptions) != 1 || len(plan.Goals) != 2 || plan.Goals[0].Kind != p.Fair || plan.Goals[1].Kind != p.Eventually || plan.Goals[0].Name != "Correct" || plan.Goals[1].At.Column != 12 {
		t.Fatal(c, plan)
	}
	m.Obligations = nil
	if c, err = Lower(t.Context(), m); err != nil || c.Temporal != nil {
		t.Fatal(err)
	}
}
func BenchmarkTemporalLower(b *testing.B) {
	m := temporalFixture()
	for b.Loop() {
		if c, err := Lower(b.Context(), m); err != nil || len(c.Temporal.Goals) != 2 {
			b.Fatal(err)
		}
	}
}

// Extend the resolved fixture with \A i \in 1..n : WF_x(Next).
func quantifiedFixture(n int) *model.Model {
	m := temporalFixture()
	mod := m.Project.Root
	tr := mod.Unit.Tree
	text := tr.File.Text
	for _, token := range []string{`\A`, "i", "..", strconv.Itoa(n)} {
		text += " "
		start := uint32(len(text))
		text += token
		tr.Items = append(tr.Items, source.Range{Start: start, End: uint32(len(text))})
	}
	tr.File, _ = source.New("Unit.tla", text)
	tr.Nodes = append(tr.Nodes,
		s.Node{Kind: s.Quantifier, Head: 9, Child: 13},
		s.Node{Kind: s.Bound, Head: 10, Child: 14, Next: 9},
		s.Node{Kind: s.Parameter, Head: 10, Next: 15},
		s.Node{Kind: s.Binary, Head: 11, Child: 16},
		s.Node{Kind: s.Literal, Head: 6, Next: 17},
		s.Node{Kind: s.Literal, Head: 12})
	mod.Levels = append(mod.Levels, r.Temporal, 0, 0, 0, 0, 0)
	for _, ob := range []*model.Obligation{&m.Behavior[2], &m.Obligations[0]} {
		ob.Kind = "quantified fairness"
		ob.Expr.ID = 12
	}
	return m
}

func TestFairTemplates(t *testing.T) {
	var size int
	for _, n := range []int{1, 8, 65} {
		m := quantifiedFixture(n)
		c, err := Lower(t.Context(), m)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.TemporalDomains) != 2 || len(c.Temporal.Actions) != 2 || len(c.Steps) != 2 ||
			c.Temporal.Goals[0].Name != "Correct" || c.Temporal.Goals[0].At != c.TemporalDomains[1].At ||
			c.TemporalDomains[0].Slots[0] == c.TemporalDomains[1].Slots[0] || !c.Composite {
			t.Fatal(c.Temporal)
		}
		if size != 0 && len(c.Code) != size {
			t.Fatal("expanded during compilation")
		}
		size = len(c.Code)
		m.Obligations = nil
		if safety, err := Lower(t.Context(), m); err != nil || safety.Temporal != nil || len(safety.TemporalDomains) != 1 {
			t.Fatal(safety, err)
		}
	}
}

func BenchmarkFairLower(b *testing.B) {
	for _, n := range []int{1, 8, 65} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := quantifiedFixture(n)
			for b.Loop() {
				if c, err := Lower(b.Context(), m); err != nil || len(c.Temporal.Actions) != 2 {
					b.Fatal(err)
				}
			}
		})
	}
}

// Use(P(_)) == P(x)
// OK == Use(LAMBDA v: v = 0)
func lambdaModel() *model.Model {
	m := fixture()
	mod := m.Project.Root
	tree := mod.Unit.Tree
	tree.Nodes = append(tree.Nodes,
		s.Node{Kind: s.Definition, Child: 10},
		s.Node{Kind: s.Parameter, Next: 11},
		s.Node{Kind: s.Call, Child: 12},
		s.Node{Kind: s.Ref, Next: 13},
		s.Node{Kind: s.Ref},
		s.Node{Kind: s.Call, Child: 15},
		s.Node{Kind: s.Ref, Next: 16},
		s.Node{Kind: s.Lambda, Child: 17},
		s.Node{Kind: s.Parameter, Next: 18},
		s.Node{Kind: s.Binary, Head: 1, Child: 19},
		s.Node{Kind: s.Ref, Next: 20},
		s.Node{Kind: s.Literal, Head: 2},
	)
	mod.Levels = append(mod.Levels, make([]r.Level, 12)...)
	mod.Levels[14] = r.State
	pred := &r.Symbol{Module: mod, ID: 10, Kind: s.Parameter, Arity: 1}
	arg := &r.Symbol{Module: mod, ID: 17, Kind: s.Parameter}
	mod.Refs[12] = r.Reference{Target: pred}
	mod.Refs[13] = r.Reference{Target: mod.Exports["x"]}
	mod.Refs[15] = r.Reference{Target: &r.Symbol{Module: mod, ID: 9, Kind: s.Definition, Level: r.State, Arity: 1, Formals: []*r.Symbol{pred}}}
	mod.Refs[16] = r.Reference{Target: &r.Symbol{Module: mod, ID: 16, Kind: s.Lambda, Arity: 1, Formals: []*r.Symbol{arg}}}
	mod.Refs[19] = r.Reference{Target: arg}
	m.Obligations = []model.Obligation{{Kind: "invariant", Request: settings.Entry{Name: "OK"}, Expr: r.Expr{Module: mod, ID: 14}}}
	return m
}

func TestLambdaLower(t *testing.T) {
	code, err := Lower(t.Context(), lambdaModel())
	if err != nil {
		t.Fatal(err)
	}
	if len(code.Calls) != 0 || len(code.Frames) != 0 || len(code.Invariants) != 1 {
		t.Fatal("operator escaped into runtime call machinery")
	}
	i := code.Code[code.Invariants[0].Expr]
	for i.Op == p.Scope {
		i = code.Code[i.Value]
	}
	if i.Op != p.Equal || code.Code[i.A].Op != p.Save || code.Code[code.Code[i.A].B].Op != p.Current {
		t.Fatal(i)
	}
}

func BenchmarkLambdaLower(b *testing.B) {
	m := lambdaModel()
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		code, err := Lower(ctx, m)
		if err != nil || len(code.Invariants) != 1 {
			b.Fatal(err)
		}
	}
}

// SelectSeq(x, LAMBDA v: v = 0). Reuse the resolved lambda and x
// reference without parsing a module or invoking the evaluator.
func sequenceModel() *model.Model {
	m := lambdaModel()
	mod := m.Project.Root
	mod.Unit.Tree.Nodes[15].Next = 13
	mod.Unit.Tree.Nodes[13].Next = 16
	mod.Refs[15] = r.Reference{Target: &r.Symbol{Name: "SelectSeq", Kind: s.Definition, Arity: 2, Parameters: []int{0, 1}}}
	return m
}

func TestSequenceLower(t *testing.T) {
	code, err := Lower(t.Context(), sequenceModel())
	if err != nil {
		t.Fatal(err)
	}
	filter := code.Code[code.Invariants[0].Expr]
	if !code.Composite || filter.Op != p.SelectSeq || code.Code[filter.A].Op != p.Current || filter.B < 0 {
		t.Fatal(filter)
	}
	scope := code.Code[filter.B]
	if scope.Op != p.Scope || scope.A <= int(filter.Value) {
		t.Fatal(scope)
	}
	eq := code.Code[scope.Value]
	arg := code.Code[eq.A]
	if eq.Op != p.Equal || arg.Op != p.Save || code.Code[arg.B].Op != p.Local || code.Code[arg.B].A != int(filter.Value) {
		t.Fatal(eq, arg)
	}
}

func BenchmarkSequenceLower(b *testing.B) {
	m := sequenceModel()
	b.ReportAllocs()
	for b.Loop() {
		if code, err := Lower(b.Context(), m); err != nil || !code.Composite {
			b.Fatal(err)
		}
	}
}

// Cond(S) == IF S={} THEN {} ELSE Permutations(S)
// Sym == Cond({})
func conditionalSymmetry() *model.Model {
	m := fixture()
	mod := m.Project.Root
	t := mod.Unit.Tree
	t.Nodes = append(t.Nodes,
		s.Node{Kind: s.Definition, Child: 10},
		s.Node{Kind: s.Parameter, Next: 11},
		s.Node{Kind: s.If, Child: 12},
		s.Node{Kind: s.Binary, Head: 1, Child: 13, Next: 15},
		s.Node{Kind: s.Ref, Next: 14},
		s.Node{Kind: s.Set},
		s.Node{Kind: s.Set, Next: 16},
		s.Node{Kind: s.Call, Child: 17},
		s.Node{Kind: s.Ref, Next: 18},
		s.Node{Kind: s.Ref},
		s.Node{Kind: s.Call, Child: 20},
		s.Node{Kind: s.Ref, Next: 21},
		s.Node{Kind: s.Set})
	mod.Levels = append(mod.Levels, make([]r.Level, 13)...)
	param := &r.Symbol{Module: mod, ID: 10, Kind: s.Parameter}
	mod.Refs[13] = r.Reference{Target: param}
	mod.Refs[17] = r.Reference{Target: &r.Symbol{Name: "Permutations", Kind: s.Definition, Arity: 1}}
	mod.Refs[18] = r.Reference{Target: param}
	mod.Refs[20] = r.Reference{Target: &r.Symbol{Module: mod, ID: 9, Kind: s.Definition, Arity: 1, Formals: []*r.Symbol{param}}}
	m.Symmetry = &r.Expr{Module: mod, ID: 19}
	return m
}

func TestConditionalSymmetry(t *testing.T) {
	pgm, err := Lower(t.Context(), conditionalSymmetry())
	if err != nil || len(pgm.Symmetry) != 1 || !pgm.Composite {
		t.Fatal(err)
	}
	entry := pgm.Code[pgm.Symmetry[0]]
	if entry.Op != p.Scope || pgm.Code[entry.Value].Op != p.Conditional {
		t.Fatal(entry)
	}
}
func BenchmarkConditionalSymmetry(b *testing.B) {
	m := conditionalSymmetry()
	for b.Loop() {
		if pgm, err := Lower(b.Context(), m); err != nil || len(pgm.Symmetry) != 1 {
			b.Fatal(err)
		}
	}
}

func TestFullNext(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(*model.Model)
		reuse bool
	}{
		{"identical", func(*model.Model) {}, true},
		{"different action", func(m *model.Model) {
			tr := m.Project.Root.Unit.Tree
			tr.Nodes = append(tr.Nodes, tr.Nodes[5])
			m.Behavior[1].Expr.ID = s.ID(len(tr.Nodes) - 1)
			m.Project.Root.Levels = append(m.Project.Root.Levels, r.Action)
		}, false},
		{"view", func(m *model.Model) { m.View = &r.Expr{Module: m.Project.Root, ID: 3} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := temporalFixture()
			tc.edit(m)
			code, err := Lower(t.Context(), m)
			if err != nil {
				t.Fatal(err)
			}
			for _, action := range code.Temporal.Actions {
				if action.FullNext != tc.reuse {
					t.Fatal(action)
				}
			}
		})
	}
}

// Reuse the variable and transition from fixture. Add x \in STRING as a
// separate invariant to test lowering without a parser or filesystem.
func stringDomainModel() *model.Model {
	m := fixture()
	mod := m.Project.Root
	tree := mod.Unit.Tree
	tree.Tokens.File, _ = source.New("Unit.tla", "x = 0\nx' = 1\nx \\in STRING")
	tree.Tokens.Items = append(tree.Tokens.Items, source.Range{Start: 15, End: 18}, source.Range{Start: 19, End: 25})
	tree.Nodes = append(tree.Nodes, s.Node{Kind: s.Binary, Head: 7, Child: 10}, s.Node{Kind: s.Ref, Next: 11}, s.Node{Kind: s.Literal, Head: 8})
	mod.Refs[10] = mod.Refs[3]
	mod.Levels = append(mod.Levels, r.State, r.State, 0)
	m.Obligations = []model.Obligation{{Kind: "invariant", Request: settings.Entry{Name: "OK"}, Expr: r.Expr{Module: mod, ID: 9}}}
	return m
}

func TestStringDomain(t *testing.T) {
	code, err := Lower(t.Context(), stringDomainModel())
	if err != nil {
		t.Fatal(err)
	}
	ins := code.Code[code.Invariants[0].Expr]
	if ins.Op != p.InDomain || code.DomainTests[ins.B].Op != p.InString || code.Code[ins.A].Op != p.Current {
		t.Fatal(ins)
	}
}

func BenchmarkStringDomain(b *testing.B) {
	m := stringDomainModel()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Lower(b.Context(), m); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDeferredOverride(t *testing.T) {
	diag := &source.Error{Kind: "unsupported", Message: "unsupported:temporal override body"}
	// No source tree is available. Accessing one would panic.
	if out, err := Lower(t.Context(), &model.Model{Deferred: diag}); out != nil || err != diag {
		t.Fatal(out, err)
	}
}

func BenchmarkLowerInstances(b *testing.B) {
	m := nestedModel()
	mod := m.Project.Root
	ref := mod.Refs[4]
	ns := &r.Symbol{Module: mod}
	m.Assignments = nil
	for i := 0; i < 128; i++ {
		path := ref.Path.Qualify(&r.Symbol{Module: mod}, 0).Qualify(ns, 0)
		target := r.Reference{Target: ref.Target, Path: path}
		m.Assignments = append(m.Assignments, model.Assignment{From: target, Setting: settings.Entry{Literal: &settings.Literal{Text: "3"}}})
		if i == 63 {
			mod.Refs[4] = target
		}
	}
	var e *source.Error
	m.Overrides, e = model.Index(m.Assignments)
	if e != nil {
		b.Fatal(e)
	}
	for b.Loop() {
		code, err := Lower(b.Context(), m)
		if err != nil || code.Code[code.Code[code.Constraints[0].Expr].B].Value != 12 {
			b.Fatal(err)
		}
	}
}

func TestConfiguredPredicateLowering(t *testing.T) {
	m := fixture()
	mod := m.Project.Root
	request := settings.Entry{Directive: "INVARIANT", Name: "Satisfied"}
	// A declaration has no expression instructions. Lowering the shadowed
	// body, even speculatively, would try to evaluate a variable declaration.
	satisfied := model.Obligation{Request: request, Kind: "invariant", Origin: model.Satisfied, Expr: r.Expr{Module: mod, ID: 1}}
	m.Checks = []string{"Satisfied", "Replaced", "Direct"}
	m.Obligations = []model.Obligation{satisfied}
	filter := satisfied
	filter.Kind = "CONSTRAINT"
	filter.Request.Directive = filter.Kind
	m.Constraints = []model.Obligation{filter}
	for _, tc := range []struct {
		name   string
		origin model.Origin
	}{{"Replaced", model.Replaced}, {"Direct", model.Original}} {
		ob := model.Obligation{Request: settings.Entry{Directive: "INVARIANT", Name: tc.name}, Kind: "invariant", Origin: tc.origin, Expr: r.Expr{Module: mod, ID: 4}}
		m.Obligations = append(m.Obligations, ob)
	}
	code, err := Lower(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	if len(code.Checks) != 3 || code.Checks[0] != "Satisfied" || len(code.Constraints) != 0 || len(code.Constants) != 1 || code.Constants[0].Name != "Direct" || len(code.Invariants) != 1 || code.Invariants[0].Name != "Replaced" {
		t.Fatal(code)
	}
	m.ConstantsOnly = true
	m.Behavior = nil
	delete(mod.Exports, "x")
	code, err = Lower(t.Context(), m)
	if err != nil || !code.ConstantsOnly || len(code.Checks) != 3 || len(code.Constants) != 2 || len(code.Invariants) != 0 {
		t.Fatal(code, err)
	}
}

// Extend the existing unary callback fixture to SortSeq(x, LAMBDA v,w: v=w).
func sortModel() *model.Model {
	m := sequenceModel()
	mod := m.Project.Root
	t := mod.Unit.Tree
	t.Nodes[17].Next = 21
	t.Nodes = append(t.Nodes, s.Node{Kind: s.Parameter, Next: 18})
	t.Nodes[20] = s.Node{Kind: s.Ref}
	mod.Levels = append(mod.Levels, r.Constant)
	second := &r.Symbol{Module: mod, ID: 21, Kind: s.Parameter}
	mod.Refs[20] = r.Reference{Target: second}
	op := mod.Refs[16].Target
	op.Arity, op.Formals = 2, append(op.Formals, second)
	mod.Refs[15] = r.Reference{Target: &r.Symbol{Name: "SortSeq", Kind: s.Definition, Arity: 2, Parameters: []int{0, 2}}}
	return m
}

func TestSortSequenceLower(t *testing.T) {
	code, err := Lower(t.Context(), sortModel())
	if err != nil {
		t.Fatal(err)
	}
	sort := code.Code[code.Invariants[0].Expr]
	if !code.Composite || sort.Op != p.SortSeq || code.Code[sort.A].Op != p.Current || sort.B < 0 {
		t.Fatal(sort)
	}
	scope := code.Code[sort.B]
	if scope.Op != p.Scope || scope.A <= int(sort.Value)+1 {
		t.Fatal(scope)
	}
	test := code.Code[scope.Value]
	for j, id := range []int{test.A, test.B} {
		arg := code.Code[id]
		if test.Op != p.Equal || arg.Op != p.Save || code.Code[arg.B].Op != p.Local || code.Code[arg.B].A != int(sort.Value)+j {
			t.Fatal(test, arg)
		}
	}
}

func BenchmarkSortSequenceLower(b *testing.B) {
	m := sortModel()
	b.ReportAllocs()
	for b.Loop() {
		if code, err := Lower(b.Context(), m); err != nil || !code.Composite {
			b.Fatal(err)
		}
	}
}
