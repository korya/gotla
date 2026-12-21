package pluscal

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestJavaTrees(t *testing.T) {
	var trees map[string][]string
	for _, name := range []string{"trees", "changed-trees"} {
		data, e := os.ReadFile("../../testdata/pluscal/" + name + ".json")
		if e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(data, &trees); e != nil {
			t.Fatal(e)
		}
	}
	if len(trees) != 8 {
		t.Fatal(len(trees))
	}
	for name, lines := range trees {
		t.Run(name, func(t *testing.T) {
			b := bindSource(t, loadFixture(t, name+".input"))
			tree, e := serialized(t.Context(), b)
			if e != nil || tree != strings.Join(lines, "\n") {
				t.Fatalf("tree mismatch %v\n%s", e, tree)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, e := AlgorithmChecksum(ctx, b); e == nil || e.Kind != "cancelled" {
				t.Fatal(e)
			}
		})
	}
}

// Pinned pcal.trans observations, including expression escapes and the
// distinction between whole-expression and nested macro substitutions.
func TestAlgorithmChecksum(t *testing.T) {
	for _, tc := range []struct{ body, crc string }{
		{"procedure F(){L:if(TRUE){call F();return} else return} {S:call F()}", "5ab39af9"},
		{"procedure F(a){L: if(a>0){call F(a-1);return} else return} {S:call F(1)}", "f33395d6"},
		{"procedure F(a){L: return} {S: if(TRUE){call F(1);goto Done} else skip}", "d6571651"},
		{"procedure F(a){L:return} procedure G(b) variable y=5; {R: if(b>0){call F(b);return} else return} {S:call G(1)}", "930a4c0f"},
		{"procedure F(a){L: return} procedure G(b){R:call F(b);B:return} fair process(p=1){S:call G(1)}", "8c90b1cc"},
		{"variable x=0; macro M(a){x:=a} {L:M(x+1)}", "3923bd05"},
		{"variable x=0; macro M(a){x:=a*2} {L:M(x+1)}", "e530581c"},
		{"variable x=0;{ L: x:=\"a\\\"b\"; B:skip }", "bf62616e"},
		{"variable x=0;{ L: x:=\"a\\\\b\"; B:skip }", "cfe69a27"},
		{"variable x=0; { L:with (i \\in {1,2},j=i+1){x:=j} }", "f7a3e4f2"},
		{"procedure F(){ L: call F(); return } {B: call F(); goto Done}", "97f1aad7"},
		{"variable x=0;{ L: either goto Done or x:=1; B:skip }", "c15a115e"},
		{"variable x=0; fair process (p \\in {1,2}) { L:+ x:=1; A:- goto L }", "a9e771d7"},
		{"procedure F(a) variable v=a; {L:return} fair process (P \\in {1,2}) {S:+ call F(2); R:- skip}", "f42e46d8"},
	} {
		g, e := Generate(t.Context(), file(t, module("{ "+tc.body+" }")))
		if e != nil || g.Checksum != tc.crc {
			t.Errorf("%s: %v %v", tc.body, g, e)
		}
	}
}

func BenchmarkChecksum(b *testing.B) {
	bound := bindSource(b, loadFixture(b, "Countdown.input"))
	for b.Loop() {
		if _, e := AlgorithmChecksum(b.Context(), bound); e != nil {
			b.Fatal(e)
		}
	}
}
