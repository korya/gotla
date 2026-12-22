package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/optimize"
	"github.com/korya/gotla/internal/program"
)

// check also compares the CLI output byte for byte with both evaluator modes.
func testConstantCalls(t *testing.T,
	project func(*testing.T, string, string) *projectCLI,
	run func(*testing.T, *projectCLI, int, ...string) (string, string),
	check func(*testing.T, *projectCLI, int, ...string) observation,
) {
	const defs = `Nodes == 0..2
T == [i \in Nodes |-> (i+1)%3]
F(k) == {j \in Nodes : T[k]=j}
One(k) == CHOOSE j \in F(k) : TRUE
Skip(a) == TRUE
`
	t.Run("constant calls authoring", func(t *testing.T) {
		c := project(t, cycle, "")
		const name = "ConstantCalls.tla"
		c.run(0, "validate", c.path(name))
		code := compileModel(t, c.path(name), c.path("ConstantCalls.cfg"))
		plan, err := optimize.Analyze(t.Context(), code)
		if err != nil {
			t.Fatal(err)
		}
		indexed, nested := false, false
		for _, call := range code.Calls {
			if plan.Program.Code[call.Site].Op != program.CachedCall {
				continue
			}
			for _, op := range code.Code[call.Start:call.Site] {
				indexed = indexed || op.Op == program.IndexCall
			}
			if call.Definition != 0 && len(call.Args) == 1 && plan.Program.Code[call.Args[0]].Op == program.CachedCall {
				nested = true
			}
		}
		if !indexed || !nested {
			t.Fatalf("indexed=%v nested=%v", indexed, nested)
		}
		format, unchanged := formatHelpers(t, c)
		before := c.snapshot()[name]
		after := format(0, "", name)
		unchanged(name, before)
		for _, src := range []string{before, after} {
			c.write(name, src)
			if got := c.run(0, "check", c.path(name)); got.Count != 3 || !got.Exhaustive {
				t.Fatal(got)
			}
		}
	})
	for _, tc := range []struct{ name, extra, expr string }{
		{"nested", "", `One(One(x))=(x+2)%3`},
		{"membership", "", `One(x) \in F(x)`},
		{"predicate", `IsTwo(k) == \E j \in F(k) : j=2`, `IsTwo(x)=(x=1)`},
		{"unused invalid", "", `Skip(One(3))`},
		{"unused effect", "", `Skip(F(IF PrintT(x) THEN x ELSE 0))`},
		{"changing key", "", `F((x+1)%3)={(x+2)%3}`},
		{"state body", `D == [i \in Nodes |-> (i+x)%3]
At(k) == {j \in Nodes : D[k]=j}`, `At(0)={x}`},
		{"state domain", `D == [i \in 0..x |-> i]
At(k) == {j \in Nodes : D[k]=j}`, `At(x)={x}`},
		{"local capture", "", `LET G(k) == {i \in F(k) : i=x} IN G(0)=(IF x=1 THEN {1} ELSE {})`},
		{"higher order", `Apply(Op(_), k) == Op(k)`, `Apply(One,x)=(x+1)%3`},
		{"recursive lookup", `RECURSIVE Walk(_)
Walk(k) == IF k=2 THEN 2 ELSE Walk(T[k])`, `Walk(x)=2`},
		{"enabled", `Step == x'=One(x)`, `ENABLED Step`},
		{"filter", "", `{i \in F(x) : i#x}=F(x)`},
		{"multiple groups", `Pair == [i \in Nodes, j \in Nodes |-> i+j]
Row(k) == {Pair[k,j] : j \in Nodes}`, `Row(x)=x..(x+2)`},
	} {
		t.Run("constant calls "+tc.name, func(t *testing.T) {
			c := project(t, cycle+defs+tc.extra+"\nOK == "+tc.expr, "INVARIANT OK")
			if r := check(t, c, 0); r.Count != 3 || len(r.Values) != 0 {
				t.Fatal(r)
			}
			out, diag := run(t, c, 0)
			if !strings.Contains(out, "3 distinct states") || diag != "" {
				t.Fatal(out, diag)
			}
		})
	}
	// Function domains resolve in the outer scope. Earlier groups do
	// not bind a variable for later domains, and redeclaration is illegal.
	for _, tc := range []struct{ name, outer, diagnostic string }{
		{"sibling domain", "", "unknown operator i"},
		{"shadowed domain", "i == 4\n", "conflicting declaration of i"},
	} {
		t.Run("constant calls "+tc.name, func(t *testing.T) {
			c := project(t, cycle+tc.outer+`Pair == [i \in 0..2, j \in {i} |-> i+j]
OK == Pair[x,x]=x+x`, "INVARIANT OK")
			for _, command := range []string{"validate", "check"} {
				if r := c.run(3, command, c.path("Probe.tla")); r.Kind != "semantic-error" || !strings.Contains(r.Message, tc.diagnostic) {
					t.Fatal(r)
				}
			}
		})
	}
	t.Run("constant calls instances", func(t *testing.T) {
		c := project(t, cycle+`A == INSTANCE Lookup WITH y <- x
B == INSTANCE Lookup WITH y <- (x+1)%3
OK == A!Pick(0)={x} /\ B!Pick(0)={(x+1)%3}`, "INVARIANT OK")
		c.write("Lookup.tla", `---- MODULE Lookup ----
EXTENDS Naturals
VARIABLE y
Table == [i \in 0..2 |-> (i+y)%3]
Pick(k) == {j \in 0..2 : Table[k]=j}
====
`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("constant calls depth", func(t *testing.T) {
		c := project(t, cycle+defs+`RECURSIVE R(_)
R(n) == IF n=0 THEN One(0) ELSE R(n-1)
OK == R(1)=1 /\ R(257)=1`, "INVARIANT OK")
		if got := check(t, c, 2); got.Cause != "unsupported:recursion depth" || got.Line == 0 {
			t.Fatal(got)
		}
	})
	t.Run("constant calls output limit", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=0
Next == x'=x+1
`+defs+`Log == PrintT(IF One(x%3) < 3 THEN "`+strings.Repeat("a", 2048)+`" ELSE "")`, "INVARIANT Log")
		if got := check(t, c, 2); got.Cause != "output-limit" || len(got.Values) == 0 || got.Trace != nil {
			t.Fatal(got.Result)
		}
	})
	t.Run("constant calls ordered effects", func(t *testing.T) {
		c := project(t, cycle+defs+`Log(k) == IF PrintT(k) THEN k ELSE 0
OK == F(Log(x))=F(Log(x))`, "INVARIANT OK")
		if got := check(t, c, 0); !slices.Equal(got.Values, []string{"0", "0", "1", "1", "2", "2"}) {
			t.Fatal(got.Values)
		}
	})
	t.Run("constant calls limit", func(t *testing.T) {
		c := project(t, cycle+defs+`OK == F(x) # {}`, "INVARIANT OK")
		if r := check(t, c, 2, "--max-states", "2"); r.Cause != "state-limit" || r.Trace != nil {
			t.Fatal(r)
		}
	})
	t.Run("constant calls demanded invalid key", func(t *testing.T) {
		c := project(t, cycle+defs+`OK == IF x=0 THEN F(1)={2} ELSE F(3)={}`, "INVARIANT OK")
		if r := check(t, c, 3); r.Line != 8 || !strings.Contains(r.Message, "key outside function domain") {
			t.Fatal(r)
		}
	})
	for _, tc := range []struct{ name, body, cfg, prop, last string }{
		{"violation", `OK == One(x)#0`, "INVARIANT OK", "OK", "2"},
		{"known edge", `OK == [][One(x')#1]_x`, "PROPERTY OK", "OK", "0"},
		{"deadlock", "", "", "deadlock", "2"},
		{"fair loop", `Spec == Init /\ [][Next]_x /\ WF_x(Next)
OK == <>(One(x)=4)`, "SPECIFICATION Spec\nPROPERTY OK", "OK", ""},
	} {
		t.Run("constant calls "+tc.name, func(t *testing.T) {
			src := cycle + defs + tc.body
			if tc.name == "deadlock" {
				src = strings.Replace(defs+cycle, "Next == ", "Next == One(x)#0 /\\ ", 1)
			}
			c := project(t, src, tc.cfg)
			if tc.name == "fair loop" {
				c.write("Probe.cfg", tc.cfg+"\n")
			}
			r := check(t, c, 1)
			if r.Property != tc.prop || r.Trace == nil {
				t.Fatal(r)
			}
			if tc.last == "" {
				if r.Trace.Loop == 0 {
					t.Fatal(r.Trace)
				}
			} else if states := r.Trace.States; len(states) == 0 || states[len(states)-1]["x"] != tc.last {
				t.Fatal(r.Trace)
			}
		})
	}
}
