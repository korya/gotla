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
	for i, src := range []string{
		`Init == x = 0
Next == x' = x
Check == PrintT(x) /\ ToString({ToString(x),ToString(x+1)})=""`,
		`Init == x = 0
Next == \E s \in {ToString(x),ToString(x+1)} : x' = 1
Check == PrintT(x) /\ x=0`,
	} {
		// TLC already interned the numerals 0 and 1 while parsing.
		// The original checks now reach the same violations as TLC.
		model := auditHeader + "VARIABLE x\n" + src + "\n===="
		known := comparisonRun(t, b, model, auditConfig, 1)
		if len(known.Trace.States) != i+1 || !slices.Equal(known.Values, []string{"0", "1"}[:i+1]) {
			t.Fatal(known)
		}
		// The value 2 appears only at runtime and still has no rank.
		got := comparisonRun(t, b, strings.Replace(model, "x+1", "x+1+1", 1), auditConfig, 2)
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

// Call reuse must not enable unrelated shortcuts, even in a model with
// only one conversion. Keep these controls independent of the frozen score.
func TestRenderingCalls(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const header = "---- MODULE Audit ----\nEXTENDS Integers, TLC\n"
	const one = `VARIABLE n
Init == n = 1
Next == n' = n
`
	const has = `Has(i) == \E j \in 1..400 : j = 400 + i
`
	const shape = `VARIABLE x
Init == x = <<0>>
Next == x' = x
F(k) == \A z \in 1..1 : (IF z = 1 THEN <<"a">> ELSE k) = "a"
Check == ToString(x) # "" /\ `
	for _, tc := range []struct {
		name, model string
		count       int
		cause       string
		values      []string
	}{
		{"rare conversion", `VARIABLES n, v
` + has + `Init == n = 0 /\ v = {1,2}
Next == n' = (n+1) % 1000 /\ v' = v
Check == /\ IF n = 1 THEN ToString(v) = "{1, 2}" ELSE TRUE
         /\ \A k \in 1..12 : ~Has(k)`, 1000, "", nil},
		{"full filter", one + has + `R == 1..3
Check == n = 0 \/ (~Has(n) /\ PrintT(ToString({i \in R : TRUE}))
                         /\ ToString({i \in R : TRUE}) = "{1, 2, 3}")`, 1, "", []string{`"{1, 2, 3}"`}},
		{"empty product evaluates domain once", one + has + `Check == /\ ~Has(n)
         /\ ToString({n}) = "{1}"
         /\ {p \in (IF PrintT("domain") THEN {} ELSE {1}) \X {2} : TRUE} = {}`, 1, "", []string{`"domain"`}},
		{"interval result", one + `Interval(i) == IF \E j \in 1..i : j = i THEN 1..3 ELSE {}
Check == \A j \in 0..1 : PrintT(ToString(Interval(n))) /\ ToString(Interval(n)) = "1..3"`, 1, "", []string{`"1..3"`, `"1..3"`}},
		{"nested fresh sets", one + `F(k) == {t \in {"a", "b"} : k = 1}
Check == n = 0 \/ (ToString(CHOOSE t \in {<<F(n),j>> : j \in 0..1} : TRUE) # "")`, 0, "unsupported:rendering evidence", nil},
		{"literal then lookup", shape + `F(0) /\ F(x[1])`, 0, "unsupported:unproven tuple origin", nil},
		{"lookup then literal", shape + `F(x[1]) /\ F(0)`, 0, "unsupported:unproven tuple origin", nil},
		{"unused failing argument", one + `F(i,k) == \E j \in 1..i : j = i
Check == ToString({n}) # "" /\ F(n,1 \div 0)`, 1, "", nil},
		{"eventful body", one + `F(i) == \E j \in 1..i : PrintT(ToString({j}))
Check == \A k \in 1..2 : F(n)`, 1, "", []string{`"{1}"`, `"{1}"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exit := 0
			if tc.cause != "" {
				exit = 2
			}
			got := comparisonRun(t, binary, header+tc.model+"\n====", auditConfig, exit)
			if got.Cause != tc.cause || got.Count != tc.count || !slices.Equal(got.Values, tc.values) {
				t.Fatal(got)
			}
		})
	}
}

// A back edge to the initial state still has to satisfy Step. Inspect
// the trace and the independently evaluated alias for each occurrence.
func TestRenderingCallOnKnownTarget(t *testing.T) {
	c := emptyStage(t, testbinary.Candidate(t, "."))
	c.write("Audit.tla", auditHeader+`VARIABLE n
Has(i) == \E j \in 1..400 : j = 400 + i
Init == n = 0
Next == n' = 1 - n
Check == ToString({n}) # "" /\ Has(0)
Step == [][Has(0) /\ n' = 1]_n
Display == [label |-> ToString({n})]
====`)
	c.write("Audit.cfg", auditConfig+"PROPERTY Step\nALIAS Display\n")
	got := c.run(1, "check", c.path("Audit.tla"))
	if got.Kind != "action" || got.Property != "Step" || got.Trace == nil || len(got.Trace.States) != 3 || len(got.Trace.Aliases) != 3 {
		t.Fatal(got, got.Trace)
	}
	for j, v := range []string{"0", "1", "0"} {
		if got.Trace.States[j]["n"] != v || got.Trace.Aliases[j]["label"] != `"{`+v+`}"` {
			t.Fatal(got.Trace)
		}
	}
}

// A projection of the initial argument and the state alone would reuse
// Safe(4) when Walk reaches Safe(1). Twice makes the predicate large enough
// to exercise projection analysis. TLC 2.19 reports Check at x = 0.
func TestRenderingRecursiveArgument(t *testing.T) {
	const src = `---- MODULE Audit ----
EXTENDS Integers, TLC
VARIABLE x
Init == x = 0
Next == x' = x
Has(i) == \E j \in 1..2 : j = i
Twice(v) == v /\ v
Safe(i) == i # 1 /\ Twice(Twice(Twice(Twice(Twice(x = 0)))))
RECURSIVE Walk(_)
Walk(k) == IF k = 0 THEN TRUE ELSE Safe(k) /\ Walk(k-1)
Check == ToString({x}) = "{0}" /\ Has(1) /\ Walk(4)
====`
	got := comparisonRun(t, testbinary.Candidate(t, "."), src, auditConfig, 1)
	if len(got.Trace.States) != 1 || got.Trace.States[0]["x"] != "0" {
		t.Fatal(got.Trace)
	}
}

// Force a large pure filter with no eligible helper calls. Repeat the
// same state input at a single site and check both output events.
func TestRenderingProductReuse(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	const src = `---- MODULE Audit ----
EXTENDS Integers, TLC
VARIABLE n
Init == n = 1
Next == n' = n
Check == \A k \in 1..2 :
    PrintT(ToString({p \in {2,1,1} \X {1} : CONDITION}))
====`
	for _, tc := range []struct{ name, cond, want string }{
		{"one", "p[1] = n", "{<<1, 1>>}"},
		{"both", "p[1] >= n", "{<<1, 1>>, <<2, 1>>}"},
		{"empty", "p[1] < n", "{}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cond := strings.Repeat(tc.cond+` /\ `, 32) + tc.cond
			got := comparisonRun(t, b, strings.Replace(src, "CONDITION", cond, 1), auditConfig, 0)
			want := `"` + tc.want + `"`
			if !slices.Equal(got.Values, []string{want, want}) {
				t.Fatal(got.Values)
			}
		})
	}
}
