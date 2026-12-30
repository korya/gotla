package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

// Exercise the same model through the actual CLI and both execution modes.
// Use only TLC reference outcomes, never historical prototype verdicts.
func comparisonRun(t *testing.T, binary, src, cfg string, exit int) observation {
	t.Helper()
	return comparisonProject(t, binary, map[string]string{"Audit.tla": src, "Audit.cfg": cfg}, exit)
}
func comparisonProject(t *testing.T, binary string, inputs map[string]string, exit int) observation {
	t.Helper()
	dir := t.TempDir()
	root, config := filepath.Join(dir, "Audit.tla"), filepath.Join(dir, "Audit.cfg")
	for name, data := range inputs {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), binary, "check", root, "--config", config, "--max-states", "1000", "--json")
	out, err := cmd.CombinedOutput()
	var got observation
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit || json.Unmarshal(out, &got) != nil || got.Exhaustive != (exit == 0) {
		t.Fatalf("want exit %d, got %s %v", exit, out, err)
	}
	compareWorkers(t, compileModel(t, root, config), 1000, string(out))
	if exit == 2 && (got.Kind != "unsupported" || got.Line == 0 || got.Cause == "" || len(got.Pending) == 0 || got.Trace != nil) {
		t.Fatal(got)
	}
	if exit == 1 && (got.Trace == nil || got.Kind != "invariant" || got.Property != "Check") {
		t.Fatal(got)
	}
	return got
}

const auditHeader = "---- MODULE Audit ----\nEXTENDS Integers, Sequences, FiniteSets, TLC\n"
const auditConfig = "INIT Init\nNEXT Next\nINVARIANT Check\n"

func TestTupleComparisonTrials(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	type fixture struct {
		Name   string
		Module string `json:"Audit.tla"`
		Config string `json:"Audit.cfg"`
	}
	frozen := map[string]fixture{}
	for _, file := range []string{"score-v1/sequences-and-sets", "score-v2/matrix-sequences"} {
		data, err := os.ReadFile("../../testdata/compatibility/" + file + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var cases []fixture
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
		for _, f := range cases {
			frozen[f.Name] = f
		}
	}
	data, err := os.ReadFile("../../experiments/milestone-6.5/tuple-comparisons.tsv")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")[1:] {
		r := strings.Split(line, "\t")
		if len(r) != 10 {
			t.Fatal(line)
		}
		name := r[0]
		switch name {
		case "unsupported-sort", "p-morecprod", "p-check-cartesian", "p-check-cartesian-negative":
			continue
		}
		if r[1] != "0" && r[1] != "12" {
			continue
		}
		checked++
		t.Run(name, func(t *testing.T) {
			src, cfg := auditHeader+strings.ReplaceAll(r[6], `\n`, "\n")+"\nInit == "+r[7]+"\nNext == "+r[8]+"\nCheck == "+r[9]+"\n====", auditConfig
			if r[6] == "-" {
				src, cfg = frozen[name].Module, frozen[name].Config
			}
			exit := 0
			if r[1] == "12" {
				exit = 1
			}
			got := comparisonRun(t, binary, src, cfg, exit)
			if exit == 1 {
				states := got.Trace.States
				if len(states) == 0 || len(states) != len(got.Trace.Steps) || got.Trace.Steps[0].Action != "Init" {
					t.Fatal(got.Trace)
				}
				if strings.Contains(src, "Check == ok") && (len(states) != 2 || states[0]["ok"] != "TRUE" || states[1]["ok"] != "FALSE" || states[1]["x"] != states[0]["x"] || got.Trace.Steps[1].Action != "Next") {
					t.Fatal(got.Trace)
				}
			}
			if strings.Contains(src, "PrintT(9)") && !slices.Equal(got.Values, []string{"9"}) {
				t.Fatal(got.Values)
			}
		})
	}
	if checked != 178 {
		t.Fatal(checked)
	}
}

func TestTupleLookupDirection(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		name, x, test string
		exit          int
	}{
		{"stored", `<<"a","b">>`, `x \notin s`, 1},
		{"named", `<<"a","b">>`, `x \notin C`, 1},
		{"fresh", `<<"a","b">>`, `x \notin {"ab"}`, 2},
		{"intersection", `<<"a","b">>`, `x \notin (s \cap {"ab"})`, 1},
		{"difference", `<<"a","b">>`, `x \notin (s \ {})`, 1},
		{"union", `<<"a","b">>`, `x \notin (s \cup {})`, 2},
		{"filter", `<<"a","b">>`, `x \notin {t \in {"ab"} : TRUE}`, 1},
		{"image", `<<"a","b">>`, `x \notin {t : t \in {"ab"}}`, 2},
		{"image hit first", `"ab"`, `x \in {IF k=1 THEN <<"a","b">> ELSE <<1,2>> : k \in 1..2}`, 0},
		{"image error first", `"ab"`, `x \in {IF k=1 THEN <<1,2>> ELSE <<"a","b">> : k \in 1..2}`, 2},
		{"nested", `<<<<"a">>>>`, `x # <<"a">>`, 1},
		{"nested set", `<<"a">>`, `x \notin {<<<<"a">>>>}`, 1},
		{"nested function", `"a"`, `<<[i \in 1..1 |-> "a"]>> = x`, 2},
		{"nested tuple", `"a"`, `<<<<"a">>>> = x`, 0},
		{"unproven state", `"ab"`, `x \in { [i \in 1..2 |-> IF i=1 THEN "a" ELSE "b"] }`, 2},
		{"earlier normalization", `"ab"`, `LET V == {<<"a","b">>} IN Cardinality(V)=1 /\ x \in V`, 2},
		{"late evaluation error", `"ab"`, `x \in {<<"a","b">>,<<1 \div 0>>}`, 3},
		{"dead branch", `"ab"`, `TRUE \/ x \in C`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := auditHeader + `VARIABLES x,ok,s
C == {"ab"}
Init == x = ` + tc.x + ` /\ ok = TRUE /\ s = {"ab"}
Next == x'=x /\ s'=s /\ ok' = (` + tc.test + `)
Check == ok
====`
			comparisonRun(t, binary, src, auditConfig, tc.exit)
		})
	}
	for _, d := range []string{`{"ab","ba","aa"}`, `{"ab","aa","ba"}`} {
		comparisonRun(t, binary, auditHeader+`VARIABLES x,s
Init == x = <<"a","b">> /\ s = `+d+`
Next == x'=x /\ s'=s
Check == x \notin s
====`, auditConfig, 2)
	}
}

func TestTupleAssignments(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		name, x, next, check string
		exit, count          int
	}{
		{"read after copy", `"ab"`, `x'=x /\ x \in {<<"a","b">>}`, `x="ab"`, 0, 1},
		{"reverse generator", `"a"`, `x' \in {<<"a">>, "a"}`, `x="a"`, 2, 0},
		{"reverse quantified", `"a"`, `\E y \in {<<"a">>,"a"} : x'=y /\ x'=x`, `x="a"`, 2, 0},
		{"nested generator", `"a"`, `x' \in {<<"a">>,<<<<"a">>>>}`, `x="a"`, 0, 2},
		{"reverse enabled unchanged", `<<"a">>`, `x'=x`, `ENABLED (x' = "a" /\ UNCHANGED x)`, 2, 0},
		{"reverse unchanged", `"a"`, `x'= <<"a">> /\ UNCHANGED x`, `TRUE`, 2, 0},
		{"reverse action", `"a"`, `x'= <<"a">>`, `[][FALSE]_x`, 2, 0},
		{"box", `<<"a">>`, `x'="a"`, `[][UNCHANGED x]_x`, 0, 2},
		{"reverse box", `"a"`, `x'= <<"a">>`, `[][UNCHANGED x]_x`, 2, 0},
		{"probe", `"ab"`, `x'=x /\ x' \in {<<"a","b">>}`, `x="ab"`, 0, 1},
		{"enumerate", `"ab"`, `x' \in {<<"a","b">>} /\ x'=x`, `x="ab"`, 0, 2},
		{"repeat", `"ab"`, `x' = <<"a","b">> /\ x'=x`, `x="ab"`, 0, 2},
		{"reverse", `"ab"`, `x'=x /\ x' = <<"a","b">>`, `x="ab"`, 2, 0},
		{"normalize", `"a"`, `x' \in {"a", <<"a">>} /\ x'=x`, `x="a"`, 0, 1},
		{"quantified", `"a"`, `\E y \in {"a",<<"a">>} : x'=y /\ x'=x`, `x="a"`, 0, 1},
		{"homogeneous", `"a"`, `x' \in {<<"a">>,<<"b">>} /\ x'=x`, `x="a"`, 0, 2},
		{"enabled", `<<"a">>`, `x'=x`, `ENABLED (x' = <<"a">> /\ x' = "a")`, 0, 1},
		{"enabled function", `<<"a">>`, `x'=x`, `ENABLED (x' = [i \in 1..1 |-> "a"] /\ x' = "a")`, 2, 0},
		{"enabled unchanged", `"a"`, `x'=x`, `ENABLED (x' = <<"a">> /\ UNCHANGED x)`, 0, 1},
		{"unchanged", `<<"a">>`, `x' = "a" /\ UNCHANGED x`, `TRUE`, 0, 2},
		{"action", `<<"a">>`, `x' = "a"`, `[][FALSE]_x`, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := auditConfig
			if strings.HasPrefix(tc.check, "[]") {
				cfg = strings.Replace(cfg, "INVARIANT", "PROPERTY", 1)
			}
			got := comparisonRun(t, binary, auditHeader+"VARIABLE x\nInit == x = "+tc.x+"\nNext == "+tc.next+"\nCheck == "+tc.check+"\n====", cfg, tc.exit)
			if tc.exit == 0 && int(got.Count) != tc.count {
				t.Fatal(got)
			}
		})
	}
}

func testTupleAuthoring(t *testing.T, p *projectCLI) {
	const name = "Audit.tla"
	const src = auditHeader + `VARIABLE x
Init==x= <<"a","b">>
Next==x'=x
Check==x# "ab"
Display == [ok |-> "ab" = x]
====
`
	p.write(name, src)
	p.write("Audit.cfg", auditConfig+"ALIAS Display\n")
	path := p.path(name)
	check := func() {
		p.run(0, "validate", path)
		got := p.run(1, "check", path)
		tr := got.Trace
		if got.Property != "Check" || tr == nil || len(tr.States) != 1 || len(tr.Aliases) != 1 || tr.Aliases[0]["_ALIASEvalError"] == "" || tr.Aliases[0]["x"] != tr.States[0]["x"] || tr.States[0]["x"] != `<<"a", "b">>` {
			t.Fatal(got, tr)
		}
	}
	check()
	if got := p.run(4, "check", path, "--output", path); got.Cause != "write" {
		t.Fatal(got)
	}
	format, assertFile := formatHelpers(t, p)
	assertFile(name, src)
	format(0, "", name, "--write")
	format(0, "", name, "--check")
	check()
	cmd := exec.CommandContext(t.Context(), p.binary, "check", path)
	out, err := cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), "Check") {
		t.Fatal(string(out), err)
	}
	assertFile("Audit.cfg", auditConfig+"ALIAS Display\n")
}
