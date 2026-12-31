package main

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/testbinary"
)

const sortDefs = `Before(a,b) == a < b
Via(items,Less(_,_)) == SortSeq(items,Less)
Forward(items,Less(_,_)) == Via(items,Less)
`

// The expected tuples and callback events come from TLC 2.19. Check the
// executable and both workers, including the exact order of effects.
func TestSortSeq(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		name, expr, want string
	}{
		{"empty", `SortSeq(<<>>,LAMBDA a,b:1 \div 0 = 0)`, `<<>>`},
		{"singleton", `SortSeq(<<1>>,LAMBDA a,b:a+b)`, `<<1>>`},
		{"sorted", `SortSeq(<<1,2,3>>,Before)`, `<<1, 2, 3>>`},
		{"descending", `SortSeq(<<2,1,3,2>>,>)`, `<<3, 2, 2, 1>>`},
		{"strict ties", `SortSeq(<<<<1,3>>,<<0,4>>,<<1,2>>>>,LAMBDA a,b:a[1]<b[1])`, `<<<<0, 4>>, <<1, 3>>, <<1, 2>>>>`},
		{"non-strict ties", `SortSeq(<<<<1,3>>,<<0,4>>,<<1,2>>>>,LAMBDA a,b:a[1]<=b[1])`, `<<<<0, 4>>, <<1, 2>>, <<1, 3>>>>`},
		{"always true", `SortSeq(<<1,2,3>>,LAMBDA a,b:TRUE)`, `<<3, 2, 1>>`},
		{"always false", `SortSeq(<<1,2,3>>,LAMBDA a,b:FALSE)`, `<<1, 2, 3>>`},
		{"function", `SortSeq([i \in 1..3 |-> 4-i],<)`, `<<1, 2, 3>>`},
		{"changing key", `[k \in 1..3 |-> SortSeq(<<3,1,2>>,LAMBDA a,b:a=k /\ b#k)]`, `<<<<1, 3, 2>>, <<2, 3, 1>>, <<3, 1, 2>>>>`},
		{"records", `SortSeq(<<[n |-> 2],[n |-> 1]>>,LAMBDA a,b:a.n<b.n)`, `<<[n |-> 1], [n |-> 2]>>`},
		{"empty string", `SortSeq("",Before)`, `<<>>`},
		{"characters", `SortSeq("aba",LAMBDA a,b:a="b" /\ b="a")`, `<<"b", "a", "a">>`},
		{"text comparison", `SortSeq("ba",LAMBDA a,b:TRUE)="ab"`, `TRUE`},
		{"singleton comparison", `SortSeq([i \in 1..1 |-> "a"],LAMBDA a,b:TRUE)="a"`, `TRUE`},
		{"function comparison", `SortSeq([i \in 1..2 |-> IF i=1 THEN "b" ELSE "a"],LAMBDA a,b:TRUE)="ab"`, `TRUE`},
		{"forwarded lambda", `Forward(<<2,1,3>>,LAMBDA a,b:a>b)`, `<<3, 2, 1>>`},
		{"forwarded operator", `Forward(<<3,1,2>>,Before)`, `<<1, 2, 3>>`},
		{"forwarded builtin", `Forward(<<3,1,2>>,<=)`, `<<1, 2, 3>>`},
		{"local operator", `LET LT(a,b) == a>b IN SortSeq(<<1,3,2>>,LT)`, `<<3, 2, 1>>`},
		{"nested", `SortSeq(<<2,3,1>>,LAMBDA a,b:Head(SortSeq(<<a,b>>,Before))=a)`, `<<1, 2, 3>>`},
		{"filtered", `SortSeq(SelectSeq(<<2,0,1>>,LAMBDA n:n#0),Before)`, `<<1, 2>>`},
		{"effects", `SortSeq(<<3,2,1>>,LAMBDA a,b:PrintT(<<a,b>>) /\ a<b)`, `<<2, 3>>;<<1, 3>>;<<1, 2>>;<<1, 2, 3>>`},
		{"duplicate events", `SortSeq(<<1,1,1>>,LAMBDA a,b:PrintT(<<a,b>>) /\ a<=b)`, `<<1, 1>>;<<1, 1>>;<<1, 1>>;<<1, 1, 1>>`},
		{"skipped error", `SortSeq(<<1,3,2>>,LAMBDA a,b:PrintT(<<a,b>>) /\ IF a=2 /\ b=1 THEN 1 \div 0 = 1 ELSE FALSE)`, `<<3, 1>>;<<2, 3>>;<<1, 3, 2>>`},
		{"stop after false", `SortSeq(<<1,3,2>>,LAMBDA a,b:PrintT(<<a,b>>) /\ a<b)`, `<<3, 1>>;<<2, 3>>;<<2, 1>>;<<1, 2, 3>>`},
		{"input once", `SortSeq(IF PrintT(7) THEN <<2,1>> ELSE <<>>,Before)`, `7;<<1, 2>>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := auditHeader + "VARIABLE x\n" + sortDefs + "Init == x=0\nNext == x'=x\nCheck == PrintT(" + tc.expr + ")\n===="
			got := comparisonRun(t, b, src, auditConfig, 0)
			if got.Outcome != "pass" || got.Count != 1 || !slices.Equal(got.Values, strings.Split(tc.want, ";")) {
				t.Fatal(got)
			}
		})
	}
	t.Run("recursive comparator", func(t *testing.T) {
		const src = auditHeader + `VARIABLE x
RECURSIVE Lt(_,_)
Lt(a,b) == IF a=0 THEN b>0 ELSE IF b=0 THEN FALSE ELSE Lt(a-1,b-1)
Init == x=0
Next == x'=x
Check == PrintT(SortSeq(<<3,1,2>>,Lt))
====`
		got := comparisonRun(t, b, src, auditConfig, 0)
		if got.Count != 1 || !slices.Equal(got.Values, []string{"<<1, 2, 3>>"}) {
			t.Fatal(got)
		}
	})
}

func TestSortSeqFailures(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	for _, expr := range []string{
		`SortSeq(42,Before)`, `SortSeq({1,2},Before)`, `SortSeq([i \in {1,3} |-> i],Before)`,
		`SortSeq(<<>>,LAMBDA a,b:1)`, `SortSeq(<<1>>,LAMBDA a,b:(1))`, `SortSeq(<<1>>,LAMBDA a,b:"s")`,
		`SortSeq(<<1,2>>,LAMBDA a,b:a)`, `SortSeq(<<1,2>>, +)`,
		`SortSeq(<<1,2>>,LAMBDA a,b: a \div (b-1)=0)`, `SortSeq(<<1,"a">>,Before)`,
	} {
		t.Run(expr, func(t *testing.T) {
			src := auditHeader + "VARIABLE x\n" + sortDefs + "Init == x=0\nNext == x'=x\nCheck == PrintT(" + expr + ")\n===="
			got := comparisonRun(t, b, src, auditConfig, 3)
			if got.Kind != "evaluation" || got.File != "Audit.tla" || got.Line == 0 || got.Column == 0 ||
				!slices.Contains(got.Pending, "Check") || got.Trace != nil || len(got.Values) != 0 {
				t.Fatal(got)
			}
		})
	}
	const prefix = auditHeader + "VARIABLE x\nInit == x=0\nNext == x'=x\nCheck == PrintT("
	t.Run("events before error", func(t *testing.T) {
		const src = prefix + `SortSeq(<<3,2,1>>,LAMBDA a,b:PrintT(<<a,b>>) /\ 1 \div (a-1)=1))
====`
		got := comparisonRun(t, b, src, auditConfig, 3)
		if got.Kind != "evaluation" || got.File != "Audit.tla" || got.Line != 6 || got.Column != 67 ||
			!slices.Contains(got.Pending, "Check") || got.Trace != nil ||
			!slices.Equal(got.Values, []string{"<<2, 3>>", "<<1, 3>>"}) {
			t.Fatal(got)
		}
	})
	t.Run("non-character comparison", func(t *testing.T) {
		const src = prefix + `SortSeq(<<1>>,LAMBDA a,b:TRUE)="a")
====`
		got := comparisonRun(t, b, src, auditConfig, 2)
		if got.Cause != "unsupported:non-character tuple element" || got.File != "Audit.tla" ||
			got.Line != 6 || got.Column != 47 || !slices.Contains(got.Pending, "Check") || len(got.Values) != 0 {
			t.Fatal(got)
		}
	})
}

// A descending input forces 780 calls that allocate temporary tuples.
// Recycling those tuples must preserve the outer sort and the original input.
func TestSortSeqScratch(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	const src = auditHeader + "VARIABLE x\n" + sortDefs + `Init == x=[i \in 1..40 |-> 41-i]
Next == x'=x
Ordered == SortSeq(x,LAMBDA a,b:Head(SortSeq(<<a,b>>,Before))=a)
Check == /\ Ordered = [i \in 1..40 |-> i]
         /\ x = [i \in 1..40 |-> 41-i]
         /\ IF FALSE THEN SortSeq(<<>>,LAMBDA a,b:1) = <<>> ELSE TRUE
====`
	if got := comparisonRun(t, b, src, auditConfig, 0); got.Count != 1 {
		t.Fatal(got)
	}
}

func TestSortSeqConfiguration(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	const src = auditHeader + `VARIABLE x
CONSTANT Cmp(_,_)
Before(a,b) == a<b
Init == x=0
Next == x'=x
Check == PrintT(SortSeq(<<2,1>>,Cmp))
====`
	got := comparisonRun(t, b, src, auditConfig+"CONSTANT Cmp <- Before\n", 0)
	if !slices.Equal(got.Values, []string{"<<1, 2>>"}) {
		t.Fatal(got)
	}
}

func TestSortSeqState(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	const src = auditHeader + `VARIABLES q,flag
` + sortDefs + `Init == q = <<3,1,2>> /\ flag=TRUE
Next == /\ q'=Forward(q,LAMBDA a,b: IF flag THEN a<b ELSE a>b)
        /\ flag'=~flag
Check == q[1] # 1
Display == [ordered |-> SortSeq(q,Before)]
====`
	got := comparisonRun(t, b, src, auditConfig+"ALIAS Display\n", 1)
	tr := got.Trace
	wantSteps := []result.Step{
		{Action: "Init", File: "Audit.tla", Line: 7, Column: 23},
		{Action: "Next", File: "Audit.tla", Line: 8, Column: 9},
	}
	if len(tr.States) != 2 || !slices.Equal(tr.Steps, wantSteps) {
		t.Fatal(tr)
	}
	if !maps.Equal(tr.States[0], map[string]string{"q": "<<3, 1, 2>>", "flag": "TRUE"}) ||
		!maps.Equal(tr.States[1], map[string]string{"q": "<<1, 2, 3>>", "flag": "FALSE"}) {
		t.Fatal(tr.States)
	}
	if len(tr.Aliases) != 2 || tr.Aliases[0]["ordered"] != "<<1, 2, 3>>" || tr.Aliases[1]["ordered"] != "<<1, 2, 3>>" {
		t.Fatal(tr)
	}

	const captured = auditHeader + cycle + sortDefs + `Check == /\ \A k \in {1,2}: Head(Forward(<<2,1>>,LAMBDA a,b:a=k /\ b#k)) = k
         /\ Head(SortSeq(<<1,2>>,LAMBDA a,b: IF x=1 THEN a>b ELSE a<b)) = IF x=1 THEN 2 ELSE 1
Safe == [][Head(SortSeq(<<1,2>>,LAMBDA a,b: IF x'=1 THEN a>b ELSE a<b)) = (IF x'=1 THEN 2 ELSE 1)]_x
====`
	if r := comparisonRun(t, b, captured, auditConfig+"PROPERTY Safe\n", 0); r.Count != 3 {
		t.Fatal(r)
	}
}

func testSortSeqChecks(t *testing.T,
	project func(*testing.T, string, string) *projectCLI,
	check func(*testing.T, *projectCLI, int, ...string) observation,
) {
	t.Run("sort return edge", func(t *testing.T) {
		c := project(t, cycle+`NoWrap == [][Head(SortSeq(<<x,x'>>,<))=x]_x`, "PROPERTY NoWrap")
		got := check(t, c, 1)
		tr := got.Trace
		if got.Kind != "action" || got.Property != "NoWrap" || tr == nil || len(tr.States) != 4 || len(tr.Steps) != 4 {
			t.Fatal(got)
		}
		for j, want := range []string{"0", "1", "2", "0"} {
			action := "Next"
			if j == 0 {
				action = "Init"
			}
			step := tr.Steps[j]
			if tr.States[j]["x"] != want || step.Action != action || step.File != "Probe.tla" || step.Line == 0 || step.Column == 0 {
				t.Fatal(tr)
			}
		}
	})
	t.Run("sort output limit", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=0
Next == x'=x
Check == Len(SortSeq([i \in 1..1000 |-> i],LAMBDA a,b:PrintT(<<a,b,a,b>>)))=1000`, "INVARIANT Check")
		got := check(t, c, 2)
		if got.Cause != "output-limit" || got.Trace != nil || !slices.Contains(got.Pending, "Check") {
			t.Fatal(got.Cause, got.Pending, got.Trace)
		}
		// PrintT always returns TRUE. Each new item passes all its
		// predecessors from oldest to newest. Check the entire prefix.
		size, count := 2, 0 // JSON array brackets
		for a := 2; a <= 1000; a++ {
			for b := 1; b < a; b++ {
				pair := strconv.Itoa(a) + ", " + strconv.Itoa(b)
				want := "<<" + pair + ", " + pair + ">>"
				size += len(want) + 2 // JSON quotes
				if count > 0 {
					size++ // comma
				}
				if size > 8<<20 {
					if len(got.Values) != count {
						t.Fatalf("got %d events, want %d", len(got.Values), count)
					}
					return
				}
				if count >= len(got.Values) || got.Values[count] != want {
					t.Fatalf("expected event %d to be %s", count, want)
				}
				count++
			}
		}
		t.Fatal("fixture did not reach the output limit")
	})
}

func testSortAuthoring(t *testing.T, p *projectCLI) {
	const src = auditHeader + "VARIABLE x\n" + sortDefs + `Init==x=0
Next==x'=x
Check==/\ SortSeq(<<3,1,2>>,LAMBDA a,b:a<b)=Forward(<<2,3,1>>,Before)
       /\ SortSeq(<<3,2,1>>, <) = <<1,2,3>>
====`
	p.write("Audit.tla", src)
	p.write("Audit.cfg", auditConfig)
	path := p.path("Audit.tla")
	check := func() {
		p.run(0, "validate", path)
		if got := p.run(0, "check", path); !got.Exhaustive || got.Count != 1 {
			t.Fatal(got)
		}
	}
	check()
	format, assertFile := formatHelpers(t, p)
	format(0, "", "Audit.tla", "--write")
	format(0, "", "Audit.tla", "--check")
	check()
	assertFile("Audit.cfg", auditConfig)
}
