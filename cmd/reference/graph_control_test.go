package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

// Run only on temporary copies. A successful control cannot identify the
// random draws from an earlier survey or change its classification.
func graphControl(t *testing.T, cache string, files, libs map[string][]byte) {
	const module = "specifications/MisraReachability/MCReachabilityTest.tla"
	const generate = "experiments/milestone-6.5/qualification/graph_control.py"
	p := compat.Pair{Module: module, Config: sampledGraphs}
	tree := p.Tree(files, libs)
	var pins []record.Tool
	surveyRequire(t, corpus.Read("testdata/tools.json", &pins))
	tools := corpus.Tools(cache, pins)
	candidate, err := binary(os.Getenv("GOTLA_CANDIDATE"))
	surveyRequire(t, err)
	tools["gotla"] = candidate
	for _, name := range []string{"java", "tlc", "gotla"} {
		surveyRequire(t, verifyTool(tools, name))
	}
	for _, args := range [][]string{{generate}, {generate, "--emit"}} {
		data, err := exec.CommandContext(t.Context(), "python3", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, data)
		}
		if len(args) == 1 {
			t.Log(string(data))
			continue
		}
		const random = "RandomSuccSet == SuccSet2(RandomSuccCount)"
		src := string(tree[module])
		if strings.Count(src, random) != 1 || strings.Count(src, "ASSUME ") != 1 {
			t.Fatal("unexpected graph fixture")
		}
		tree[module] = []byte(strings.Replace(src, random, string(data), 1))
	}
	tree[p.Config] = []byte(string(tree[p.Config]) + "\nCONSTANTS n1=n1 n2=n2 n3=n3 n4=n4\n")
	src := string(tree[module])
	for _, n := range []int{130, 131} {
		// An incorrect size must fail even though this model generates zero states.
		tree[module] = []byte(strings.Replace(src, "ASSUME ", fmt.Sprintf("ASSUME Cardinality(SuccSet) = %d\nASSUME ", n), 1))
		for _, tool := range []struct{ side, stage string }{{"reference", "tlc"}, {"candidate", "check"}} {
			side := tool.side
			t.Run(fmt.Sprintf("%s/%d", side, n), func(t *testing.T) {
				s := survey{Side: side, Tools: tools, Trials: []observation{{Name: "control", Stage: tool.stage}}}
				surveyRequire(t, s.collectWithin(t.Context(), t.TempDir(), 0, p, tree, runner.Run, nil, 90*time.Second))
				raw := s.Trials[0].Raw
				if raw.Failure != "" || raw.Stderr != "" {
					t.Fatalf("%s %s", raw.Failure, raw.Stderr)
				}
				if n != 130 {
					var diag struct{ Kind string }
					if side == "candidate" && raw.Exit == 3 && json.Unmarshal([]byte(raw.Stdout), &diag) == nil && diag.Kind == "assumption" {
						return
					}
					if side == "reference" && raw.Exit == 10 && strings.Contains(raw.Stdout, "is false") && strings.Contains(raw.Stdout, "Assumption") {
						return
					}
					t.Fatalf("expected false assumption, exit %d: %s", raw.Exit, raw.Stdout)
				}
				var v compat.Verdict
				if side == "reference" {
					v = compat.Reference(raw)
				} else {
					v, _ = compat.Candidate(raw, []string{})
				}
				if v != (compat.Verdict{Kind: "pass", Count: "0"}) {
					t.Fatalf("%+v: %s", v, raw.Stdout)
				}
			})
		}
	}
}
