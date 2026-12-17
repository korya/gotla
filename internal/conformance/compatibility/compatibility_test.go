package compatibility

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/korya/gotla/internal/conformance/record"
)

func manifests() map[string][]byte {
	files := map[string][]byte{}
	for _, project := range []string{"a", "b"} {
		base := "specifications/" + project + "/"
		files[base+"manifest.json"] = []byte(strings.ReplaceAll("{\"modules\":[{\"path\":\"#X.tla\",\"models\":[{\"path\":\"#Y.cfg\",\"mode\":\"exhaustive search\"},{\"path\":\"#Z.cfg\",\"mode\":\"exhaustive search\"},{\"path\":\"#S.cfg\",\"mode\":\"symbolic\"}]}]}", "#", base))
		files[base+"X.tla"] = []byte("local")
		files[base+"Y.cfg"] = nil
		files[base+"sub/helper.tla"] = nil
	}
	return files
}
func TestCatalog(t *testing.T) {
	files := manifests()
	inv, err := Discover(files)
	if err != nil || len(inv.Pairs) != 4 || inv.Pairs[0].Gap != "" || inv.Pairs[1].Gap == "" || len(inv.Excluded) != 2 || len(inv.Unmatched) != 2 {
		t.Fatal(inv, err)
	}
	tree := inv.Pairs[0].Tree(files, map[string][]byte{"X.tla": []byte("shadow"), "L.tla": nil})
	if len(tree) != 4 || string(tree[inv.Pairs[0].Module]) != "local" {
		t.Fatal(tree)
	}
	const name = "specifications/a/manifest.json"
	for _, bad := range []string{"Y.cfg", "../z.cfg", "/z.cfg", "z|.cfg", "a\\b.cfg"} {
		files := manifests()
		files[name] = []byte(strings.Replace(string(files[name]), "Z.cfg", bad, 1))
		if _, err := Discover(files); err == nil {
			t.Fatal(bad)
		}
	}
	fs := fstest.MapFS{"X.tla": &fstest.MapFile{Data: []byte("text")}}
	pins := map[string]string{"X.tla": record.Digest([]byte("text"))}
	if _, err := Load(fs, pins, true); err != nil {
		t.Fatal(err)
	}
	fs["X.tla"].Data = nil
	if _, err := Load(fs, pins, true); err == nil {
		t.Fatal("ignored digest")
	}
}

const success = "Model checking completed. No error has been found.\n4 states generated, 2 distinct states found, 0 states left on queue.\nFinished in 01s"
const pass = "{\"version\":1,\"outcome\":\"pass\",\"count\":2,\"exhaustive\":true,\"completed\":[\"deadlock\",\"@deadlock\"],\"pending\":[]}"

func TestProtocols(t *testing.T) {
	if v := Reference(record.Capture{Stdout: success}); v.Count != "2" {
		t.Fatal(v)
	}
	for _, bad := range []record.Capture{{Exit: 1, Stdout: success}, {Stdout: success + "\nError: failed"}, {Stdout: success + "\n" + success}, {Stdout: "skipped\n" + success}, {Stdout: success, Failure: "context deadline exceeded"}} {
		if Reference(bad).Gap == "" {
			t.Fatal(bad)
		}
	}
	checks := []string{"deadlock", "@deadlock"}
	for _, bad := range []string{strings.Replace(pass, "\"count\":2,", "", 1), strings.Replace(pass, "@deadlock", "deadlock", 1), strings.Replace(pass, "@deadlock", "missing", 1), strings.Replace(pass, "true", "false", 1), strings.Replace(pass, "version\":1", "version\":2", 1)} {
		if v, _ := Candidate(record.Capture{Stdout: bad}, checks); v.Gap == "" {
			t.Fatal(bad)
		}
	}
	if v, o := Candidate(record.Capture{Stdout: strings.Replace(pass, "2,", "0,\"values\":[\"a\",\"b\",\"a\"],", 1)}, checks); v.Count != "0" || strings.Join(o.Values, "") != "aba" {
		t.Fatal(v, o)
	}
	const temporal = "{\"version\":1,\"outcome\":\"violation\",\"kind\":\"temporal\",\"property\":\"P\",\"completed\":[\"P\"],\"pending\":[],\"trace\":{\"loop\":1,\"states\":[{\"x\":\"1\"}],\"steps\":[{\"file\":\"M.tla\",\"line\":2,\"column\":1,\"action\":\"Init\"}]}}"
	for i, s := range []string{temporal, strings.Replace(temporal, "loop\":1", "loop\":2", 1), strings.Replace(temporal, "line\":2", "line\":0", 1)} {
		v, _ := Candidate(record.Capture{Exit: 1, Stdout: s}, []string{"P"})
		if (v.Kind == "temporal") != (i == 0) {
			t.Fatal(v)
		}
	}
}

func TestDecisions(t *testing.T) {
	pass := Verdict{Kind: "pass", Count: "2"}
	a := Trial{TLC: pass, Gotla: pass, SANY: true, Validation: Verdict{Kind: "validated"}, Review: "verified"}
	for _, tc := range []struct {
		edit func(*Trial)
		want string
	}{
		{func(b *Trial) {}, Verified},
		{func(b *Trial) { b.TLC.Gap = "timeout" }, ReferenceGap},
		{func(b *Trial) { b.TLC.Count = "3" }, ReferenceGap},
		{func(b *Trial) { b.Values = []string{"a", "a"} }, Discrepancy},
		{func(b *Trial) { b.Gotla.Count = "3" }, Discrepancy},
		{func(b *Trial) { b.Review = "" }, Agreement},
		{func(b *Trial) { b.SANY = false }, Agreement},
	} {
		b := a
		tc.edit(&b)
		if got := Compare(a, b); got.Class != tc.want {
			t.Fatal(got)
		}
	}
	a.Gotla = Verdict{Kind: "invariant", Property: "P"}
	if Compare(a, a).Class != Discrepancy {
		t.Fatal("false pass")
	}
	a.Gotla = Verdict{Gap: "unsupported"}
	if Compare(a, a).Class != CandidateGap {
		t.Fatal("false match")
	}
}
func BenchmarkScore(b *testing.B) {
	for b.Loop() {
		v, _ := Candidate(record.Capture{Stdout: pass}, []string{"deadlock", "@deadlock"})
		a := Trial{TLC: Reference(record.Capture{Stdout: success}), Gotla: v, SANY: true, Validation: Verdict{Kind: "validated"}}
		if Compare(a, a).Class != Agreement {
			b.Fatal(a)
		}
	}
}
