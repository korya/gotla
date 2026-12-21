package scan

import (
	"context"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/source"
)

const sample = "Preamble\r\n---- MODULE M ----\r\n(* outer (* inner *) *)\nP == \"(* not a comment *)\" \\* tail\n====\r\ntrailing \" garbage"

func TestScan(t *testing.T) {
	f, _ := source.New("M", sample)
	tok, e := Scan(t.Context(), f, true)
	if e != nil || tok.Reconstruct() != sample || len(tok.Comments) != 2 || len(tok.Protected) != 2 || tok.Comments[0].Before != 4 || tok.Comments[1].Before != 7 || tok.Text(6) != `"(* not a comment *)"` {
		t.Fatal(e, tok)
	}
	for _, text := range []string{"(*", "\"a\n", `"\q"`} {
		f, _ = source.New("M", text)
		part, e := Scan(t.Context(), f, true)
		if e == nil || part.Reconstruct() != text {
			t.Fatal(text)
		}
	}
	f, _ = source.New("M", "\\* BEGIN TRANSLATION\nx == 1")
	tok, e = Scan(t.Context(), f, true)
	if e != nil || !tok.Ambiguous {
		t.Fatal(tok, e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := Scan(ctx, f, true); e == nil || e.Kind != "cancelled" {
		t.Fatal(e)
	}
}

func BenchmarkScan(b *testing.B) {
	f, _ := source.New("M", strings.Repeat("(* a (* b *) *)\nP == /\\ x = 2\n", 100))
	b.SetBytes(int64(len(f.Text)))
	for b.Loop() {
		tok, e := Scan(b.Context(), f, true)
		if e != nil || len(tok.Items) != 600 || len(tok.Comments) != 100 {
			b.Fatal(e, len(tok.Items))
		}
	}
}

func TestTranslationMarkers(t *testing.T) {
	for _, prefix := range []string{"\\* ", "\\** ", "\\***** ", "\\*  ", "\\**\t", "\\***"} {
		for _, sep := range []string{" ", "  ", "\t", ""} {
			region := prefix + "BEGIN" + sep + "TRANSLATION (legacy)\r\nGenerated==  2\r\n" + prefix + "END" + sep + "TRANSLATION"
			text := "---- MODULE M ----\nA==1\n" + region + "\nB==3\n===="
			f, _ := source.New("M", text)
			tok, e := Scan(t.Context(), f, true)
			if e != nil || tok.Ambiguous || len(tok.Protected) != 1 {
				t.Errorf("marker %q %q: %v %v", prefix, sep, tok.Protected, e)
				continue
			}
			r := tok.Protected[0]
			if text[r.Start:r.End] != region {
				t.Errorf("wrong region %q", text[r.Start:r.End])
			}
		}
	}
}

func TestMarkerLookalikes(t *testing.T) {
	text := "---- MODULE M ----\n(* nested (* \\** BEGIN TRANSLATION *) *)\nS == \"\\\\***** END TRANSLATION\"\n\\** BEGIN TEXT\n===="
	f, _ := source.New("M", text)
	tok, e := Scan(t.Context(), f, true)
	if e != nil || tok.Ambiguous || len(tok.Protected) != 0 {
		t.Fatal(e, tok.Protected)
	}
}
