package frontend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/bind"
	"github.com/korya/gotla/internal/config"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/resolve"
	"github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
)

func memory(inputs map[string]string) project.Operations {
	read := func(_ context.Context, name string) (*source.File, *source.Error) {
		text, ok := inputs[filepath.Base(name)]
		if !ok {
			return nil, &source.Error{Kind: "missing"}
		}
		return source.New(name, text)
	}
	l := load.Loader{Read: read, Parse: parser.Parse, Standard: resolve.Standard}
	return project.Operations{Load: l.Load, Read: read, Resolve: resolve.Project, ParseConfig: config.Parse, Bind: bind.Model}
}

func TestSemantics(t *testing.T) {
	for _, test := range []struct {
		body      string
		line, col int
	}{
		{"VARIABLE x\nASSUME x=1", 3, 1},
		{"VARIABLE x\nF(p) == p'\nY == F(x')", 4, 6},
		{"VARIABLE x\nY == (x'=x) /\\ []TRUE", 3, 6},
		{"RECURSIVE F(_)\nA == F(3)", 2, 11},
		{"P == Missing", 2, 6}, {"\tP == Missing", 2, 14}, {"P == (* 😀 *) Missing", 2, 15},
		{"F(x) == x\nP == F(1,2)", 3, 7}, {"VARIABLE x\nP == (x')'", 3, 6},
		{"CONSTANT x\nP(x) == x", 3, 3}, {"EXTENDS Nowhere", 2, 9},
		{"EXTENDS Naturals\nP == 1 = 2 = 3", 3, 12},
		{"F(G(_)) == G(1)\nP == F(1)", 3, 8},
	} {
		op := memory(map[string]string{"M.tla": "---- MODULE M ----\r\n" + test.body + "\r\n===="})
		_, e := op.Validate(t.Context(), "M.tla")
		if e == nil {
			t.Fatal("accepted", test.body)
		}
		if l, c := e.At.Position(); l != test.line || c != test.col {
			t.Error(test.body, e)
		}
	}
	for _, body := range []string{
		"A(x) == x\nB(x) == LET Id(y) == y IN Id(x)\nTHEOREM \\A x \\in {1} : A(x) = B(x)\nPROOF\n<1>1. TRUE\n OBVIOUS\n<1>2. QED\n BY <1>1",
		"---- MODULE Child ----\nValue == TRUE\n====\nI == INSTANCE Child\nP == I!Value",
	} {
		op := memory(map[string]string{"M.tla": "---- MODULE M ----\n" + body + "\n===="})
		if _, e := op.Validate(t.Context(), "M.tla"); e != nil {
			t.Error(e)
		}
	}
}

func TestInstances(t *testing.T) {
	inputs := map[string]string{
		"M.tla":        "---- MODULE M ----\nSmall == INSTANCE Envelope WITH Max <- 1\nLarge == INSTANCE Envelope WITH Max <- 3\nA == Small!Valid(2)\nB == Large!Valid(2)\n====",
		"Envelope.tla": "---- MODULE Envelope ----\nCONSTANT Max\nB == INSTANCE Bounds WITH Top <- Max\nValid(i) == B!Inside(i)\n====",
		"Bounds.tla":   "---- MODULE Bounds ----\nEXTENDS Naturals\nCONSTANT Top\nInside(n) == n \\in 0..Top\n====",
	}
	op := memory(inputs)
	p, e := op.Validate(t.Context(), "M.tla")
	if e != nil {
		t.Fatal(e)
	}
	small, large := p.Root.Exports["Small"].Instance, p.Root.Exports["Large"].Instance
	if small.Module != large.Module {
		t.Fatal("duplicate resolution")
	}
	limit := small.Module.Exports["Max"]
	for env, want := range map[*resolved.Instance]string{small: "1", large: "3"} {
		val := env.Bindings[limit]
		if p.Root.Unit.Tree.Name(val.ID) != want {
			t.Fatal(val)
		}
	}
	for _, bad := range []string{"", " WITH Bad <- 2", " WITH Max <- 1, Max <- 2"} {
		inputs["M.tla"] = "---- MODULE M ----\nI == INSTANCE Envelope" + bad + "\n===="
		if _, e = op.Validate(t.Context(), "M.tla"); e == nil {
			t.Fatal(bad)
		}
	}
	inputs["Base.tla"] = "---- MODULE Base ----\nVARIABLE flag\nReady == flag\n===="
	for _, rhs := range []string{"x = 2", "x' = 2"} {
		inputs["M.tla"] = "---- MODULE M ----\nVARIABLE x\nflag == " + rhs + "\nB == INSTANCE Base\n===="
		p, e := op.Validate(t.Context(), "M.tla")
		if strings.Contains(rhs, "'") {
			if e == nil {
				t.Fatal(rhs)
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		b := p.Root.Exports["B"].Instance
		if b.Bindings[b.Module.Exports["flag"]].ID != p.Root.Exports["flag"].ID {
			t.Fatal("lost implicit substitution")
		}
	}
}

func TestLocalFacts(t *testing.T) {
	var m corpus.Manifest
	var facts map[string]record.FrontFacts
	for name, dst := range map[string]any{"suites": &m, "frontend": &facts} {
		if err := corpus.Read("../../../testdata/"+name+"/public.json", dst); err != nil {
			t.Fatal(err)
		}
	}
	if err := corpus.Read("../../../testdata/expected/public.json", &m.Expected); err != nil {
		t.Fatal(err)
	}
	cases, err := m.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, c := range cases {
		if c.Workload {
			continue
		}
		count++
		dir := t.TempDir()
		if err = corpus.Stage(c, "../../../testdata/models", "", dir); err != nil {
			t.Fatal(err)
		}
		f := facts[c.ID]
		if err = Check(t.Context(), dir, c, f); err != nil {
			t.Fatal(c.ID, err)
		}
		if c.ID == "UseLimit-Override" {
			f.Settings[0] = "CONSTANT Bound=2"
			if Check(t.Context(), dir, c, f) == nil {
				t.Fatal("lost override accepted")
			}
			if err = os.Remove(filepath.Join(dir, "Bounds.tla")); err != nil {
				t.Fatal(err)
			}
			if Check(t.Context(), dir, c, f) == nil {
				t.Fatal("absent module accepted")
			}
		}
	}
	if count != 34 {
		t.Fatal(count)
	}
}

func TestBindReuse(t *testing.T) {
	inputs := map[string]string{}
	for _, n := range []string{"UseLimit.tla", "Envelope.tla", "Bounds.tla", "UseLimit.cfg", "Override.cfg"} {
		b, err := os.ReadFile("../../../testdata/models/" + n)
		if err != nil {
			t.Fatal(err)
		}
		inputs[n] = string(b)
	}
	op := memory(inputs)
	p, e := op.Validate(t.Context(), "UseLimit.tla")
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"UseLimit.cfg", "Override.cfg", "UseLimit.cfg"} {
		f, e := op.Read(t.Context(), name)
		if e != nil {
			t.Fatal(e)
		}
		cfg, e := op.ParseConfig(t.Context(), f)
		if e != nil {
			t.Fatal(e)
		}
		m, e := op.Bind(t.Context(), p, cfg, false)
		if e != nil || len(m.Assignments) != 1 {
			t.Fatal(e)
		}
		a := m.Assignments[0]
		if a.From.Target != p.Root.Exports["Bound"] {
			t.Fatal("wrong declaration")
		}
		if name == "Override.cfg" {
			if a.To.Target != p.Root.Exports["Ceiling"] {
				t.Fatal("override lost")
			}
		} else if a.To.Target != nil || a.Setting.Value != "2" {
			t.Fatal("leaked binding")
		}
	}
}

func TestFairnessRoles(t *testing.T) {
	inputs := map[string]string{
		"M.tla": `---- MODULE M ----
VARIABLE x
Init == x = FALSE
Next == x' = TRUE
Spec == Init /\ [][Next]_x /\ WF_x(Next) /\ (\A i \in {1}: SF_x(Next))
I == INSTANCE Abstract
Check == I!Spec
====`,
		"Abstract.tla": `---- MODULE Abstract ----
VARIABLE x
Init == x = FALSE
Next == x' = TRUE
Spec == Init /\ [][Next]_x /\ SF_x(Next) /\ (\A i \in {1}: (WF_x(Next)))
====`,
		"M.cfg": "SPECIFICATION Spec\nPROPERTY Check\n",
	}
	op := memory(inputs)
	m, e := op.Check(t.Context(), project.Request{Root: "M.tla"})
	if e != nil || len(m.Behavior) != 4 || len(m.Obligations) != 4 {
		t.Fatal(e)
	}
	if role(m.Behavior[2]) != "fairness:WF_" || role(m.Obligations[2]) != "fairness:SF_" {
		t.Fatal("fairness scope changed")
	}
	if role(m.Behavior[3]) != "quantified fairness:SF_" || role(m.Obligations[3]) != "quantified fairness:WF_" {
		t.Fatal("quantified strength or scope changed")
	}
	for _, o := range m.Obligations {
		if o.Request.Name != "Check" || o.Expr.Env == nil || o.Expr.Module == m.Project.Root || o.Request.At.Text() != "Check" {
			t.Fatal(o)
		}
	}
}

func TestSurveyBindings(t *testing.T) {
	const source = `---- MODULE M ----
VARIABLE x
Init == x = 0
Next == x' = 1
Spec == Init /\ [][Next]_x /\ WF_x(Next)
====`
	const cfg = "SPECIFICATION Spec\n"
	d := t.TempDir()
	c := record.Case{Root: "M", Config: "M.cfg", Checks: []string{"deadlock"}, Files: map[string]record.File{}}
	for name, text := range map[string]string{"M.cfg": cfg, "M.tla": source} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		c.Files[name] = record.File{SHA256: record.Digest([]byte(text))}
	}
	facts := SurveyFacts{Settings: []string{"SPECIFICATION Spec"}, Bindings: []string{"Spec initial M:5:9", "Spec next M:5:17", "Spec fairness:WF_ M:5:31 M.x M.Next"}}
	if err := CheckSurvey(t.Context(), d, c, facts); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"Spec fairness:WF_ M:5:31 M.y M.Next", "Spec fairness:WF_ M:5:31 M.x M.Init", "Spec fairness:SF_ M:5:31 M.x M.Next"} {
		facts.Bindings[2] = bad
		if CheckSurvey(t.Context(), d, c, facts) == nil {
			t.Fatal(bad)
		}
	}
}

func TestSurveyPolicies(t *testing.T) {
	const source = `---- MODULE M ----
VARIABLE x
Init == x = 0
Next == x' = 1
Key == <<x>>
Limit == x = 0
====`
	const cfg = "CONSTANT unused = unused\nINIT Init\nNEXT Next\nVIEW Key\nCONSTRAINT Limit\nCHECK_DEADLOCK FALSE\n"
	d := t.TempDir()
	c := record.Case{Root: "M", Config: "M.cfg", Checks: []string{}, Files: map[string]record.File{}}
	for name, text := range map[string]string{"M.cfg": cfg, "M.tla": source} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		c.Files[name] = record.File{SHA256: record.Digest([]byte(text))}
	}
	facts := SurveyFacts{View: "M:5:8", Surplus: []string{"unused"}, Settings: []string{"CONSTANT unused=unused", "INIT Init", "NEXT Next", "VIEW Key", "CONSTRAINT Limit", "CHECK_DEADLOCK FALSE"}, Bindings: []string{"Init initial M:3:11", "Next next M:4:12", "Limit constraint M:6:12"}}
	if err := CheckSurvey(t.Context(), d, c, facts); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*SurveyFacts){
		func(v *SurveyFacts) { v.View = "" }, func(v *SurveyFacts) { v.Symmetry = v.View }, func(v *SurveyFacts) { v.ConstantsOnly = true }, func(v *SurveyFacts) { v.Bindings = v.Bindings[:2] }, func(v *SurveyFacts) { v.Surplus = nil },
	} {
		bad := facts
		edit(&bad)
		if CheckSurvey(t.Context(), d, c, bad) == nil {
			t.Fatal("accepted different policy", bad)
		}
	}
}

func TestOverrideEvidence(t *testing.T) {
	op := memory(map[string]string{
		"Probe.tla":   "---- MODULE Probe ----\nI == INSTANCE Support\nJ == INSTANCE Support\n====",
		"Support.tla": "---- MODULE Support ----\nF == FALSE\nG == TRUE\n====",
		"Probe.cfg":   "CONSTANT I!F <- J!G\nJ!F = TRUE\nG = [Support] FALSE\nUnused = 1",
	})
	m, err := op.Check(t.Context(), project.Request{Root: "Probe.tla"})
	if err != nil {
		t.Fatal(err)
	}
	directives := []string{"CONSTANT I!F<-J!G", "CONSTANT J!F=TRUE", "CONSTANT G=[Support]FALSE", "CONSTANT Unused=1"}
	verify := func() error { return checkSettings(m, nil, directives, []string{"Unused"}) }
	if e := verify(); e != nil {
		t.Fatal(e)
	}
	if got := strings.Join(bindingFacts(m), " "); got != "Probe.I!Support.F<-Probe.J!Support.G Probe.J!Support.F Support.G" {
		t.Fatal(got)
	}
	a, b := &m.Assignments[0], &m.Assignments[1]
	orig := *a
	a.From.Path = b.From.Path
	if verify() == nil {
		t.Fatal("accepted swapped target")
	}
	*a = orig
	a.To.Path = a.From.Path
	if verify() == nil {
		t.Fatal("accepted swapped replacement")
	}
	*a = orig
	m.Assignments[2].Scope = m.Project.Root
	if verify() == nil {
		t.Fatal("accepted wrong scope")
	}
	if !hasExport(m.Project.Root, "I!F") || hasExport(m.Project.Root, "I!Missing") || hasExport(m.Project.Root, "I!G!F") {
		t.Fatal("incorrect surplus classification")
	}
}

func TestConfiguredPredicateEvidence(t *testing.T) {
	op := memory(map[string]string{
		"Probe.tla": "---- MODULE Probe ----\nVARIABLE x\nInit == x=0\nNext == x'=x\nFilter == FALSE\nCONSTANT Flag\n====",
		"Probe.cfg": "INIT Init\nNEXT Next\nCONSTRAINT Filter\nCONSTANT Flag = TRUE\nPROPERTY Flag\nACTION_CONSTRAINT Filter\nCONSTANT Filter = TRUE",
	})
	m, err := op.Check(t.Context(), project.Request{Root: "Probe.tla"})
	if err != nil {
		t.Fatal(err)
	}
	directives := []string{"INIT Init", "NEXT Next", "CONSTRAINT Filter", "CONSTANT Flag=TRUE", "PROPERTY Flag", "ACTION_CONSTRAINT Filter", "CONSTANT Filter=TRUE"}
	if err := checkSettings(m, []string{"Flag", "deadlock"}, directives, nil); err != nil {
		t.Fatal(err)
	}
	facts := strings.Join(bindingFacts(m), " ")
	if !strings.Contains(facts, "Flag initial Probe:6:10") || strings.Count(facts, "Filter constraint Probe:5:1") != 2 {
		t.Fatal(facts)
	}
}
