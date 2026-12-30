package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

func TestRenderingGuard(t *testing.T) {
	c := emptyStage(t, testbinary.Candidate(t, "."))
	c.write("Audit.cfg", "INIT Init\nNEXT Next\nINVARIANT Check\n")
	for _, init := range []string{"1..3", "{1,2,3}"} {
		c.write("Audit.tla", `---- MODULE Audit ----
EXTENDS Integers, TLC
VARIABLES x, ok
Init == x = `+init+` /\ ok = TRUE
Next == x'=x /\ ok' = (ToString(x) # "1..3")
Check == ok
====`)
		if init == "1..3" {
			r := c.run(1, "check", c.path("Audit.tla"))
			if r.Property != "Check" || r.Trace == nil || len(r.Trace.States) != 2 {
				t.Fatalf("%+v", r)
			}
			for i, ok := range []string{"TRUE", "FALSE"} {
				if s := r.Trace.States[i]; s["x"] != "1..3" || s["ok"] != ok {
					t.Fatal(s)
				}
			}
		} else if r := c.run(0, "check", c.path("Audit.tla")); r.Count != 1 || !r.Exhaustive {
			t.Fatal(r)
		}
	}
}

// Only the pinned TLC columns supply expectations. The base and exploratory
// prototype columns remain historical evidence.
func TestRenderingTrials(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	data, err := os.ReadFile("../../experiments/milestone-6.5/rendering.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")[1:]
	if len(rows) != 144 {
		t.Fatal(len(rows))
	}
	for _, line := range rows {
		cols := strings.Split(line, "\t")
		if len(cols) != 13 {
			t.Fatal(line)
		}
		name := cols[0]
		t.Run(name, func(t *testing.T) {
			var files map[string]string
			var events []string
			if json.Unmarshal([]byte(cols[12]), &files) != nil || json.Unmarshal([]byte(cols[3]), &events) != nil {
				t.Fatal(line)
			}
			switch name {
			case "phase-view", "phase-stateDependent":
				c := emptyStage(t, binary)
				for k, v := range files {
					c.write(k, v)
				}
				r := c.run(2, "check", c.path("Audit.tla"))
				if r.Cause != "unsupported:effects in VIEW" {
					t.Fatal(r)
				}
				return
			case "probe-stress-directeval":
				if cols[1] != "151" {
					t.Fatal(line)
				}
				c := emptyStage(t, binary)
				for k, v := range files {
					c.write(k, v)
				}
				if r := c.run(3, "check", c.path("Audit.tla")); r.Kind != "constant-false" {
					t.Fatal(r)
				}
				return
			}
			exit := 0
			switch cols[1] {
			case "12":
				exit = 1
			case "0":
			default:
				t.Fatal(line)
			}
			got := comparisonProject(t, binary, files, exit)
			if exit == 0 && strconv.Itoa(got.Count) != cols[2] || !slices.Equal(events, got.Values) {
				t.Fatalf("want count %s events %q, got %d %q", cols[2], events, got.Count, got.Values)
			}
			if strings.HasPrefix(name, "generation-representative") {
				// The same equal candidates produced after the initial state must
				// keep the same first representative as the quantified Init.
				src := strings.Replace(files["Audit.tla"], "Init == ", "Init == x = {}\nNext == ", 1)
				src = strings.Replace(src, ": x = (IF", ": x' = (IF", 1)
				src = strings.Replace(src, "Next == x'=x\n", "", 1)
				after := comparisonRun(t, binary, src, auditConfig, exit)
				if !slices.Equal(after.Values, append([]string{`"{}"`}, events...)) {
					t.Fatal(after.Values)
				}
			}
		})
	}
}

func TestRenderingOperations(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		name, initial, expr string
		want                []string
	}{
		{"numeric override", "0", `PrintT(ToString((2 :> 2) @@ (1 :> 1)))`, []string{`"<<1, 2>>"`}},
		{"standard names", "0", `PrintT(ToString({"c","b","a"}))`, []string{`"{\"a\", \"b\", \"c\"}"`}},
		{"shared membership", "0", `LET R == [z |-> 0, x |-> 1] IN R \in {[x |-> 1,z |-> 0]} /\ PrintT(ToString(R))`, []string{`"[x |-> 1, z |-> 0]"`}},
		{"self comparison", "0", `LET F == [z |-> 0,x |-> 1] IN PrintT(ToString(F)) /\ F=F /\ PrintT(ToString(F))`, []string{`"[z |-> 0, x |-> 1]"`, `"[x |-> 1, z |-> 0]"`}},
		{"no-op update", "0", `LET F == [z |-> 0,x |-> 1] IN [F EXCEPT !.z = @] = [x |-> 1,z |-> 0] /\ PrintT(ToString(F))`, []string{`"[z |-> 0, x |-> 1]"`}},
		{"full slice", `[k \in 1..2 |-> k]`, `PrintT(ToString(DOMAIN SubSeq(x,1,2)))`, []string{`"1..2"`}},
		{"empty override", "<<1,2>>", `PrintT(ToString(DOMAIN (x @@ <<>>)))`, []string{`"{1, 2}"`}},
		{"function before lookup", "1", `LET F[i \in 1..2] == i+x IN PrintT(ToString(DOMAIN F)) /\ F[1]=2`, []string{`"{1, 2}"`}},
		{"function after lookup", "1", `LET F[i \in 1..2] == i+x IN F[1]=2 /\ PrintT(ToString(DOMAIN F))`, []string{`"1..2"`}},
		{"first equal member", "{1..2,{1,2},1..2}", `PrintT(ToString(x))`, []string{`"{1..2}"`}},
		{"duplicate event", "1..2", `PrintT(ToString(x)) /\ PrintT(ToString(x))`, []string{`"1..2"`, `"1..2"`}},
		{"dormant unknown", "0", `IF x=0 THEN TRUE ELSE ToString({ToString(x),ToString(x+1)})=""`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := comparisonRun(t, binary, auditHeader+"VARIABLE x\nInit == x = "+tc.initial+"\nNext == x'=x\nCheck == "+tc.expr+"\n====", auditConfig, 0)
			if !slices.Equal(got.Values, tc.want) {
				t.Fatal(got.Values)
			}
		})
	}
}

func TestRenderingWitness(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	c := emptyStage(t, binary)
	c.write("Audit.cfg", auditConfig+"ALIAS Display\n")
	src := auditHeader + `VARIABLE x
Init == x = [k \in 1..2 |-> k]
Next == x'=x
Check == ToString(DOMAIN x) # "{1, 2}"
Display == [label |-> ToString(DOMAIN x)]
====`
	c.write("Audit.tla", src)
	file := c.path("Audit.tla")
	verify := func() {
		c.run(0, "validate", file)
		got := c.run(1, "check", file)
		if got.Property != "Check" || got.Trace == nil || got.Trace.States[0]["x"] != "(1 :> 1 @@ 2 :> 2)" || got.Trace.Aliases[0]["label"] != `"{1, 2}"` {
			t.Fatal(got, got.Trace)
		}
	}
	verify()
	format, _ := formatHelpers(t, c)
	format(0, "", "Audit.tla", "--write")
	format(0, "", "Audit.tla", "--check")
	verify()
	if got := c.run(4, "check", file, "--output", file); got.Cause != "write" {
		t.Fatal(got)
	}
	cmd := exec.CommandContext(t.Context(), binary, "check", file)
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "1 :> 1") {
		t.Fatal(string(out), err)
	}
	c.write("Audit.tla", strings.Replace(src, `[k \in 1..2 |-> k]`, "<<1,2>>", 1))
	c.run(0, "check", file)
	c.write("Audit.tla", strings.Replace(src, `ToString(DOMAIN x) # "{1, 2}"`, "x # x", 1))
	if r := c.run(1, "check", file); r.Trace == nil || r.Trace.Aliases[0]["_ALIASEvalError"] == "" {
		t.Fatal(r.Trace)
	}
}

func TestRenderingEdges(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	const start = auditHeader + `VARIABLE x
Init == x = 1..3
Next == x' = {1,2,3}
Check == ToString(x)="1..3"
`
	for _, tc := range []struct{ name, body, extra, kind, property string }{
		{"action", `Step == [][ToString(x') = ToString(x)]_<<x, ToString(x)>>`, "PROPERTY Step", "action", "Step"},
		{"constraint", `C == ToString(x)="1..3"`, "CONSTRAINT C", "invariant", "Check"},
		{"view", `V == ToString(x)`, "VIEW V", "invariant", "Check"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := emptyStage(t, b)
			c.write("Audit.tla", start+tc.body+"\n====")
			c.write("Audit.cfg", auditConfig+tc.extra+"\n")
			r := c.run(1, "check", c.path("Audit.tla"))
			if r.Kind != tc.kind || r.Property != tc.property || r.Trace == nil || len(r.Trace.States) != 2 || r.Trace.States[0]["x"] != "1..3" || r.Trace.States[1]["x"] != "{1, 2, 3}" {
				t.Fatal(r, r.Trace)
			}
		})
	}
	const fairness = `Spec == Init /\ [][Next]_x /\ WF_x(Next)
Goal == <> (ToString(x)="bad")
V == x
Constant == 0
====`
	for _, view := range []string{"", "VIEW V", "VIEW Constant"} {
		t.Run("fairness "+view, func(t *testing.T) {
			c := emptyStage(t, b)
			c.write("Audit.cfg", "SPECIFICATION Spec\nINVARIANT Check\nPROPERTY Goal\n"+view+"\n")
			for _, opt := range []bool{false, true} {
				args := []string{"check", c.path("Audit.tla")}
				if opt {
					if view == "" {
						continue
					}
					args = append(args, "--temporal-view")
				}
				c.write("Audit.tla", start+fairness)
				if r := c.run(2, args...); r.Cause != "unsupported:rendering evidence" || r.Trace != nil || len(r.Pending) == 0 {
					t.Fatal(r)
				}
				c.write("Audit.tla", strings.Replace(start, "{1,2,3}", "x", 1)+fairness)
				if r := c.run(1, args...); r.Kind != "temporal" || r.Trace == nil || r.Trace.Loop != 1 || r.Trace.ViewLoop != 0 || r.Trace.States[0]["x"] != "1..3" {
					t.Fatal(r, r.Trace)
				}
			}
		})
	}
}

func TestRenderingUncertain(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	for _, src := range []string{
		`Init == x = 0
Next == x' = x
Check == PrintT(x) /\ ToString({ToString(x),ToString(x+1)})=""`,
		`Init == x = 0
Next == \E s \in {ToString(x),ToString(x+1)} : x' = 1
Check == PrintT(x) /\ x=0`,
	} {
		got := comparisonRun(t, b, auditHeader+"VARIABLE x\n"+src+"\n====", auditConfig, 2)
		if got.Cause != "unsupported:rendering evidence" || !slices.Equal(got.Values, []string{"0"}) {
			t.Fatal(got)
		}
	}
}

// A fresh record still has its construction order. Eagerly caching its
// normalized value can turn the second state's violation into a pass.
func TestRenderingFreshRecordGuard(t *testing.T) {
	const src = auditHeader + `VARIABLES x, n
a == 3
Init == x = 0 /\ n = 0
Next == x' = x /\ n' = 1
Check == n = 0 \/ ToString([b |-> 1, a |-> 0]) # "[b |-> 1, a |-> 0]"
====`
	r := comparisonRun(t, testbinary.Candidate(t, "."), src, auditConfig, 1)
	if len(r.Trace.States) != 2 || r.Trace.States[0]["n"] != "0" || r.Trace.States[1]["n"] != "1" {
		t.Fatal(r.Trace)
	}
}
