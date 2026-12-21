package translation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func sample(t testing.TB, name string) string {
	t.Helper()
	b, e := os.ReadFile("../../../testdata/pluscal/" + name)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}

func TestReferenceBlocks(t *testing.T) {
	src := sample(t, "SwitchP.expected.tla")
	b, e := Extract(src)
	if e != nil || b.ValidateFresh() != nil || b.Algorithm != "2dda068" || b.Translation != "d625d7e3" || b.Before+b.After != sample(t, "SwitchP.input.tla") {
		t.Fatal(e, b)
	}
	for _, s := range []string{src, strings.ReplaceAll(src, "\n", "\r\n"), strings.ReplaceAll(src, "\\* ", "\\*****\t")} {
		v, e := Extract(s)
		if e != nil || v.Body != b.Body || v.ValidateFresh() != nil {
			t.Fatal(e, v)
		}
	}
	for _, s := range []string{b.Before, b.Header, b.Footer + b.Header, src + src, strings.Replace(src, "2dda068", "?", 1)} {
		if _, e := Extract(s); e == nil {
			t.Error("accepted malformed reference", s)
		}
	}
	for _, s := range []string{strings.Replace(src, "flag' = TRUE", "flag' = FALSE", 1), strings.Replace(src, b.Header, "\\** BEGIN TRANSLATION\n", 1)} {
		bad, e := Extract(s)
		if e != nil || bad.ValidateFresh() == nil {
			t.Error("accepted invalid fresh output", bad, e)
		}
	}
	// CRC32 cannot detect every edit. Keep exact body comparisons too.
	if (Block{Body: "\\* note\nA==1\n"}).BodyChecksum() != (Block{Body: "\\* noteA==1\n"}).BodyChecksum() {
		t.Fatal("line joining changed")
	}
}

func TestRawTree(t *testing.T) {
	const tree = "[type |-> 1]"
	const wrapper = "---- MODULE AST ----\nast == \n" + tree + "\n==========================\n"
	if s, e := RawTree(wrapper); e != nil || s != tree {
		t.Fatal(s, e)
	}
	for _, s := range []string{"", tree, strings.TrimSpace(wrapper), strings.Replace(wrapper, tree, "x", 1)} {
		if _, e := RawTree(s); e == nil {
			t.Fatal("accepted incomplete export")
		}
	}
	var trees map[string][]string
	if err := json.Unmarshal([]byte(sample(t, "trees.json")), &trees); err != nil {
		t.Fatal(err)
	}
	if len(trees) != 8 {
		t.Fatal("unexpected tree count", len(trees))
	}
	var changed map[string][]string
	if err := json.Unmarshal([]byte(sample(t, "changed-trees.json")), &changed); err != nil {
		t.Fatal(err)
	}
	blocks := map[string]Block{}
	for name, lines := range trees {
		b, e := Extract(sample(t, name+".expected.tla"))
		if e != nil || b.ValidateFresh() != nil || b.Before+b.After != sample(t, name+".input.tla") {
			t.Fatal(name, e)
		}
		raw := strings.Join(lines, "\n")
		if (Checksum(raw) != b.Algorithm) != (name == "Names" || name == "Countdown") {
			t.Errorf("unexpected raw tree result for %s", name)
		}
		final := raw
		if lines, ok := changed[name]; ok {
			final = strings.Join(lines, "\n")
		}
		if Checksum(final) != b.Algorithm {
			t.Errorf("%s: final tree does not reproduce the Java marker", name)
		}
		if name == "Names" {
			// Only the left process is renamed. Both its declaration and its
			// assignment change. The right process keeps the original names.
			left, right, found := strings.Cut(raw, "[name   |-> \"right\"")
			left = strings.NewReplacer("\"v\"", "\"v_\"", "\"Step\"", "\"Step_\"").Replace(left)
			if !found || Checksum(left+"[name   |-> \"right\""+right) != b.Algorithm {
				t.Fatal("rename no longer explains the checksum")
			}
		}
		blocks[name] = b
	}
	p, c, f := blocks["SwitchP"], blocks["SwitchC"], blocks["FairSwitch"]
	if p.Body != c.Body || p.Algorithm != c.Algorithm || c.Algorithm != f.Algorithm || c.Body == f.Body || !strings.Contains(f.Body, "WF_vars(Next)") {
		t.Fatal("syntax or fairness control failed")
	}
}

func BenchmarkExtract(b *testing.B) {
	s := sample(b, "Countdown.expected.tla")
	for b.Loop() {
		block, e := Extract(s)
		if e != nil || block.ValidateFresh() != nil {
			b.Fatal(e)
		}
	}
}
