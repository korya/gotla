package replay

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

func TestFiniteValues(t *testing.T) {
	for _, bad := range []string{"", "01", "1+1", "(1 :> 3 @@ 1 :> 2)", "{1,1}", "<<1,>>", "[a |-> 1,a |-> 2]", `"bad\q"`, "(2 :> <<1>>", "{x} y", strings.Repeat("{", 65) + strings.Repeat("}", 65), strings.Repeat("a", maxValue+1)} {
		if _, err := parse(bad); err == nil {
			t.Fatal("accepted malformed value", bad[:min(len(bad), 25)])
		}
	}
	a := []string{`<<[a |-> {1,2}, b |-> (x :> -1 @@ "x" :> TRUE)]>>  FALSE`, "x", "x"}
	b := []string{`<<[b |-> ("x" :> TRUE @@ x :> -1), a |-> {2,1}]>>  FALSE`, "x", "x"}
	arity := []int{2, 1, 1}
	if err := CompareEvents(a, b, arity); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{b[:2], {"x", b[0], "x"}, {b[0], `"x"`, "x"}, {b[0], "x", "x  x"}, {strings.TrimSuffix(b[0], "  FALSE"), "FALSE", "x", "x"}} {
		if CompareEvents(a, bad, arity) == nil {
			t.Fatal(bad)
		}
	}
	if CompareEvents([]string{"<<1,2>>"}, []string{"<<2,1>>"}, []int{1}) == nil {
		t.Fatal("tuple order")
	}
}

func jugWitness() record.Witness {
	var w record.Witness
	for _, p := range [][2]int{{0, 0}, {0, 5}, {3, 2}, {0, 2}, {2, 0}, {2, 5}, {3, 4}} {
		w.States = append(w.States, record.State{"contents": fmt.Sprintf("[j2 |-> %d, j1 |-> %d]", p[1], p[0])})
	}
	return w
}
func TestSurveyReplay(t *testing.T) {
	j := jugWitness()
	thread := func(a, b, n string) record.State {
		return record.State{"pc": fmt.Sprintf("<<%q,%q>>", a, b), "tmp": "<<0,0>>", "counter": n}
	}
	r := record.Witness{States: []record.State{thread("start", "start", "0"), thread("inc", "start", "0"), thread("inc", "inc", "0"), thread("done", "inc", "1"), thread("done", "done", "1")}}
	clock := func(h, n, t string) record.State { return record.State{"hr": h, "now": n, "t": t} }
	c := record.Witness{Loop: 3, States: []record.State{clock("12", "1", "0"), clock("12", "4", "3"), clock("1", "4", "0")}}
	for rule, w := range map[string]record.Witness{"jug-map-v1": j, "refinement-v1": r, "clock-v1": c} {
		if err := Review(rule, w); err != nil {
			t.Fatal(err)
		}
		if Review(rule, record.Witness{States: slices.Delete(slices.Clone(w.States), 1, 2), Loop: w.Loop}) == nil {
			t.Fatal("skipped step", rule)
		}
		if Review(rule, record.Witness{States: w.States[:len(w.States)-1]}) == nil {
			t.Fatal("early stop", rule)
		}
	}
	r.States[1] = thread("start", "inc", "0")
	r.States[3] = thread("inc", "done", "1")
	if err := Review("refinement-v1", r); err != nil {
		t.Fatal("alternate interleaving", err)
	}
	r.States[4]["counter"] = "2"
	j.States[1]["contents"] = "[j1 |-> 0,j2 |-> 6]"
	if Review("refinement-v1", r) == nil || Review("jug-map-v1", j) == nil {
		t.Fatal("impossible move")
	}
	c.Loop = 1
	if Review("clock-v1", c) == nil {
		t.Fatal("backwards closing edge")
	}
	for _, now := range []string{"3", "4"} {
		if Review("clock-v1", record.Witness{Loop: 1, States: []record.State{clock("1", now, "0")}}) == nil {
			t.Fatal("no temporal failure")
		}
	}
	c.States[2]["extra"] = "0"
	if Review("clock-v1", c) == nil {
		t.Fatal("unexpected variable")
	}
}
func BenchmarkSurveyReplay(b *testing.B) {
	w := jugWitness()
	b.ReportAllocs()
	for b.Loop() {
		if err := Review("jug-map-v1", w); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkSurveyValues(b *testing.B) {
	text := `(r1 :> [votes |-> {yes,no}, msgs |-> <<[sender |-> r2, value |-> "ok"]>>] @@ r2 :> [votes |-> {}, msgs |-> <<>>])`
	b.ReportAllocs()
	for b.Loop() {
		if _, err := parse(text); err != nil {
			b.Fatal(err)
		}
	}
}
