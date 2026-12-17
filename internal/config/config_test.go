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
ALIAS Display
CHECK_DEADLOCK FALSE`

func TestConfig(t *testing.T) {
	f, _ := source.New("Model.cfg", sample)
	c, e := Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Entries) != 9 || c.Entries[7].Name != "Display" || c.Entries[0].Value != `{1, "a b", V}` || c.Entries[2].Module != "Base" || c.Entries[2].Value != "G" || c.Entries[5].At.Text() != "Q" {
		t.Fatal(c.Entries)
	}
	set := c.Entries[0].Literal
	if set == nil || len(set.Items) != 3 || set.Items[0].Text != "1" || set.Items[1].Text != `"a b"` || set.Items[2].Text != "V" || c.Entries[1].Literal != nil {
		t.Fatal(set)
	}
	f, _ = source.New("nested.cfg", `CONSTANT X = {{1,2},{},TRUE,"TRUE"}`)
	nested, err := Parse(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	items := nested.Entries[0].Literal.Items
	if len(items) != 4 || items[0].Items[1].Text != "2" || items[1].Text != "" || items[2].Text != "TRUE" || items[3].Text != `"TRUE"` {
		t.Fatal(items)
	}
	f, _ = source.New("empty.cfg", "PROPERTIES\n\\* Disabled\nCHECK_DEADLOCK FALSE\nINVARIANTS")
	empty, err := Parse(t.Context(), f)
	if err != nil || len(empty.Entries) != 1 || empty.Entries[0].Name != "FALSE" {
		t.Fatal(empty, err)
	}
	f, _ = source.New("sym.cfg", "SYMMETRY Sym\nSPECIFICATION Spec")
	sym, err := Parse(t.Context(), f)
	if err != nil || len(sym.Entries) != 2 || sym.Entries[0].Directive != "SYMMETRY" || sym.Entries[0].Name != "Sym" {
		t.Fatal(sym, err)
	}
	for _, text := range []string{"SYMMETRY", "SYMMETRY X Y", "SYMMETRY NEXT N", "INIT", "CONSTANT N", "CONSTANT V = {a,}", "CONSTANT V <- [A", "CONSTANT N =", "PROPERTY , N", "CHECK_DEADLOCK yes", "UNKNOWN P", "(*", "VIEW", "VIEW X Y", "ALIAS", "ALIAS A B", "ALIAS NEXT N"} {
		f, _ = source.New("M.cfg", text)
		if _, e := Parse(t.Context(), f); e == nil {
			t.Fatal(text, e)
		}
	}
}

func BenchmarkConfig(b *testing.B) {
	f, _ := source.New("M.cfg", sample)
	b.SetBytes(int64(len(sample)))
	for b.Loop() {
		c, e := Parse(b.Context(), f)
		if e != nil || len(c.Entries) != 9 {
			b.Fatal(c, e)
		}
	}
}
