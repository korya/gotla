package pluscal

import (
	"context"
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	src := loadFixture(t, "SwitchC.expected").Text
	for _, tc := range []struct{ name, text, algorithm, body string }{
		{"matching", src, "match", "match"},
		{"lexical failure", strings.Replace(src, "flag' = TRUE", "flag' = \"", 1), "match", "unverifiable"},
		{"prose before directive", strings.Replace(src, "(* --algorithm", "(* About --algorithm syntax\n--algorithm", 1), "match", "match"},
		{"crlf", strings.ReplaceAll(src, "\n", "\r\n"), "match", "match"},
		{"fairness", strings.Replace(src, "--algorithm", "--fair algorithm", 1), "match", "match"},
		{"source", strings.Replace(src, ":= TRUE", ":= FALSE", 1), "mismatch", "match"},
		{"saved", strings.Replace(src, "flag' = TRUE", "flag' = FALSE", 1), "match", "mismatch"},
		{"unsupported", strings.Replace(src, "flag := TRUE", "bad() ", 1), "unverifiable", "match"},
		{"unknown options", "\\* PlusCal options (custom)\n" + src, "unverifiable", "match"},
		{"damaged metadata", strings.Replace(src, "2dda068", "bad!", 1), "unverifiable", "match"},
		{"disabled", strings.Replace(src, "= \"d625d7e3\"", "\\in STRING", 1), "match", "unverifiable"},
		{"legacy", strings.Replace(src, "\\* BEGIN TRANSLATION", "\\*****BEGINTRANSLATION", 1), "match", "match"},
		{"missing", loadFixture(t, "SwitchC.input").Text, "unverifiable", "missing"},
		{"empty", strings.TrimSuffix(module("{ {skip} }"), "====") + "\\* BEGIN TRANSLATION\n\\* END TRANSLATION\n====", "unverifiable", "missing"},
		{"malformed with saved", strings.Replace(src, ":= TRUE", ":= ", 1), "unverifiable", "match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := file(t, tc.text)
			found, e := Inspect(t.Context(), f)
			if e != nil || len(found) != 1 || found[0].Algorithm != tc.algorithm || found[0].Body != tc.body || found[0].At.File != f {
				t.Fatalf("want %s/%s, got %+v %v", tc.algorithm, tc.body, found, e)
			}
		})
	}
	for _, text := range []string{"", "\\* --algorithm A { {skip} }", "(* Text about --algorithm syntax *)", "(* (* --algorithm Nested { {skip} } *) *)", "X == \"--algorithm Fake\"", "(* \\* --algorithm A { {skip} }\n*)"} {
		if found, e := Inspect(t.Context(), file(t, "---- MODULE M ----\n"+text+"\n====")); e != nil || len(found) != 0 {
			t.Fatal(text, found, e)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := Inspect(ctx, file(t, src)); e == nil || e.Kind != "cancelled" {
		t.Fatal(e)
	}
}

func BenchmarkInspectPlain(b *testing.B) {
	f := file(b, "---- MODULE M ----\n"+strings.Repeat("\\* explanatory text\n", 200)+"====")
	for b.Loop() {
		if got, e := Inspect(b.Context(), f); e != nil || len(got) != 0 {
			b.Fatal(got, e)
		}
	}
}

func BenchmarkInspectSaved(b *testing.B) {
	f := loadFixture(b, "Countdown.expected")
	for b.Loop() {
		if got, e := Inspect(b.Context(), f); e != nil || len(got) != 1 || got[0].Algorithm != "match" {
			b.Fatal(got, e)
		}
	}
}
