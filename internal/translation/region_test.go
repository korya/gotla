package translation

import (
	"strings"
	"testing"

	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

const comment = "(* --algorithm A { {skip} } *)"

func sample(t testing.TB, src string) (*syntax.Tree, source.Span) {
	t.Helper()
	f, e := source.New("M.tla", "---- MODULE M ----\n"+src+"\n====")
	if e != nil {
		t.Fatal(e)
	}
	tree, e := parser.Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	i := uint32(strings.Index(f.Text, comment))
	return tree, f.At(i, i+uint32(len(comment)))
}

func TestMetadata(t *testing.T) {
	if BodyChecksum("123\r\n456\n789") != "cbf43926" {
		t.Fatal("line breaks changed CRC")
	}
	for _, tc := range []struct{ original, want string }{
		{"", ""}, {" (legacy)", " (legacy)"},
		{" (chksum(pcal) = \"0\" /\\ chksum(tla) = \"BAD\")", " (chksum(pcal) = \"1234\" /\\ chksum(tla) = \"cbf43926\")"},
		{" (checksum(TLA+) = \"ab\" /\\ Checksum(PlusCal) \\in STRING)", " (checksum(TLA+) = \"cbf43926\" /\\ Checksum(PlusCal) \\in STRING)"},
		{" (chksum(pcal) \\in STRING /\\ chksum(tla) \\in STRING)", " (chksum(pcal) \\in STRING /\\ chksum(tla) \\in STRING)"},
		{" (chksum(pcal)=\"ABCD\")", " (chksum(pcal)=\"1234\")"},
	} {
		head := "\\****BEGIN\tTRANSLATION"
		r, e := Locate(sample(t, comment+"\r\n "+head+tc.original+"\r\nX==1\r\n  \\** END TRANSLATION"))
		if e != nil || r.Body.Text() != "X==1\r\n" {
			t.Fatal(e, r)
		}
		if x := r.Replacement("123456789", "1234"); x != head+tc.want+"\r\n123456789" {
			t.Errorf("%q", x)
		}
	}
}

func TestUnsafeRegions(t *testing.T) {
	const begin = "\\* BEGIN TRANSLATION"
	const end = "\\* END TRANSLATION"
	pair := begin + "\n" + end
	for _, s := range []string{
		comment + "\n" + begin, comment + "\n" + end, pair + "\n" + comment,
		comment + "\n" + pair + "\n" + pair, comment + "\nX==1 " + pair,
		comment + "\n" + begin + "S\n" + end,
		comment + "\n" + begin + " (chksum(pcal) = \"gg\")\n" + end,
		comment + "\n" + begin + " (chksum(tla)=\"a\" /\\ chksum(tla)=\"b\")\n" + end,
		comment + "\n---- MODULE Nested ----\n" + pair + "\n====",
		comment + "\nX == \n" + begin + "\n1\n" + end,
	} {
		if _, e := Locate(sample(t, s)); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func BenchmarkLocate(b *testing.B) {
	tree, at := sample(b, comment+"\n\\* BEGIN TRANSLATION (chksum(pcal) = \"aa\" /\\ chksum(tla) = \"bb\")\nX==1\n\\* END TRANSLATION")
	for b.Loop() {
		if _, e := Locate(tree, at); e != nil {
			b.Fatal(e)
		}
	}
}
