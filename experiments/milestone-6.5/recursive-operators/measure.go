//go:build ignore

// Run from the repository root with absolute paths to the four executables
// and the TLC jar. Each model uses the same cycle and an arithmetic oracle.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

const module = `---- MODULE Fold ----
EXTENDS Naturals
VARIABLE x
Init == x=0
Next == x'=(x+1)%%100001
%s
====
`
const sum = `RECURSIVE Sum(_, _)
Sum(F(_), n) == IF n=0 THEN 0 ELSE F(n)+Sum(F,n-1)
`
const config = "INIT Init\nNEXT Next\nINVARIANT Inv\n"

func main() {
	if len(os.Args) != 6 {
		panic("usage: measure.go candidate master manyan java tla2tools.jar")
	}
	tools := []record.Tool{{Name: "gotla", Path: os.Args[1]}, {Name: "manyan", Path: os.Args[3]}, {Name: "tlc", Path: os.Args[5]}}
	for _, m := range []struct{ name, body string }{
		{"named", sum + `Add(i)==i+x
Inv==Sum(Add,16)=136+16*x`},
		{"nested", sum + `Outer(i)==LET Add(j)==i+j+x IN Sum(Add,2)
Inv==Sum(Outer,3)=21+6*x`},
		{"multiple", `RECURSIVE Sum(_,_,_)
Sum(F(_),G(_,_),n)==IF n=0 THEN 0 ELSE F(n)+G(n,x)+Sum(F,G,n-1)
Id(i)==i
Add(i,j)==i+j
Inv==Sum(Id,Add,16)=272+16*x`},
		{"ordinary", `RECURSIVE Inner(_,_), Total(_)
Inner(i,n)==IF n=0 THEN 0 ELSE i+n+x+Inner(i,n-1)
Total(n)==IF n=0 THEN 0 ELSE Inner(n,2)+Total(n-1)
Inv==Total(3)=21+6*x`},
		{"cycle", "Inv==x<100001"},
	} {
		group := tools
		if m.name == "cycle" || m.name == "ordinary" {
			group = append(group, record.Tool{Name: "gotla", Path: os.Args[2]})
		}
		for round := range 5 {
			for j := range group {
				tool := group[(j+round)%len(group)]
				name := tool.Name
				if tool.Path == os.Args[2] {
					name = "master"
				}
				raw := trial(tool, m.body)
				if err := json.NewEncoder(os.Stdout).Encode(struct {
					Model, Tool string
					Round       int
					record.Capture
				}{m.name, name, round + 1, raw}); err != nil {
					panic(err)
				}
			}
		}
	}
}

func trial(tool record.Tool, body string) record.Capture {
	dir, err := os.MkdirTemp("", "gotla-recursion-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	for file, src := range map[string]string{"Fold.tla": fmt.Sprintf(module, body), "Fold.cfg": config} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(src), 0600); err != nil {
			panic(err)
		}
	}
	c := record.Case{Root: "Fold", Config: "Fold.cfg", Checks: []string{"Inv", "deadlock"}, Directives: config, Files: map[string]record.File{"Fold.cfg": {SHA256: record.Digest([]byte(config))}}}
	in, err := adapter.Prepare(c, tool, os.Args[4])
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw := runner.Run(ctx, in, dir, dir, os.Environ())
	result, err := adapter.Decode(c, tool.Name, raw)
	if err != nil || result.Kind != "pass" || result.Count != 100001 {
		panic(fmt.Sprintf("%s: %v %v %s %s", tool.Name, err, result, raw.Stdout, raw.Stderr))
	}
	return raw
}
