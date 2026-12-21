//go:build ignore

// Replay each FourQueens witness using the reviewed transition rules.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
)

func read(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return data
}

func main() {
	if len(os.Args) != 2 {
		panic("expected paired results directory")
	}
	prefix := filepath.Join(os.Args[1], "13")
	if !strings.Contains(string(read(prefix+".json")), "N-Queens/QueensPluscal.toolbox/FourQueens/MC.cfg") {
		panic("wrong configuration")
	}
	for _, label := range []string{"tlc-java", "tlc-go", "gotla-java", "gotla-go"} {
		data := read(prefix + "-" + label + ".log")
		var w record.Witness
		if strings.HasPrefix(label, "tlc") {
			if !strings.Contains(string(data), "Error: Invariant NoSolutions is violated.") {
				panic(label)
			}
			trace, _, err := adapter.SurveyTrace(string(data))
			if err != nil {
				panic(err)
			}
			w = trace
		} else {
			var r adapter.NativeResult
			if err := json.Unmarshal(data, &r); err != nil {
				panic(err)
			}
			if r.Outcome != "violation" || r.Kind != "invariant" || r.Property != "NoSolutions" {
				panic(label)
			}
			w = r.Trace
		}
		if err := replay.Review("queens-pluscal-v1", w); err != nil {
			panic(err)
		}
		fmt.Println(label, len(w.States), "states replayed")
	}
}
