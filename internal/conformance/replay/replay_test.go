package replay

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

func TestWitnesses(t *testing.T) {
	load := func(name string, dst any) {
		b, err := os.ReadFile("../../../testdata/" + name + "/public.json")
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(b, dst); err != nil {
			t.Fatal(err)
		}
	}
	var suite struct{ Cases []record.Case }
	var expected map[string]record.Expectation
	load("suites", &suite)
	load("expected", &expected)
	checked := 0
	for _, c := range suite.Cases {
		e := expected[c.ID]
		if !e.Violation() && len(e.Differences) == 0 {
			continue
		}
		o := record.Observation{Fact: e.Fact, Trace: e.Example}
		if !o.Violation() {
			o.Fact = e.Differences["everystate"]
		}
		if err := Check(c, o); err != nil {
			t.Errorf("%s: %v", c.ID, err)
		}
		checked++
		o.Trace.States[len(o.Trace.States)-1] = nil
		if Check(c, o) == nil {
			t.Error("accepted corrupt final state", c.ID)
		}
		o.Trace = record.Witness{}
		if Check(c, o) == nil {
			t.Error("accepted missing witness", c.ID)
		}
	}
	if checked != 17 {
		t.Fatal("witness count", checked)
	}
}

func alternating() record.Witness {
	return record.Witness{States: []state{{"turn": "TRUE", "done": "FALSE"}, {"turn": "FALSE", "done": "FALSE"}}, Loop: 1}
}
func TestFairness(t *testing.T) {
	for _, tc := range []struct {
		config  string
		allowed bool
	}{
		{"BaseTRUE.cfg", true}, {"BaseFALSE.cfg", true}, {"WeakTRUE.cfg", false},
		{"WeakFALSE.cfg", true}, {"StrongTRUE.cfg", false}, {"StrongFALSE.cfg", false},
	} {
		w := alternating()
		if progress(tc.config, w) != tc.allowed {
			t.Error(tc.config)
		}
		w.States = append(w.States, w.States...)
		if progress(tc.config, w) != tc.allowed {
			t.Error("repeated cycle", tc.config)
		}
		w.Loop = 4
		if progress(tc.config, w) {
			t.Error("unfair clock")
		}
	}
}
func TestActorReplay(t *testing.T) {
	c := record.Case{Root: "Actors", Checks: []string{"Fair"}, Config: "Property.cfg"}
	o := record.Observation{Fact: record.Fact{Kind: "temporal", Property: "Fair"}, Trace: alternating()}
	if err := Check(c, o); err != nil {
		t.Fatal(err)
	}
	o.Trace.States = append(o.Trace.States, state{"turn": "FALSE", "done": "TRUE"})
	if Check(c, o) == nil {
		t.Fatal("closing edge undoes service")
	}
	o.Trace.Loop = 3
	if err := Check(c, o); err != nil {
		t.Fatal(err)
	}
	o.Trace.States = append(o.Trace.States, state{"turn": "TRUE", "done": "TRUE"})
	if Check(c, o) == nil {
		t.Fatal("fair cycle accepted as a violation")
	}
	c.Checks = []string{"Goal"}
	c.Config = "WeakTRUE.cfg"
	o.Property = "Goal"
	o.Trace = alternating()
	if Check(c, o) == nil {
		t.Fatal("accepted a cycle starving continuously enabled service")
	}
}

func BenchmarkReplay(b *testing.B) {
	w := alternating()
	for b.Loop() {
		if !progress("WeakFALSE.cfg", w) {
			b.Fatal("lost loop")
		}
	}
}

func TestDieHard(t *testing.T) {
	var w record.Witness
	for _, p := range []string{"00", "50", "23", "20", "02", "52", "43"} {
		w.States = append(w.States, record.State{"big": p[:1], "small": p[1:]})
	}
	if !DieHard(w) {
		t.Fatal("legal trace rejected")
	}
	for _, i := range []int{0, 3, 6} {
		old := w.States[i]["big"]
		w.States[i]["big"] = "1"
		if DieHard(w) {
			t.Fatal(i)
		}
		w.States[i]["big"] = old
	}
	w.Loop = 1
	if DieHard(w) {
		t.Fatal("finite trace has a loop")
	}
}
