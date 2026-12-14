package config

import (
	"testing"

	"github.com/korya/gotla/internal/source"
)

const sample = `CONSTANTS (* a (* b *) *) A = {1, "a b", V} B <- F
B <- [Base]G
SPECIFICATION Spec
INVARIANTS P Q
PROPERTIES R
CHECK_DEADLOCK FALSE`

func TestConfig(t *testing.T) {
	f, _ := source.New("Model.cfg", sample)
	c, e := Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Entries) != 8 || c.Entries[0].Value != `{1, "a b", V}` || c.Entries[2].Module != "Base" || c.Entries[2].Value != "G" || c.Entries[5].At.Text() != "Q" {
		t.Fatal(c.Entries)
	}
	for _, text := range []string{"INIT", "CONSTANT N", "CONSTANT V = {a,}", "CONSTANT V <- [A", "CONSTANT N =", "PROPERTY NEXT N", "CHECK_DEADLOCK yes", "UNKNOWN P", "(*", "VIEW F"} {
		f, _ = source.New("M.cfg", text)
		if _, e := Parse(t.Context(), f); e == nil || text == "VIEW F" && e.Kind != "unsupported" {
			t.Fatal(text, e)
		}
	}
}

func BenchmarkConfig(b *testing.B) {
	f, _ := source.New("M.cfg", sample)
	b.SetBytes(int64(len(sample)))
	for b.Loop() {
		c, e := Parse(b.Context(), f)
		if e != nil || len(c.Entries) != 8 {
			b.Fatal(e)
		}
	}
}
