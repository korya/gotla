package main

import (
	"slices"
	"strconv"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

// Pinned TLC 2.19 values from the tuple comparison follow-up. Even unused
// definitions affect the order in which TLC interns string literals.
func TestTupleRankDiscovery(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		definition, order string
		exit              int
	}{
		{`{"aa": i \in {"ab"}}`, `{"ab", "aa", "ba"}`, 1},
		{`{"ab": i \in {"aa"}}`, `{"aa", "ab", "ba"}`, 0},
		{`{"ba": i \in {"aa"}}`, `{"aa", "ba", "ab"}`, 1},
		{`{"aa": i \in {"ba"}}`, `{"ba", "aa", "ab"}`, 0},
		{`{"aa": i \in {"ba" : j \in {"ab"}}}`, `{"ab", "ba", "aa"}`, 0},
		{`{{"aa": j \in {"ba"}}: i \in {"ab"}}`, `{"ab", "ba", "aa"}`, 0},
		{`{"ba": i \in {"aa"},j \in {"ab"}}`, `{"aa", "ab", "ba"}`, 0},
		{"WF_", `{"WF_", "ab", "aa"}`, 1},
		{"SF_", `{"SF_", "ab", "aa"}`, 1},
	} {
		t.Run(tc.definition, func(t *testing.T) {
			def, set, test := "C == "+tc.definition, `{"ab","ba","aa"}`, `x \in s`
			if tc.definition == "WF_" || tc.definition == "SF_" {
				def, set, test = "", `{"ab","aa","`+tc.definition+`"}`, `x \notin s`
			}
			for _, print := range []string{"", `PrintT(ToString(s)) /\ `} {
				got := comparisonRun(t, b, auditHeader+"VARIABLES x,s\n"+def+`
Init == x = <<"a","b">> /\ s = `+set+`
Next == x'=x /\ s'=s
Check == `+print+"("+test+")\n====", auditConfig, tc.exit)
				var want []string
				if print != "" {
					want = []string{strconv.Quote(tc.order)}
				}
				if !slices.Equal(got.Values, want) || tc.exit == 1 && (len(got.Trace.States) != 1 || got.Trace.Steps[0].Action != "Init" || got.Trace.States[0]["x"] != `<<"a", "b">>`) {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestTupleProductFactors(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	check := func(t *testing.T, x, test string, exit int, events ...string) {
		got := comparisonRun(t, b, auditHeader+`VARIABLE x
Id(s) == s
P == {"a"} \X {"b"}
Q == {"b"} \X {"c"}
Init == x = "`+x+`"
Next == x'=x
Check == `+test+"\n====", auditConfig, exit)
		if !slices.Equal(got.Values, events) || exit == 1 && (len(got.Trace.States) != 1 || got.Trace.States[0]["x"] != strconv.Quote(x)) {
			t.Fatal(got)
		}
	}
	for _, tc := range []struct {
		name, x, factor string
		exit            int
		events          []string
	}{
		{"choice", "ab", `{IF (CHOOSE k \in {"zz","aa"} : TRUE)="aa" THEN "b" ELSE "c"}`, 1, nil},
		{"reverse", "ab", `{IF (CHOOSE k \in {"aa","zz"} : TRUE)="aa" THEN "b" ELSE "c"}`, 0, nil},
		{"image", "ab", `{IF k="zz" THEN <<"b">> ELSE <<1>> : k \in {"zz","aa"}}`, 0, nil},
		{"events", "ab", `{IF PrintT(k) THEN "b" ELSE "z" : k \in {"zz","aa"}}`, 0, []string{`"zz"`, `"aa"`}},
		{"nested", "ab", `({"b"} \X {IF PrintT(9) THEN "b" ELSE "z"})`, 1, []string{"9"}},
		{"named", "ab", "Q", 1, nil},
		{"fault", "a", `SUBSET (1 \div 0)`, 3, nil},
		{"fault reached", "ab", `SUBSET (1 \div 0)`, 3, nil},
	} {
		t.Run(tc.name, func(t *testing.T) { check(t, tc.x, `x \in ({"a"} \X `+tc.factor+")", tc.exit, tc.events...) })
	}
	for _, factor := range []string{"1", "SUBSET 1", `[{"a"} -> 1]`, `[foo : 1]`, `Id(1)`, `IF x="xx" THEN {} ELSE 1`} {
		t.Run(factor, func(t *testing.T) {
			test := `x \in ({"a"} \X ` + factor + ")"
			check(t, "a", test, 1)
			check(t, "zb", test, 1)
			check(t, "ab", test, 3)
		})
	}
	for _, rhs := range []string{"P", "Id(P)", `Id({"a"} \X {"b"})`, `(IF x="ab" THEN P ELSE {})`} {
		for _, op := range []string{`x \in `, `{x} \subseteq `, `{x} \in SUBSET `} {
			t.Run(op+rhs, func(t *testing.T) { check(t, "ab", op+rhs, 0) })
		}
	}
	check(t, "ab", `x \in Id({"a"} \X {IF PrintT(9) THEN "b" ELSE "z"})`, 0, "9")
	for _, domain := range []string{`{"zz","+"}`, `{"+","zz"}`} {
		test := `x \in ({"a"} \X {IF (CHOOSE k \in ` + domain + ` : TRUE)="zz" THEN "b" ELSE "c"})`
		check(t, "ab", test, 2)
		check(t, "ab", test+` /\ PrintT(1+1) /\ PrintT(ToString(`+domain+`))`, 2)
	}
	comparisonRun(t, b, auditHeader+`VARIABLE x
CONSTANT S
Sym == Permutations(S)
Init == x = "ab"
Next == x'=x
Check == x \in ({"a"} \X {"b"}) /\ (\A s \in {"zz","aa"}: TRUE)
====`, auditConfig+"CONSTANT S = {v1,v2}\nSYMMETRY Sym\n", 0)
}

func TestTupleProducerOrder(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	// A configured value prevents proof of literal order. A pure image
	// used for cardinality still produces the same set in either order.
	for _, tc := range []struct {
		name, test string
		exit       int
	}{
		{"materialized", `Cardinality({k : k \in {"zz","aa"}}) = 2`, 0},
		{"effect", `Cardinality({IF PrintT(k) THEN k ELSE "z" : k \in {"zz","aa"}}) = 2`, 2},
		{"choice", `(CHOOSE k \in {"zz","aa"} : TRUE) = "zz"`, 2},
		{"fresh probe", `x \in {IF k="zz" THEN <<"a","b">> ELSE <<1,2>> : k \in {"zz","aa"}}`, 2},
		{"stored probe", `<<"a","b">> \in s`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := comparisonRun(t, b, auditHeader+`VARIABLES x,s
CONSTANT C
Init == x="ab" /\ s={"ab","ba","aa"}
Next == x'=x /\ s'=s
Check == x \in ({"a"} \X {"b"}) /\ (`+tc.test+")\n====", auditConfig+"CONSTANT C = 1\n", tc.exit)
			if len(got.Values) > 0 {
				t.Fatal(got.Values)
			}
		})
	}
}

func TestTupleProductDispatch(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		name, test string
		exit       int
		events     []string
	}{
		{"named conditional", `x \in A`, 2, nil},
		{"forwarded conditional", `x \in Id(A)`, 2, nil},
		{"chosen conditional", `x \in (IF x="ab" THEN A ELSE {})`, 2, nil},
		{"nested forwarding", `x \in Id(Id(P))`, 0, nil},
		{"equal mixed pair", `{x,<<"a","b">>} \subseteq P`, 0, nil},
		{"guard", `x \in (IF PrintT(5) THEN Id(P) ELSE 1 \div 0)`, 0, []string{"5"}},
		{"nonproduct", `x \in (IF PrintT(5) THEN {"ab"} ELSE P)`, 0, []string{"5"}},
		{"two probes", `{x,"aa"} \subseteq (IF PrintT(1) THEN ({"a"} \X {IF PrintT(2) THEN "a" ELSE "b","b"}) ELSE {})`, 0, []string{"1", "2"}},
		{"mixed", `{x,<<"b">>} \subseteq P`, 2, nil},
		{"mixed reverse", `{<<"b">>,x} \subseteq P`, 2, nil},
		{"nested text", `x \in ({"a"} \X {IF (CHOOSE k \in {<<"zz">>,<<"aa">>} : TRUE) = <<"aa">> THEN "b" ELSE "c"})`, 2, nil},
		{"nested effect", `x \in ({"z"} \X Id({"b"} \X {IF PrintT(7) THEN "a" ELSE "b"}))`, 1, []string{"7"}},
		{"deferred space", `x \in ({"z"} \X [foo : SUBSET 1])`, 1, nil},
		{"deferred fault", `x \in ({"z"} \X [foo : SUBSET (1 \div 0)])`, 3, nil},
		{"large nested product", `x \in ({"a"} \X ((1..10000) \X (1..10000)))`, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := comparisonRun(t, b, auditHeader+`VARIABLE x
Id(y) == y
A == IF TRUE THEN {<<"a","b">>} ELSE {}
P == {"a"} \X {"b"}
Init == x="ab"
Next == x'=x
Check == `+tc.test+"\n====", auditConfig, tc.exit)
			if !slices.Equal(got.Values, tc.events) {
				t.Fatal(got.Values)
			}
		})
	}
}

func TestTupleStoredSetPaths(t *testing.T) {
	b := testbinary.Candidate(t, ".")
	for _, tc := range []struct {
		name, test, suffix string
		exit               int
	}{
		{"negated", `x \notin s`, "", 1},
		{"subset", `{x} \subseteq s`, "", 0},
		{"power", `{x} \in SUBSET s`, "", 0},
		{"intersection", `x \in (s \cap s)`, "", 0},
		{"difference", `x \in (s \ {})`, "", 0},
		{"prebound", "TRUE", ` /\ x' \in s`, 0},
		{"duplicate", `x \in s`, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			extra := ""
			if tc.name == "duplicate" {
				extra = `,"ab"`
			}
			comparisonRun(t, b, auditHeader+`VARIABLES x,s
Init == x = <<"a","b">> /\ s = {"ab","ba","aa"`+extra+`}
Next == x'=x /\ s'=s`+tc.suffix+"\nCheck == "+tc.test+"\n====", auditConfig, tc.exit)
		})
	}

	// ALIAS is display-only. Uncertain order must never hide or change
	// the underlying violation, including in an independently lowered alias.
	for _, middle := range []string{"ba", "+"} {
		got := comparisonRun(t, b, auditHeader+`VARIABLES x,s
Init == x = <<"a","b">> /\ s = {"ab","`+middle+`","aa"}
Next == x'=x /\ s'=s
Check == x # x
Display == [v |-> x \in s]
====`, auditConfig+"ALIAS Display\n", 1)
		if len(got.Trace.Aliases) != 1 {
			t.Fatal(got.Trace)
		}
		row := got.Trace.Aliases[0]
		if middle == "ba" && row["v"] != "TRUE" || middle == "+" && (row["_ALIASEvalError"] == "" || row["x"] != got.Trace.States[0]["x"]) {
			t.Fatal(row)
		}
	}
}
