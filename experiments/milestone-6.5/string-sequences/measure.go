//go:build ignore

// Run with absolute paths to the four executables and TLC jar.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

const config = "INIT Init\nNEXT Next\nINVARIANT Inv\n"
const header = "---- MODULE Text ----\nEXTENDS Naturals, TLC, Sequences\n"
const cycle = `VARIABLE x
Init == x=0
Next == x'=(x+1)%100001
`
const short = `VARIABLE x
Init == x=1000
Next == x'=1000+((x-999)%4096)
`
const digits = `Digits == IF x<10 THEN 1 ELSE IF x<100 THEN 2 ELSE IF x<1000 THEN 3 ELSE IF x<10000 THEN 4 ELSE IF x<100000 THEN 5 ELSE 6
`

type workload struct {
	name, body string
	count      int
	baseline   bool
}

func models() []workload {
	tuple := func(s string) string { return "<<" + strings.Repeat(s+",", 31) + s + ">>" }
	all := []workload{
		{"cycle", cycle + `Inv == x<100001`, 100001, true},
		{"tuplechain", cycle + `Inv == Len(<<x>> \o <<x>> \o <<x>>)=3`, 100001, true},
		{"tuple", cycle + `Inv == Append(<<1,2>>,x)[3]=x`, 100001, true},
		{"binary", cycle + digits + `Inv == Len("id" \o ToString(x))=2+Digits`, 100001, false},
		{"nested", cycle + digits + `Inv == Len("id" \o ToString(x) \o "!")=3+Digits`, 100001, false},
		{"association", cycle + `Inv == ("id" \o ToString(x)) \o "!" = "id" \o (ToString(x) \o "!")`, 100001, false},
		{"state", `VARIABLES x,s
Init == x=0 /\ s="0"
Next == x'=(x+1)%100001 /\ s'="" \o ToString((x+1)%100001)
Inv == s=ToString(x)`, 100001, false},
		{"filter", cycle + `Pick == IF x%2=0 THEN "a" ELSE "b"
Inv == SelectSeq("` + strings.Repeat("ab", 32) + `",LAMBDA c:c=Pick) = IF x%2=0 THEN ` + tuple(`"a"`) + ` ELSE ` + tuple(`"b"`), 100001, false},
		{"output", short + `RECURSIVE Fold(_,_)
Fold(F(_),n) == IF n=0 THEN "" ELSE Fold(F,n-1) \o F(n)
Letter(n) == IF x>=1000 THEN "x" ELSE "y"
Inv == PrintT(Fold(Letter,8))`, 4096, false},
	}
	for _, n := range []int{31, 191} {
		body := short + `Inv == (ToString(x)` + strings.Repeat(` \o "x"`, n) + `) = (ToString(x) \o "` + strings.Repeat("x", n) + `")`
		all = append(all, workload{fmt.Sprintf("chain%d", n+1), body, 4096, false})
	}
	return all
}

func main() {
	reverse := len(os.Args) == 7 && os.Args[6] == "-reverse"
	if !reverse && len(os.Args) != 6 {
		panic("usage: measure.go candidate base manyan java tla2tools.jar [-reverse]")
	}
	tools := []record.Tool{{Name: "gotla", Path: os.Args[1]}, {Name: "manyan", Path: os.Args[3]}, {Name: "tlc", Path: os.Args[5]}}
	for _, m := range models() {
		group := tools
		if m.baseline {
			group = append(group, record.Tool{Name: "gotla", Path: os.Args[2]})
		}
		for round := range 5 {
			for j := range group {
				index := (j + round) % len(group)
				if reverse {
					index = len(group) - 1 - index
				}
				tool := group[index]
				name := tool.Name
				if tool.Path == os.Args[2] {
					name = "base"
				}
				raw, err := trial(tool, m)
				if err != nil {
					if name == "manyan" && m.name == "filter" && raw.Exit == 75 && strings.Contains(raw.Stdout+raw.Stderr, "The first argument of SelectSeq should be a sequence") {
						fmt.Fprintf(os.Stderr, "manyan declined text filter in round %d\n", round+1)
						continue
					}
					fmt.Fprintf(os.Stderr, "%s %s round %d: %v %.300s %.200s\n", m.name, name, round+1, err, raw.Stdout, raw.Stderr)
					os.Exit(1)
				}
				if err := json.NewEncoder(os.Stdout).Encode(struct {
					Model, Tool    string
					Round          int
					CPU, Wall, RSS int64
				}{m.name, name, round + 1, int64(raw.CPUNS), int64(raw.WallNS), int64(raw.PeakBytes)}); err != nil {
					panic(err)
				}
			}
		}
	}
}

func trial(tool record.Tool, m workload) (record.Capture, error) {
	dir, err := os.MkdirTemp("", "gotla-text-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	for f, s := range map[string]string{"Text.tla": header + m.body + "\n====\n", "Text.cfg": config} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0600); err != nil {
			panic(err)
		}
	}
	c := record.Case{Root: "Text", Config: "Text.cfg", Checks: []string{"Inv", "deadlock"}, Directives: config, Files: map[string]record.File{"Text.cfg": {SHA256: record.Digest([]byte(config))}}}
	in, err := adapter.Prepare(c, tool, os.Args[4])
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw := runner.Run(ctx, in, dir, dir, os.Environ())
	result, err := adapter.Decode(c, tool.Name, raw)
	if err != nil || result.Kind != "pass" || result.Count != m.count || tool.Name == "gotla" && !slices.Equal(result.Completed, c.Checks) {
		return raw, fmt.Errorf("expected %d states and all checks, got %d (%s) %v", m.count, result.Count, result.Kind, err)
	}
	if m.name == "output" {
		var values []string
		if tool.Name == "gotla" {
			var r adapter.NativeResult
			if err := json.Unmarshal([]byte(raw.Stdout), &r); err != nil {
				return raw, err
			}
			values = r.Values
		} else {
			for line := range strings.SplitSeq(raw.Stdout, "\n") {
				if strings.HasPrefix(line, `"`) {
					values = append(values, line)
				}
			}
		}
		if len(values) != m.count || slices.ContainsFunc(values, func(s string) bool { return s != `"xxxxxxxx"` }) {
			return raw, fmt.Errorf("wrong event stream (%d events)", len(values))
		}
	}
	return raw, nil
}
