package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/eval"
	"github.com/korya/gotla/internal/optimize"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/temporal"
	"github.com/korya/gotla/internal/testbinary"
	"github.com/korya/gotla/internal/value"
)

// Exercise real projects through the binary. Run all compilable requests
// through both workers as well, including the same limits and model events.
func TestTemporalScenarios(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const base = `VARIABLE x
Init == x = FALSE
Next == x' = TRUE
Spec == Init /\ [][Next]_x
A == ~x /\ x' = TRUE
Fair == Spec /\ WF_x(A)
Limit == ~x
Future == <>x
`
	// Repeated values of x share a label cache across distinct y values.
	const shared = `VARIABLE x, y
Init == x = 0 /\ y \in 0..127
Next == x' = 1-x /\ UNCHANGED y
A(i) == x # i /\ x' = i /\ UNCHANGED y
Spec == Init /\ [][Next]_<<x,y>> /\ (\A i \in 0..1 : SF_<<x,y>>(A(i)))
Live == []<>(x=1)
Missing == []<>(x=2)
`
	const bare = "SPECIFICATION Spec\nPROPERTY "
	const fair = "SPECIFICATION Fair\nPROPERTY "
	const frozen = `VARIABLE x
Init == x=0
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
`
	const toggle = `VARIABLE x
Init == x = FALSE
Next == x' = ~x
Spec == Init /\ [][Next]_x
Fair == Spec /\ WF_x(Next)
`
	// The last branch crosses multiple graph blocks. Only it can
	// violate the second property without violating fairness.
	const fanout = `VARIABLE x
Init == x=0
Next == (x=0 /\ x' \in 1..4097) \/ (x#0 /\ UNCHANGED x)
Spec == Init /\ [][Next]_x /\ WF_x(Next)
Progress == <>(x#0)
Below == <>(x#0 /\ x<4097)
`
	const escape = `VARIABLE x
Init == x = 0
Exit == x=0 /\ x'=2
Next == (x<2 /\ x'=1-x) \/ Exit \/ (x=2 /\ UNCHANGED x)
Spec == Init /\ [][Next]_x /\ WF_x(Next)
Weak == Spec /\ WF_x(Exit)
Strong == Spec /\ SF_x(Exit)
P == <>[](x#1)
`
	const nodes = `CONSTANT Proc
VARIABLE x
Sym == Permutations(Proc)
`
	const finish = nodes + `Init == x = Proc
Step(i) == i \in x /\ x' = x \ {i}
Next == (\E i \in Proc: Step(i)) \/ (x={} /\ UNCHANGED x)
Spec == Init /\ [][Next]_x
Fair == Spec /\ \A i \in Proc: WF_x(Step(i))
P == <>(x={})
`
	const rotate = nodes + `Init == x \in Proc
Next == x' \in Proc \ {x}
Spec == Init /\ [][Next]_x /\ WF_x(Next)
P == \A i \in Proc: <>(x=i)
`
	const two = "CONSTANT Proc = {a,b}\nSYMMETRY Sym\n"
	const three = "CONSTANT Proc = {a,b,c}\nSYMMETRY Sym\n"
	type scenario struct {
		name, src, cfg string
		code, count    int
		property       string
		path           string // x values, followed by the one-based loop index
	}
	cases := []scenario{
		{"mixed assignments still report invalid comparisons", `VARIABLE x
Init == x=0
Next == x'=1 \/ x'=TRUE
Spec == Init /\ [][Next]_x /\ WF_x(Next)
P == <>FALSE`, bare + "P", 3, 0, "incompatible equality operands", ""},
		{"full step even when constraint hides all changes", base + `P == WF_x(Next)`, bare + "P\nCONSTRAINT Limit", 1, 0, "P", "FALSE:1"},
		{"full step hidden by action constraint", base + `P == SF_x(Next)
Reject == ~x'`, bare + "P\nACTION_CONSTRAINT Reject", 1, 0, "P", "FALSE:1"},
		{"full step stutter first", `VARIABLE x
Init == x=0
Next == UNCHANGED x \/ x'=1
Spec == Init /\ [][Next]_x /\ SF_x(Next)
P == <>(x=1)`, bare + "P", 0, 2, "", ""},
		{"full step stutter only", frozen + `Fair == Spec /\ WF_x(Next)
P == <>(x=1)`, fair + "P", 1, 0, "P", "0:1"},
		{"fairness ignores changes outside subscript", `VARIABLES x,y
Init == x=0 /\ y=0
Next == UNCHANGED x /\ y'=1
Spec == Init /\ [][Next]_<<x,y>> /\ WF_x(Next)
P == <>(y=1)`, bare + "P", 1, 0, "P", "0:1"},
		{"shared labels fair progress", shared, bare + "Live", 0, 256, "", ""},
		{"shared labels fair cycle", shared, bare + "Missing", 1, 0, "Missing", "0 1:1"},
		{"wide fair choice", fanout, bare + "Progress", 0, 4098, "", ""},
		{"last fair branch", fanout, bare + "Below", 1, 0, "Below", "0 4097:2"},
		{"symmetric termination", finish, three + fair + "P", 0, 4, "", ""},
		{"concrete termination", finish, "CONSTANT Proc = {a,b,c}\n" + fair + "P", 0, 8, "", ""},
		{"symmetric strong fairness", finish + `S == Spec /\ \A i \in Proc: SF_x(Step(i))
Q == []<>(x={}) /\ <>[](x={})`, two + "SPECIFICATION S\nPROPERTY P Q", 0, 3, "", ""},
		{"symmetric unfair stutter", finish, two + bare + "P", 1, 0, "P", "{a, b} {b}:2"},
		{"symmetric alternation", rotate, two + bare + "P", 0, 2, "", ""},
		{"symmetric starvation", rotate, three + bare + "P", 1, 0, "P", "b c:1"},
		{"symmetric prefix suffices", finish + "Q == <>(x=Proc)", two + fair + "Q", 0, 4, "", ""},
		{"symmetric response", finish + "Q == TRUE ~> (x={})", two + fair + "Q", 0, 4, "", ""},
		{"symmetric output stays concrete", "ASSUME PrintT(42)\n" + finish, two + fair + "P", 0, 4, "", ""},
		{"symmetric sampling rejected", "ASSUME RandomElement({TRUE})\n" + finish, two + fair + "P", 2, 0, "RandomElement", ""},
		{"renamed goal fails", nodes + `CONSTANT First
Init == x \in Proc
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
P == <>(x=First)`, two + "CONSTANT First = a\n" + bare + "P", 1, 0, "P", "b:1"},
		{"renamed fairness disabled", finish + `CONSTANT First
S == Spec /\ WF_x(Step(First))`, two + "CONSTANT First = b\nSPECIFICATION S\nPROPERTY P", 1, 0, "P", "{a, b} {a}:2"},
		{"symmetric earlier orbit", nodes + `Init == x={}
Next == IF x={} THEN x' \in {{i}: i \in Proc} ELSE x'={}
Spec == Init /\ [][Next]_x /\ WF_x(Next)
P == <>(x#{})`, two + bare + "P", 0, 3, "", ""},
		{"suffix property remains unsupported", base + `P == <>[][FALSE]_x`, bare + "P", 2, 0, "temporal operand", ""},
		{"suffix on projection", toggle + `S == Fair /\ <>[][FALSE]_TRUE
P == <>[]x`, "SPECIFICATION S\nPROPERTY P", 1, 0, "P", "FALSE TRUE:1"},
		{"suffix permits transient changes", base + `S == Fair /\ <>[][FALSE]_x
P == <>[]~x`, "SPECIFICATION S\nPROPERTY P", 1, 0, "P", "FALSE TRUE:2"},
		{"suffix permits stuttering", base + `S == Spec /\ <>[][FALSE]_x`, "SPECIFICATION S\nPROPERTY Future", 1, 0, "Future", "FALSE:1"},
		{"suffix excludes unfair cycle", escape + `S == Spec /\ <>[][x'=2]_x`, "SPECIFICATION S\nPROPERTY P", 0, 3, "", ""},
		{"suffix allows fair counterexample", escape + `S == Spec /\ <>[][x'#2]_x`, "SPECIFICATION S\nPROPERTY P", 1, 0, "P", "0 1:1"},
		{"suffix quantified restrictions", escape + `S == Spec /\ (\A i \in {0,1}: <>[][x'#i]_x)`, "SPECIFICATION S\nPROPERTY P", 0, 3, "", ""},
		{"suffix empty quantifier", escape + `S == Spec /\ (\A i \in {}: <>[][FALSE]_x)`, "SPECIFICATION S\nPROPERTY P", 1, 0, "P", "0 1:1"},
		{"quantified mixed fairness", escape + `S == Spec /\ (\A i \in {0,1}: WF_x(Next) /\ SF_x(i=1 /\ Exit))`, "SPECIFICATION S\nPROPERTY P", 0, 3, "", ""},
		{"quantified weak remains weak", escape + `S == Spec /\ (\A i \in {0,1}: WF_x(i=0 /\ Exit) /\ SF_x(Next))`, "SPECIFICATION S\nPROPERTY P", 1, 0, "P", "0 1:1"},
		{"each quantified conjunct required", toggle + `S == Spec /\ (\A b \in BOOLEAN:
    /\ WF_x(b /\ ~x /\ Next)
    /\ WF_x(~b /\ x /\ Next))
P == []<>x /\ []<>~x`, "SPECIFICATION S\nPROPERTY P", 0, 2, "", ""},
		{"explicit fairness on stutter", frozen + `P == []<>(x=0) \/ []<><<Next>>_x`, bare + "P", 0, 1, "", ""},
		{"explicit fairness requires change", frozen + `P == []<><<Next>>_x \/ []<>(x=1)`, bare + "P", 1, 0, "P", "0:1"},
		{"explicit fairness needs second binding", base + `P == \A b \in BOOLEAN:
    \/ []<>(x=b)
    \/ []<><<A>>_x`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"explicit fairness recurring edge", toggle + `P == []<>FALSE \/ []<><<Next>>_x`, fair + "P", 0, 2, "", ""},
		{"explicit fairness malformed disjunct", toggle + `P == <>x \/ []<><<Next>>_x`, fair + "P", 2, 0, "temporal formula", ""},
		{"response on fair cycle", toggle + `P == \A b \in BOOLEAN: []((x=b) => (<>(x#b)))`, fair + "P", 0, 2, "", ""},
		{"response missing after initial state", base + `P == [](x => <>~x)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"response satisfied immediately", base + `P == [](x => <>x)`, bare + "P", 0, 2, "", ""},
		{"response with temporal target", base + `P == [](x => <>(<>x))`, fair + "P", 2, 0, "temporal operand", ""},
		{"qualified weak fairness", base + `R == INSTANCE Abstract WITH q <- x
S == Spec /\ WF_R!vars(R!Step)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"qualified strong fairness on stutter", base + `R == INSTANCE Abstract WITH q <- x
P == SF_R!vars(R!Step)`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"stabilizes after missed trigger", frozen + `P == []((x=1) => <>[](x=1))`, bare + "P", 0, 1, "", ""},
		{"stabilizes after transient delay", base + `P == [](~x => <>[]x)`, fair + "P", 0, 2, "", ""},
		{"trigger in prefix", base + `P == [](~x => <>[]~x)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"trigger on loop", toggle + `P == \A b \in BOOLEAN: []((x=b) => <>[](x=b))`, fair + "P", 1, 0, "P", "FALSE TRUE:1"},
		{"distinct temporal view", base + `V == <<x>>`, bare + "Future\nVIEW V", 1, 0, "Future", "FALSE:1"},
		{"computed temporal view", base + `V == [seen |-> ~x]`, fair + "Future\nVIEW V", 0, 2, "", ""},
		{"ambiguous temporal view", base + `V == <<x \/ ~x>>`, fair + "Future\nVIEW V", 2, 0, "VIEW merges", ""},
		{"enabled termination", base + `Done == x /\ UNCHANGED x
P == <>(ENABLED Done)`, fair + "P", 0, 2, "", ""},
		{"enabled termination without fairness", base + `P == <>(~ENABLED A)`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"enabled under fairness", base + `Go == ENABLED A /\ A
S == Spec /\ WF_x(Go)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"enabled action successor", base + `P == [][(ENABLED A)'=~x']_x`, bare + "P", 0, 2, "", ""},
		{"enabled action violation", base + `P == [][(ENABLED A)'=~x]_x`, bare + "P", 1, 0, "P", "FALSE TRUE:0"},
		{"enabled invariant violation", base + `OK == ENABLED A`, "SPECIFICATION Spec\nINVARIANT OK", 1, 0, "OK", "FALSE TRUE:0"},
		{"enabled temporal effect", base + `P == <>(ENABLED (x'=TRUE /\ PrintT(x')))`, bare + "P", 2, 0, "temporal effect", ""},
		{"stability after false prefix", base + `P == <>[]x`, fair + "P", 0, 2, "", ""},
		{"stability fails on stutter", base + `P == <>[]x`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"stability lost permanently", base + `P == <>[]~x`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"stability fails despite recurrence", toggle + `P == <>[]x`, fair + "P", 1, 0, "P", "FALSE TRUE:1"},
		{"stability false at loop end", toggle + `P == <>[]~x`, fair + "P", 1, 0, "P", "FALSE TRUE:1"},
		{"stability enabled predicate", base + `P == <>([](~ENABLED A))`, fair + "P", 0, 2, "", ""},
		{"stability on frozen state", frozen + `P == <>[](x=0)`, bare + "P", 0, 1, "", ""},
		{"stability one bad initial state", `VARIABLE x
Init == x \in BOOLEAN
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
P == <>[]x`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"stability weak fairness allows oscillation", escape, "SPECIFICATION Weak\nPROPERTY P", 1, 0, "P", "0 1:1"},
		{"stability strong fairness forces exit", escape, "SPECIFICATION Strong\nPROPERTY P", 0, 3, "", ""},
		{"stability nested finite groups", base + `P == \A i \in 0..2: \A j \in 0..i: <>[](j<=i => x)`, fair + "P", 0, 2, "", ""},
		{"stability one failing binding", base + `P == \A i \in 0..1: \A j \in 0..i: <>[](j=0 \/ ~x)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"stability conjunction", toggle + `P == []<>x /\ <>[]x`, fair + "P", 1, 0, "P", "FALSE TRUE:1"},
		{"stability preflight rejects effects", base + `P == <>[]PrintT(x)`, bare + "P", 2, 0, "temporal effect", ""},
		{"stability requires a state predicate", base + `P == <>[][Next]_x`, bare + "P", 2, 0, "temporal operand", ""},
		{"recurring under fairness", toggle + `P == []<>x`, fair + "P", 0, 2, "", ""},
		{"initial occurrence insufficient", base + `P == []<>~x`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"quantified recurrence", toggle + `P == \A b \in BOOLEAN: []<>(x=b)`, fair + "P", 0, 2, "", ""},
		{"recurrence fails for one binding", base + `P == \A b \in BOOLEAN: []<>(x=b)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"separate triggers and responses", base + `P == \A b \in BOOLEAN: (x=b) ~> (x#b)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"independent groups", toggle + `P == \A b \in BOOLEAN, i \in {TRUE}: (x=b) ~> (x#b /\ i)`, fair + "P", 0, 2, "", ""},
		{"dependent nested", toggle + `P == \A i \in 1..2: \A j \in 1..i: []<>(x=(j=1))`, fair + "P", 0, 2, "", ""},
		{"dependent sibling", toggle + `P == \A i \in 1..2, j \in 1..i: []<>(x=(j=1))`, fair + "P", 2, 0, "sibling domain", ""},
		{"temporal tuple", toggle + `P == \A <<i,j>> \in {<<0,1>>,<<1,0>>}: (x=(i=1)) ~> (x=(j=1))`, fair + "P", 0, 2, "", ""},
		{"empty temporal goal", base + `P == \A b \in {}: []<>(x=b)`, fair + "P", 2, 0, "empty quantified", ""},
		{"empty temporal component", base + `P == (\A b \in {}: []<>(x=b)) /\ Future`, fair + "P", 0, 2, "", ""},
		{"temporal goal limit", "ASSUME PrintT(9)\n" + base + `P == \A i \in 1..65536: []<>(x=(i=1))`, fair + "P", 2, 0, "temporal goal limit", ""},
		{"temporal state domain", base + `P == \A b \in {x}: []<>(x=b)`, fair + "P", 2, 0, "temporal domain", ""},
		{"temporal effect domain", base + `P == \A b \in {PrintT(1)}: []<>(x=b)`, fair + "P", 2, 0, "temporal domain", ""},
		{"existential recurrence", toggle + `P == \E b \in BOOLEAN: []<>(x=b)`, fair + "P", 2, 0, "temporal formula", ""},
		{"quantified conjunction", toggle + `P == \A b \in BOOLEAN: WF_x(x=b /\ Next) /\ WF_x(x#b /\ Next)`, fair + "P", 0, 2, "", ""},
		{"quantified mixed goals", toggle + `P == \A b \in BOOLEAN: (<>(x=b)) /\ ([]<>(x=b)) /\ WF_x(Next)`, fair + "P", 0, 2, "", ""},
		{"recurring action", toggle + `P == []<><<Next>>_x`, fair + "P", 0, 2, "", ""},
		{"recurring action ignores stutter", toggle + `P == []<><<Next>>_x`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"action must change subscript", base + `P == []<><<Next>>_x`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"recurring bound action", toggle + `P == \A b \in BOOLEAN: []<><<x'=b>>_x`, fair + "P", 0, 2, "", ""},
		{"conditional eventuality then", base + `P == IF ENABLED A THEN <>(~ENABLED A) ELSE <>FALSE`, fair + "P", 0, 2, "", ""},
		{"conditional eventuality else", base + `P == IF x THEN <>FALSE ELSE <>x`, fair + "P", 0, 2, "", ""},
		{"conditional then violated", base + `P == IF ~x THEN <>x ELSE <>TRUE`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"conditional else violated", base + `P == IF x THEN <>TRUE ELSE <>x`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"conditional separate roots", `VARIABLE x
Init == x \in BOOLEAN
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
P == \A v \in BOOLEAN: IF x=v THEN <>(x=v) ELSE <>(x#v)`, bare + "P", 0, 2, "", ""},
		{"conditional one bad root", `VARIABLE x
Init == x \in BOOLEAN
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
P == IF x THEN <>~x ELSE <>~x`, bare + "P", 1, 0, "P", "TRUE:1"},
		{"conditional unsupported branch", base + `P == IF x THEN []<>x ELSE <>x`, bare + "P", 2, 0, "temporal formula", ""},
		{"initial implication", base + `P == x => <>~x`, bare + "P", 0, 2, "", ""},
		{"initial implication violated", base + `P == ~x => <>x`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"initial invariant", base + `P == x => []~x`, fair + "P", 0, 2, "", ""},
		{"initial invariant violated", base + `P == ~x => []~x`, bare + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"always antecedent", base + `P == ([]~x) => <>x`, fair + "P", 0, 2, "", ""},
		{"always antecedent violated", base + `P == ([]~x) => <>x`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"stable", base + `P == [](x => []x)`, bare + "P", 0, 2, "", ""},
		{"stability violated", toggle + `P == [](x => []x)`, fair + "P", 1, 0, "P", "FALSE TRUE FALSE TRUE:3"},
		{"target required at trigger", base + `P == []( ~x => []x)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"guard selects fair action", base + `S == Spec /\ \A i,j \in {1,2}: i#j => WF_x(i#j /\ A)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"guard excludes enabled action", base + `S == Spec /\ \A i \in {1,2}: (i=2) => SF_x(i=1 /\ A)`, "SPECIFICATION S\nPROPERTY Future", 1, 0, "Future", "FALSE:1"},
		{"guard is local to conjunct", base + `S == Spec /\ \A i \in {1}: ((i=2 => WF_x(A)) /\ WF_x(A))`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"guard rejects state", base + `S == Spec /\ \A i \in {1}: x => WF_x(A)`, "SPECIFICATION S\nPROPERTY Future", 2, 0, "fairness guard", ""},
		{"guard rejects effect", base + `S == Spec /\ \A i \in {1}: PrintT(i) => WF_x(A)`, "SPECIFICATION S\nPROPERTY Future", 2, 0, "fairness guard", ""},
		{"one stable choice", base + `P == [](\E i \in BOOLEAN: TRUE => <>[](x=i))`, fair + "P", 0, 2, "", ""},
		{"alternating targets both fail", toggle + `P == [](\E i \in BOOLEAN: TRUE => <>[](x=i))`, fair + "P", 1, 0, "P", "FALSE TRUE:1"},
		{"no shared trigger", toggle + `P == [](\E i \in BOOLEAN: x=i => <>[]FALSE)`, fair + "P", 0, 2, "", ""},
		{"empty choice fails", frozen + `P == [](\E i \in {}: TRUE => <>[](x=i))`, bare + "P", 1, 0, "P", "0:1"},
		{"later shared trigger", base + `P == [](\E i \in {1,2}: x => <>[]~x)`, fair + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"quantified assumption", base + `Move(i) == IF i=2 THEN A ELSE UNCHANGED x
S == Spec /\ \A i \in 1..2: WF_x(Move(i))`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"tuple values", base + `S == Spec /\ \A <<i,j>> \in {<<1,2>>,<<3,4>>}: WF_x(i=1 /\ j=2 /\ A)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"nested groups", base + `S == Spec /\ \A i \in {1,2}: (\A j \in 2..i: SF_x(i=j /\ A))`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"shared variables", base + `S == Spec /\ \A i,j \in {1,2}: WF_x(i#j /\ A)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"composite slots", base + `S == Spec /\ \A i \in {1,2}: \A j \in {<<i,i>>}: WF_x(j[1]=2 /\ A)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"overridden domain", base + `D == IF x THEN {} ELSE {1}
Both == {1,2}
S == Spec /\ \A i \in D: WF_x(i=2 /\ A)`, "SPECIFICATION S\nPROPERTY Future\nCONSTANT D <- Both", 0, 2, "", ""},
		{"one failing member", base + `P == \A i \in {1,2}: SF_x(i=2 /\ A)`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"empty mixed property", base + `P == (\A i \in {}: WF_x(A)) /\ Future`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"empty assumption", base + `S == Spec /\ \A i \in {}: WF_x(A)`, "SPECIFICATION S\nPROPERTY Future", 1, 0, "Future", "FALSE:1"},
		{"empty property", base + `P == \A i \in {}: WF_x(A)`, bare + "P", 2, 0, "empty quantified", ""},
		{"preflight limit", "ASSUME PrintT(9)\n" + base + `P == \A i \in 1..65536: WF_x(A)`, bare + "P", 2, 0, "fairness action limit", ""},
		{"safety domain effect", "ASSUME PrintT(9)\n" + base + `S == Spec /\ \A i \in {PrintT(1)}: WF_x(A)
Safe == x`, "SPECIFICATION S\nINVARIANT Safe", 2, 0, "fairness domain", ""},
		{"hidden state read", base + `P == \A i \in (IF TRUE THEN {1} ELSE {x}): WF_x(A)`, bare + "P", 2, 0, "fairness domain", ""},
		{"sibling bound", base + `P == \A i \in {1}, j \in {2}: WF_x(A)`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"instance quantified", base + `q == x
Abs == INSTANCE Abstract
P == Abs!All`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"empty separate property", base + `Empty == \A i \in {}: WF_x(A)`, bare + "Empty Future", 1, 0, "Future", "FALSE:1"},
		{"quantified partial completion", base + `P == (\A i \in {1,2}: WF_x(i=2 /\ A)) /\ Future
Later == <>~x`, bare + "P Later", 1, 0, "P", "FALSE:1"},
		{"interleaved strengths", base + `P == \A i \in {1,2}: WF_x(i=2 /\ A)
S == Spec /\ WF_x(A) /\ P /\ SF_x(A)`, "SPECIFICATION S\nPROPERTY P Future", 0, 2, "", ""},
		{"safety before quantified", base + `S == Spec /\ \A i \in {1,2}: WF_x(A)
Bad == x`, "SPECIFICATION S\nINVARIANT Bad\nPROPERTY Future", 1, 0, "Bad", "FALSE:0"},
		{"composite retention limit", base + `P == \A i \in 1..65535: \A j \in {1..i}: WF_x(A)`, bare + "P", 2, 0, "fairness expansion limit", ""},
		{"empty inner work limit", base + `P == \A i \in 1..1000000: \A j \in {}: WF_x(A)`, bare + "P", 2, 0, "fairness expansion limit", ""},
		{"negative existential", base + `P == \E i \in {1,2}: WF_x(A)`, bare + "P", 2, 0, "temporal formula", ""},
		{"unbounded quantifier", base + `P == \A i: WF_x(A)`, bare + "P", 2, 0, "unbounded quantifier", ""},
		{"alias occurrence", base, fair + "Future", 0, 2, "", ""},
		{"weak assumption implies property", base + "P == WF_x(A)", fair + "P", 0, 2, "", ""},
		{"strong property", base + "P == SF_x(A)", bare + "P", 1, 0, "P", "FALSE:1"},
		{"action outside Next", frozen + "P == WF_x(x'=1)", bare + "P", 1, 0, "P", "0:1"},
		{"unchanged projection", frozen + "P == SF_x(Next)", bare + "P", 0, 1, "", ""},
		{"hidden by state constraint", base + "P == WF_x(A)", bare + "P\nCONSTRAINT Limit", 1, 0, "P", "FALSE:1"},
		{"hidden by action constraint", base + "P == WF_x(A)\nReject == ~x'", bare + "P\nACTION_CONSTRAINT Reject", 1, 0, "P", "FALSE:1"},
		{"no fair suffix", base, fair + "Future\nCONSTRAINT Limit", 0, 1, "", ""},
		{"all seeds excluded", base + "Reject == x", bare + "Future\nCONSTRAINT Reject", 0, 0, "", ""},
		{"safety before fairness", base + "Bad == x", "SPECIFICATION Fair\nINVARIANT Bad", 1, 0, "Bad", "FALSE:0"},
		{"stutter cannot hide deadlock", base + "Stop == FALSE /\\ UNCHANGED x", "INIT Init\nNEXT Stop\nPROPERTY Future", 1, 0, "deadlock", "FALSE:0"},
		{"direct behavior stutters", base, "INIT Init\nNEXT Next\nPROPERTY Future", 1, 0, "Future", "FALSE:1"},
		{"delayed suffix", base + "S == Spec /\\ SF_x(A)\nP == ~x ~> FALSE", "SPECIFICATION S\nPROPERTY P", 1, 0, "P", "FALSE TRUE:2"},
		{"response at trigger", base + "P == x ~> x", bare + "P", 0, 2, "", ""},
		{"no trigger", frozen + "P == (x=1) ~> FALSE", bare + "P", 0, 1, "", ""},
		{"initial target", base + "P == <>~x", bare + "P", 0, 2, "", ""},
		{"later trigger after earlier target", base + "P == x ~> ~x", bare + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"multiple seeds", base + "Seeds == x \\in BOOLEAN", "INIT Seeds\nNEXT Next\nPROPERTY Future", 1, 0, "Future", "FALSE:1"},
		{"one name multiple obligations", base + `P == Init /\ [][Next]_x /\ <>~x /\ <>x
Later == WF_x(A)`, bare + "P Later", 1, 0, "P", "FALSE:1"},
		{"deadlock name collision", base + "deadlock == <>x", bare + "deadlock", 1, 0, "deadlock", "FALSE:1"},
		{"no duplicate model events", "ASSUME PrintT(9)\n" + cycle + "Log == PrintT(x)\nLive == <>(x=1)", "INIT Init\nNEXT Next\nINVARIANT Log\nPROPERTY Live", 1, 0, "Live", "0:1"},
		{"nested temporal preflight", "ASSUME PrintT(9)\n" + base + "P == <>[]<>x", bare + "Future P", 2, 0, "temporal", ""},
		{"temporal output preflight", "ASSUME PrintT(9)\n" + base + "P == <>PrintT(x)", bare + "P", 2, 0, "temporal effect", ""},
		{"fair action output preflight", base + "P == WF_x(PrintT(x) /\\ x'=TRUE)", bare + "P", 2, 0, "fairness effect", ""},
		{"unsupported enabling guard", frozen + "P == WF_x(x'>0)", bare + "P", 2, 0, "fairness assignment", ""},
		{"finite Nat exclusion", frozen + `P == <>(x \notin Nat \ {0})`, bare + "P", 0, 1, "", ""},
		{"positive Nat", frozen + `P == <>(1 \in Nat \ {0})`, bare + "P", 0, 1, "", ""},
		{"negative Nat", frozen + `P == <>((-1) \in Nat \ {0})`, bare + "P", 1, 0, "P", "0:1"},
		{"derived abstract variable", base + `q == x /\ ~x
Abs == INSTANCE Abstract
P == Abs!Fair`, bare + "P", 1, 0, "P", "FALSE:1"},
		{"disabled abstract action", base + `q == ~x
Abs == INSTANCE Abstract
P == Abs!Fair`, bare + "P", 1, 0, "P", "FALSE TRUE:2"},
		{"subscript excludes changed variable", `VARIABLES x,y
Init == x=0 /\ y=0
Next == x'=x /\ y'=1-y
Spec == Init /\ [][Next]_<<x,y>>
P == SF_x(Next)`, bare + "P", 0, 2, "", ""},
		{"two strong assumptions", base + `S == Fair /\ SF_x(A) /\ SF_x(Next)`, "SPECIFICATION S\nPROPERTY Future", 0, 2, "", ""},
		{"fair subcycle", `VARIABLE x
Init == x=0
Next == (x=0 /\ x' \in {1,2}) \/ (x#0 /\ x'=0)
A == x=1 /\ x'=3
Spec == Init /\ [][Next]_x /\ SF_x(A) /\ WF_x(Next)
P == <>(x=3)`, bare + "P", 1, 0, "P", "subcycle"},
		{"two required cycles", `VARIABLE x
Init == x=0
L == x=0 /\ x'=1
R == x=0 /\ x'=2
Back == x#0 /\ x'=0
Next == L \/ R \/ Back
Spec == Init /\ [][Next]_x /\ SF_x(L) /\ SF_x(R) /\ WF_x(Back)
P == <>(x=3)`, bare + "P", 1, 0, "P", "both"},
	}
	for _, strength := range []string{"WF", "SF"} {
		for i, branch := range []string{`x'=0 \/ x'=1`, `x'=1 \/ x'=0`, `x' \in {0,1}`} {
			src := frozen + fmt.Sprintf("A(v) == (%s) /\\ v'=1\nP == %s_x(A(x+0))", branch, strength)
			cases = append(cases, scenario{fmt.Sprintf("rollback %s %d", strength, i), src, bare + "P", 1, 0, "P", "0:1"})
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Abstract.tla", "---- MODULE Abstract ----\nVARIABLE q\nvars == <<q>>\nStep == q'=TRUE\nFair == WF_q(q'=TRUE)\nAll == \\A i \\in {1,2}: WF_q(i=2 /\\ q'=TRUE)\n====\n")
			c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Integers, TLC\n"+tc.src+"\n====\n")
			c.write("Probe.cfg", tc.cfg+"\n")
			cmd := exec.CommandContext(t.Context(), binary, "check", "Probe.tla", "--json")
			cmd.Dir = c.dir
			cmd.Env = []string{"PATH=/nonexistent"}
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			var r observation
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code || stderr.Len() > 0 || json.Unmarshal(stdout.Bytes(), &r) != nil || r.Exhaustive != (tc.code == 0) || r.Count != tc.count {
				t.Fatalf("%v want exit %d count %d: %s%s", err, tc.code, tc.count, stdout.String(), stderr.String())
			}
			if tc.name == "symmetric output stays concrete" && !slices.Equal(r.Values, []string{"42"}) {
				t.Fatal(stdout.String())
			}
			if tc.code == 2 {
				if r.Outcome != "incomplete" || !strings.Contains(r.Cause, tc.property) || r.Trace != nil || len(r.Completed) > 0 || len(r.Pending) == 0 || r.Values != nil || r.Line == 0 {
					t.Fatal(stdout.String())
				}
				if tc.name == "empty property" && !slices.Equal(r.Pending, []string{"P", "deadlock"}) {
					t.Fatal(r)
				}
				if tc.property != "fairness assignment" && tc.name != "empty property" {
					return
				}
			}
			if tc.code == 3 && (r.Kind != "evaluation" || r.Line != 5 || !strings.Contains(r.Message, tc.property)) {
				t.Fatal(stdout.String())
			}
			// Force direct evaluation of every fairness fact in the reference
			// runs, even when the CLI proved the full action matches Next.
			code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
			if code.Temporal != nil {
				for j := range code.Temporal.Actions {
					code.Temporal.Actions[j].FullNext = false
				}
			}
			compareWorkers(t, code, 0, stdout.String())
			if tc.code != 1 {
				return
			}
			tr := r.Trace
			initial := "Init"
			if tc.name == "multiple seeds" {
				initial = "Seeds"
			}
			if r.Outcome != "violation" || r.Property != tc.property || tr == nil || len(tr.Steps) != len(tr.States) || len(tr.States) == 0 || tr.Steps[0].Action != initial || (r.Kind == "temporal") != (tr.Loop > 0) {
				t.Fatal(stdout.String())
			}
			var values []string
			for j, s := range tr.States {
				if tr.Steps[j].Line == 0 || tr.Steps[j].Column == 0 || tr.Steps[j].File != "Probe.tla" {
					t.Fatal(tr.Steps)
				}
				values = append(values, s["x"])
			}
			if tc.name == "derived abstract variable" {
				// Both reachable states map to false. Either may stutter forever.
				if r.File != "Abstract.tla" || tr.Loop != len(values) || !(slices.Equal(values, []string{"FALSE"}) || slices.Equal(values, []string{"FALSE", "TRUE"})) {
					t.Fatal(stdout.String())
				}
			} else if tc.path == "subcycle" {
				if tr.Loop < 1 || tr.Loop > len(values) || values[0] != "0" {
					t.Fatal(tr)
				}
				for j, v := range values {
					next := values[tr.Loop-1]
					if j+1 < len(values) {
						next = values[j+1]
					}
					if (v == "0") == (next == "0") || (v != "0" && v != "1" && v != "2") || (v == "1" && j >= tr.Loop-1) {
						t.Fatal("unfair or illegal loop", tr)
					}
				}
			} else if tc.path == "both" {
				if tr.Loop < 1 || tr.Loop > len(values) {
					t.Fatal(tr)
				}
				loop := values[tr.Loop-1:]
				if !slices.Contains(loop, "1") || !slices.Contains(loop, "2") {
					t.Fatal(tr)
				}
				for j, v := range values {
					next := loop[0]
					if j+1 < len(values) {
						next = values[j+1]
					}
					if (v == "0") == (next == "0") {
						t.Fatal("illegal step", v, next)
					}
				}
			} else if fmt.Sprintf("%s:%d", strings.Join(values, " "), tr.Loop) != tc.path {
				t.Fatal(stdout.String())
			}
			switch tc.name {
			case "empty separate property":
				if !slices.Equal(r.Completed, []string{"Empty", "Future", "deadlock"}) || len(r.Pending) != 0 {
					t.Fatal(r)
				}
			case "one name multiple obligations", "quantified partial completion":
				if !slices.Equal(r.Completed, []string{"P", "deadlock"}) || !slices.Equal(r.Pending, []string{"Later"}) {
					t.Fatal(r)
				}
			case "deadlock name collision":
				if !slices.Equal(r.Completed, []string{"deadlock", "@deadlock"}) {
					t.Fatal(r)
				}
			case "no duplicate model events":
				if !slices.Equal(r.Values, []string{"9", "0", "1", "2"}) {
					t.Fatal(r)
				}
			}
		})
	}
}

func TestTemporalDelivery(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	c := stage(t, binary)
	for _, tc := range []struct{ module, config, marker string }{{"Switch", "Stutter", "Stutter forever at state 1"}, {"Progress", "WeakFALSE", "Back to state 1"}} {
		dst := filepath.Join(c.root, tc.module+".txt")
		cmd := exec.CommandContext(t.Context(), binary, "check", c.path(tc.module+".tla"), "--config", c.path(tc.config+".cfg"), "--output", dst)
		out, err := cmd.CombinedOutput()
		text, e := os.ReadFile(dst)
		if e != nil || err == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || !strings.Contains(string(text), tc.marker) {
			t.Fatal(string(out), string(text), err, e)
		}
		if r := c.run(4, cmd.Args[1:]...); r.Cause != "write" {
			t.Fatal(r)
		}
	}
	for _, n := range []string{"3", "4"} {
		if n == "3" {
			r := c.run(2, "check", c.path("Progress.tla"), "--config", c.path("StrongTRUE.cfg"), "--max-states", n)
			if r.Cause != "state-limit" || r.Trace != nil || len(r.Completed) > 0 {
				t.Fatal(r)
			}
		} else {
			r := c.run(0, "check", c.path("Progress.tla"), "--config", c.path("StrongTRUE.cfg"), "--max-states", n)
			if r.Count != 4 {
				t.Fatal(r)
			}
		}
	}
}

// The packed double reuses one buffer on every lookup.
func TestTemporalBorrowedRows(t *testing.T) {
	code := compileModel(t, "../../testdata/models/Mixed.tla", "../../testdata/models/Correct.cfg")
	w := eval.New(code)
	store := new(packed)
	a, _, _ := store.Intern([]value.Word{value.False})
	b, _, _ := store.Intern([]value.Word{value.True})
	g := new(temporal.Graph)
	for _, e := range []error{g.Record(0, a, 0, true), g.Record(a, b, 1, true), g.Label(t.Context(), code.Temporal, temporal.Evaluator{Lookup: store.Lookup, Predicate: w.TemporalPredicate, Occurs: w.Occurs, Enabled: w.Enabled})} {
		if e != nil {
			t.Fatal(e)
		}
	}
	if !g.Edge(a, 1).Taken[0] {
		t.Fatal("destination lookup changed the source")
	}
}

func TestTemporalViewCLI(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const src = `VARIABLE x
Init == x=0
Next == x'=x+1
Spec == Init /\ [][Next]_x /\ WF_x(Next)
Display == [actual |-> x']
V == x % 2
Never == <>FALSE
AlwaysMoves == []<><<Next>>_x
`
	for _, tc := range []struct {
		name, goal string
		args       []string
		exit       int
	}{
		{"strict", "Never", nil, 2},
		{"actual closing action", "Never", []string{"--temporal-view"}, 1},
		{"projected self-loop", "Never", []string{"--temporal-view"}, 1},
		{"progress under fairness", "AlwaysMoves", []string{"--temporal-view"}, 0},
		{"limit", "Never", []string{"--temporal-view", "--max-states", "1"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			model := src
			if tc.name == "projected self-loop" {
				model = strings.Replace(src, "x % 2", "x % 1", 1)
			}
			c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Integers\n"+model+"====\n")
			c.write("Probe.cfg", "SPECIFICATION Spec\nVIEW V\nALIAS Display\nPROPERTY "+tc.goal+"\n")
			run := func(args ...string) []byte {
				cmd := exec.CommandContext(t.Context(), binary, append([]string{"check", "Probe.tla"}, args...)...)
				cmd.Dir = c.dir
				b, err := cmd.CombinedOutput()
				if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit {
					t.Fatalf("%v: %s", err, b)
				}
				return b
			}
			data := run(append(tc.args, "--json")...)
			var r observation
			if err := json.Unmarshal(data, &r); err != nil {
				t.Fatal(err, string(data))
			}
			code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
			code.TemporalView = len(tc.args) > 0
			var limit uint32
			if tc.name == "limit" {
				limit = 1
			}
			compareWorkers(t, code, limit, string(data))
			if tc.exit == 2 {
				if r.Outcome != "incomplete" || r.Trace != nil || r.Exhaustive || r.Scope != "" || len(r.Pending) == 0 || limit == 0 && !strings.Contains(r.Cause, "VIEW merges") || limit != 0 && r.Cause != "state-limit" {
					t.Fatal(string(data))
				}
				return
			}
			if r.Scope != "view" || !strings.Contains(r.Message, "projected graph") {
				t.Fatal(string(data))
			}
			if tc.exit == 0 {
				if r.Outcome != "pass" || r.Count != 2 || !r.Exhaustive || r.Trace != nil {
					t.Fatal(string(data))
				}
				return
			}
			tr := r.Trace
			if r.Property != "Never" || tr == nil || tr.Loop != 0 || tr.ViewLoop < 1 || tr.ViewLoop > len(tr.States) || tr.ClosingStep == nil || tr.ClosingStep.Action != "Next" || len(tr.States) != len(tr.Successors) || len(tr.Aliases) != len(tr.States) {
				t.Fatal(string(data))
			}
			for j, row := range tr.States {
				want := map[string]string{"0": "1", "1": "2"}[row["x"]]
				next := j + 1
				if next == len(tr.States) {
					next = tr.ViewLoop - 1
				}
				projected := "0"
				if want == "1" && tc.name != "projected self-loop" {
					projected = "1"
				}
				if want == "" || tr.States[next]["x"] != projected || tr.Successors[j]["x"] != want || tr.Aliases[j]["actual"] != want {
					t.Fatal(string(data))
				}
			}
			out := string(run(tc.args...))
			if !strings.Contains(out, "same VIEW as state") || strings.Contains(out, "Back to state") || strings.Contains(out, "Stutter forever") {
				t.Fatal(out)
			}
		})
	}
}

func TestTemporalSymmetryLimits(t *testing.T) {
	c := stage(t, testbinary.Candidate(t, "."))
	c.write("Probe.tla", `---- MODULE Probe ----
EXTENDS TLC
CONSTANT Proc
VARIABLE x
Sym == Permutations(Proc)
Init == x \in Proc
Next == x' \in Proc \ {x}
Spec == Init /\ [][Next]_x /\ WF_x(Next)
Always == <>(x \in Proc)
Alternate == \A i \in Proc: <>(x=i)
====`)
	for _, tc := range []struct {
		goal, limit string
		exit, count int
	}{
		{"Always", "1", 0, 1},
		{"Alternate", "1", 2, 0},
		{"Alternate", "2", 0, 2},
	} {
		c.write("Probe.cfg", "CONSTANT Proc = {a,b}\nSYMMETRY Sym\nSPECIFICATION Spec\nPROPERTY "+tc.goal+"\n")
		r := c.run(tc.exit, "check", c.path("Probe.tla"), "--max-states", tc.limit)
		if r.Count != tc.count || r.Exhaustive != (tc.exit == 0) || r.Trace != nil || tc.exit == 2 && (r.Cause != "state-limit" || len(r.Completed) > 0) {
			t.Fatal(r)
		}
	}
}

// A disabled action can still fail when tested on a concrete transition.
// Compare the CLI with the ordinary worker, including pending checks.
func TestTemporalEdgeDiagnostics(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const instance = `EXTENDS Base
VARIABLE y
R == INSTANCE Base WITH x <- y
Init == x = FALSE /\ y = TRUE
Next == x' = FALSE /\ y' = "oops"
Wrapped == R!A
Spec == Init /\ [][Next]_<<x,y>> /\ WF_y(%s)
Live == []<>(x = FALSE)`
	const incompatible = "incompatible equality operands"
	for _, tc := range []struct {
		name, body, file string
		line             int
		message          string
	}{
		{"assignment before false", `EXTENDS Naturals
VARIABLE x,y
Init == x = 0 /\ y = 0
Next == x' = "oops" /\ y' = 1 - y
A == x' = 0 /\ FALSE
Spec == Init /\ [][Next]_<<x,y>> /\ WF_x(A)
Live == []<>(y = 0)`, "Probe.tla", 6, incompatible},
		{"instance", fmt.Sprintf(instance, "R!A"), "Base.tla", 3, incompatible},
		{"wrapped instance", fmt.Sprintf(instance, "Wrapped"), "Base.tla", 3, incompatible},
		{"nested action argument", `EXTENDS Naturals
VARIABLE x
Step == x' = 1 - x
Check(a) == ENABLED a /\ FALSE /\ Step
Spec == x = 0 /\ [][Step]_x /\ WF_x(Check(Step))
Live == []<>(x = x)`, "Probe.tla", 4, "no successor"},
		{"late target after shared rejections", `EXTENDS Naturals
VARIABLE x,y
Init == x = 0 /\ y \in 0..255
Next == (x' = 0 /\ y' = (y+1)%256) \/ (y=255 /\ x'= "oops" /\ y'=0)
A(i) == x' = i /\ FALSE
Spec == Init /\ [][Next]_<<x,y>> /\ (\A i \in 1..2 : SF_x(A(i)))
Live == []<>(x=x)`, "Probe.tla", 6, incompatible},
		{"second destination", `VARIABLE x
Next == x' = 1 \/ x' = "oops"
A == x' = 0 /\ FALSE
Spec == x = 0 /\ [][Next]_x /\ SF_x(A)
Live == []<>(x = x)`, "Probe.tla", 4, incompatible},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Base.tla", "---- MODULE Base ----\nVARIABLE x\nA == x /\\ x' = FALSE\n====\n")
			c.write("Probe.tla", "---- MODULE Probe ----\n"+tc.body+"\n====\n")
			c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Live\n")
			cmd := exec.CommandContext(t.Context(), binary, "check", "Probe.tla", "--json")
			cmd.Dir = c.dir
			out, err := cmd.Output()
			var r observation
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 3 || json.Unmarshal(out, &r) != nil || r.Outcome != "input-error" || r.Kind != "evaluation" || r.File != tc.file || r.Line != tc.line || !strings.Contains(r.Message, tc.message) || r.Trace != nil || !slices.Contains(r.Pending, "Live") {
				t.Fatalf("%v: %s", err, out)
			}
			compareWorkers(t, compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg")), 0, string(out))
		})
	}
}

// All three states share one lookup buffer. At each source one binding
// fails before reading the target. The other can match only one edge.
func TestTemporalEdgeLabels(t *testing.T) {
	t.Run("simple", func(t *testing.T) { checkEdgeLabels(t, "x # i", false) })
	// Make the same source comparison large enough for predicate reuse.
	t.Run("cached", func(t *testing.T) { checkEdgeLabels(t, "(x + 1 + 1 + 1) # (i + 3)", true) })
}

func checkEdgeLabels(t *testing.T, guard string, cached bool) {
	c := stage(t, "")
	c.write("Probe.tla", fmt.Sprintf(`---- MODULE Probe ----
EXTENDS Naturals
VARIABLE x
Next == x' \in 0..2
A(i) == %s /\ x' = i
Spec == x = 0 /\ [][Next]_x /\ (\A i \in 0..2: SF_x(A(i)))
Live == []<>(x = 0)
====`, guard))
	c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Live\n")
	code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
	plan, err := optimize.Analyze(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	if cached && !slices.ContainsFunc(plan.Program.Code, func(i program.Instr) bool { return i.Op == program.NotEqual && i.TestSlot != 0 }) {
		t.Fatal("source comparison has no predicate cache slot")
	}
	for _, planned := range []bool{false, true} {
		w := eval.New(code)
		var batch temporal.EdgeBatch
		if planned {
			w = eval.NewPlanned(plan)
			batch = eval.NewEdgeBatch(w)
		}
		run, err := w.PrepareTemporal(code)
		if err != nil {
			t.Fatal(err)
		}
		store := new(packed)
		var g temporal.Graph
		for i := range 3 {
			id, fresh, err := store.Intern([]value.Word{value.Int(i)})
			if err != nil || !fresh {
				t.Fatal(err)
			}
			if err = g.Record(0, id, 0, true); err != nil {
				t.Fatal(err)
			}
		}
		for i := range 3 {
			for j := range 3 {
				if err = g.Record(state.ID(i+1), state.ID(j+1), 1, false); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = g.Label(t.Context(), run.Temporal, temporal.Evaluator{Batch: batch, Lookup: store.Lookup, Predicate: w.TemporalPredicate, Enabled: w.Enabled, Occurs: w.Occurs}); err != nil {
			t.Fatal(err)
		}
		if len(run.Temporal.Actions) != 3 {
			t.Fatal(run.Temporal.Actions)
		}
		for i := range 3 {
			id := state.ID(i + 1)
			for k, a := range run.Temporal.Actions {
				enabled := a.Values[0] != value.Int(i)
				if g.Facts(id).Enabled[k] != enabled || g.Edge(id, 0).Taken[k] {
					t.Fatal(planned, i, k)
				}
				for j := range 3 {
					want := enabled && a.Values[0] == value.Int(j)
					if g.Edge(id, j+1).Taken[k] != want {
						t.Fatal(planned, i, j, k, want)
					}
				}
			}
		}
	}
}

// The swapped assignment is a stutter. TLC 2.19 and Manyan 0.23.0
// both allow that loop under either fairness assumption.
func TestInstanceFairness(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	for _, action := range []string{"I!A", "Step", `(y'=0 /\ x'=1)`} {
		for _, fair := range []string{"WF_v(%[1]s)", "SF_v(%[1]s)", `WF_v(%[1]s) /\ SF_v(%[1]s)`} {
			t.Run(action+"/"+fair, func(t *testing.T) {
				c := stage(t, binary)
				c.write("Base.tla", "---- MODULE Base ----\nVARIABLES x,y\nA == x'=0 /\\ y'=1\n====\n")
				c.write("Swap.tla", fmt.Sprintf(`---- MODULE Swap ----
EXTENDS Base
I == INSTANCE Base WITH x <- y, y <- x
Step == I!A
v == <<x,y>>
Spec == x=1 /\ y=0 /\ [][Step]_v /\ %s
Goal == <> (x=0)
====
`, fmt.Sprintf(fair, action)))
				c.write("Swap.cfg", "SPECIFICATION Spec\nPROPERTY Goal\n")
				cmd := exec.CommandContext(t.Context(), binary, "check", "Swap.tla", "--json")
				cmd.Dir = c.dir
				out, err := cmd.Output()
				var r observation
				if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || json.Unmarshal(out, &r) != nil || r.Outcome != "violation" || r.Kind != "temporal" || r.Property != "Goal" || r.Trace == nil || r.Trace.Loop != 1 || len(r.Trace.States) != 1 || r.Trace.States[0]["x"] != "1" || r.Trace.States[0]["y"] != "0" {
					t.Fatalf("%v: %s", err, out)
				}
				compareWorkers(t, compileModel(t, c.path("Swap.tla"), c.path("Swap.cfg")), 0, string(out))
			})
		}
	}
}

func TestFairnessGeneration(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const base = `VARIABLE x
A == x'=1
B == x'=1
Next == B \/ A
Keep == x=0
Spec == x=0 /\ [][Next]_x /\ WF_x(A) /\ SF_x(A)
Goal == <> (x=1)`
	const quantified = `VARIABLE x
Actors == {1,2}
Move(i) == x'=i
Next == \E who \in Actors : Move(who)
Spec == x=0 /\ [][Next]_x /\ (\A i \in Actors : SF_x(Move(i)))
Goal == []<>(x=2)`
	for _, tc := range []struct {
		name, body, cfg string
		planned         bool
		exit            int
		want            string
	}{
		{"parallel edges", base, "", true, 0, "pass"},
		{"overlap and trace", strings.Replace(base, "<> (x=1)", "<> (x=2)", 1), "", true, 1, "violation"},
		{"constraint", strings.Replace(base, "B == x'=1", "B == x'=0", 1), "CONSTRAINT Keep", false, 0, "pass"},
		{"late incompatible target", strings.Replace(base, "B == x'=1", "B == x'=TRUE", 1), "", true, 3, "input-error"},
		{"guard after bind", strings.Replace(base, "A == x'=1", `A == x'=1 /\ FALSE`, 1), "", false, 1, "violation"},
		{"extra conjunct", strings.Replace(base, `B \/ A`, `B \/ (FALSE /\ A)`, 1), "", false, 0, "pass"},
		{"state limit", base, "", true, 2, "incomplete"},
		{"renamed binder", quantified, "", true, 0, "pass"},
		{"composite binder", strings.NewReplacer("{1,2}", "{<<1>>,<<2>>}", "x'=i", "x'=i[1]").Replace(quantified), "", true, 0, "pass"},
		{"repeat branch", strings.Replace(base, `B \/ A`, `A \/ B \/ A`, 1), "", true, 0, "pass"},
		{"partial subscript", `VARIABLES x,y
A == x'=1 /\ UNCHANGED y
B == x'=0 /\ UNCHANGED y
Next == A \/ B
Spec == x=0 /\ y=0 /\ [][Next]_<<x,y>> /\ WF_y(A) /\ SF_y(A)
Goal == <> (x=1)`, "", false, 1, "violation"},
		{"wrong binding", strings.Replace(quantified, "Move(who)", "Move(1)", 1), "", false, 0, "pass"},
		{"different domain", strings.Replace(quantified, "who \\in Actors", "who \\in {1}", 1), "", false, 0, "pass"},
		{"guarded domain", strings.Replace(quantified, "SF_x(Move(i))", "i=1 => SF_x(Move(i))", 1), "", false, 1, "violation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Probe.tla", "---- MODULE Probe ----\n"+tc.body+"\n====\n")
			c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Goal\n"+tc.cfg+"\n")
			code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
			plan, err := optimize.Analyze(t.Context(), code)
			if err != nil {
				t.Fatal(err)
			}
			w := eval.NewPlanned(plan)
			expanded, err := w.PrepareTemporal(code)
			if err != nil {
				t.Fatal(err)
			}
			if got := w.Generated(expanded.Temporal) != nil; got != tc.planned {
				t.Fatalf("reuse = %v, want %v", got, tc.planned)
			}
			args := []string{"check", "Probe.tla", "--json"}
			var limit uint32
			if tc.exit == 2 {
				args = append(args, "--max-states", "1")
				limit = 1
			}
			cmd := exec.CommandContext(t.Context(), binary, args...)
			cmd.Dir = c.dir
			out, err := cmd.Output()
			var r observation
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || json.Unmarshal(out, &r) != nil || r.Outcome != tc.want {
				t.Fatalf("%v: %s", err, out)
			}
			switch tc.exit {
			case 1:
				if r.Kind != "temporal" || r.Property != "Goal" || r.Trace == nil || r.Trace.Loop == 0 {
					t.Fatal(string(out))
				}
			case 2:
				if r.Cause != "state-limit" || !slices.Contains(r.Pending, "Goal") {
					t.Fatal(string(out))
				}
			case 3:
				if !strings.Contains(r.Message, "incompatible equality operands") || r.Trace != nil {
					t.Fatal(string(out))
				}
			}
			compareWorkers(t, code, limit, string(out))
			code.Generators = nil
			compareWorkers(t, code, limit, string(out))
		})
	}
}
