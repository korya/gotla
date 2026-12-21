// Package archtest checks actual imports from the module root, including
// dependencies reachable only through external test packages.
package archtest

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type rule struct{ Allow, TestAllow []string }
type node struct {
	owner   string
	imports []string
	test    bool
}

type graph map[string]node

func load(t *testing.T, root, module string, tests bool) graph {
	t.Helper()
	args := []string{"list", "-deps", "-json=Name,ImportPath,Imports,ForTest"}
	if tests {
		args = append(args, "-test")
	}
	cmd := exec.Command("go", append(args, "./...")...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s", err, stderr.String())
	}
	g := graph{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var p struct {
			ImportPath, ForTest, Name string
			Imports                   []string
		}
		if err := decoder.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(p.ImportPath, module+"/") {
			continue
		}
		// ForTest identifies the test binary, not the original package.
		path, _, _ := strings.Cut(p.ImportPath, " [")
		if p.Name == "main" && strings.HasSuffix(path, ".test") {
			continue
		}
		test := p.ForTest != "" && (path == p.ForTest || path == p.ForTest+"_test")
		if test {
			path = p.ForTest
		}
		g[p.ImportPath] = node{strings.TrimPrefix(path, module+"/"), p.Imports, test}
	}
	if len(g) == 0 {
		t.Fatal("empty import graph")
	}
	return g
}

// Breadth-first traversal keeps the shortest path from each package to each
// prohibited dependency. Check the whole path against the source's policy.
func violations(g graph, rules map[string]rule) []string {
	var problems []string
	for start, n := range g {
		rule, ok := rules[n.owner]
		if !ok {
			problems = append(problems, "unclassified package "+n.owner)
			continue
		}
		visited := map[string]bool{start: true}
		queue := [][]string{{start}}
		for len(queue) > 0 {
			path := queue[0]
			queue = queue[1:]
			for _, child := range g[path[len(path)-1]].imports {
				target, ok := g[child]
				if !ok || visited[child] {
					continue
				}
				visited[child] = true
				next := append(slices.Clip(path), child)
				if target.owner != n.owner && !slices.Contains(rule.Allow, target.owner) && !(n.test && slices.Contains(rule.TestAllow, target.owner)) {
					names := make([]string, len(next))
					for i, id := range next {
						names[i] = g[id].owner
					}
					problems = append(problems, strings.Join(names, " -> "))
				}
				queue = append(queue, next)
			}
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

func TestBoundaries(t *testing.T) {
	data, err := os.ReadFile("packages.json")
	if err != nil {
		t.Fatal(err)
	}
	var rules map[string]rule
	if err = json.Unmarshal(data, &rules); err != nil {
		t.Fatal(err)
	}
	for _, tests := range []bool{false, true} {
		g := load(t, filepath.Join("..", ".."), "github.com/korya/gotla", tests)
		for _, failure := range violations(g, rules) {
			t.Errorf("test imports=%t: %s", tests, failure)
		}
	}
}

var fixtureRules = map[string]rule{
	"format": {Allow: []string{"helper"}}, "helper": {Allow: []string{"cli"}}, "cli": {}, "search": {}, "store": {},
}

func TestForbiddenPaths(t *testing.T) {
	for _, tests := range []bool{false, true} {
		g := load(t, "testdata/violation", "example.org/violation", tests)
		got := violations(g, fixtureRules)
		want := []string{"format -> helper -> cli", "search -> store"}
		if tests {
			want = append(want, "format -> store")
			slices.Sort(want)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("test imports=%t: %v, want %v", tests, got, want)
		}
		t.Logf("rejected paths (test imports=%t): %v", tests, got)
	}
	if len(violations(graph{"new": {owner: "new"}}, fixtureRules)) != 1 {
		t.Fatal("accepted unclassified package")
	}
}

func BenchmarkPaths(b *testing.B) {
	g := graph{"format": {"format", []string{"helper"}, false}, "helper": {"helper", []string{"cli"}, false}, "cli": {owner: "cli"}}
	for b.Loop() {
		if len(violations(g, fixtureRules)) != 1 {
			b.Fatal("path lost")
		}
	}
}

func TestProductIsolation(t *testing.T) {
	data, err := os.ReadFile("packages.json")
	if err != nil {
		t.Fatal(err)
	}
	var rules map[string]rule
	if err = json.Unmarshal(data, &rules); err != nil {
		t.Fatal(err)
	}
	for _, engine := range []string{"internal/pluscal", "internal/parser", "internal/config", "internal/resolve", "internal/bind", "cmd/gotla"} {
		const bridge = "internal/conformance/frontend"
		g := graph{engine: {owner: engine, imports: []string{bridge}}, bridge: {owner: bridge}}
		if len(violations(g, rules)) == 0 {
			t.Fatalf("allowed %s to import the comparison driver", engine)
		}
	}
}

func TestCheckerIsolation(t *testing.T) {
	data, err := os.ReadFile("packages.json")
	if err != nil {
		t.Fatal(err)
	}
	var rules map[string]rule
	if err := json.Unmarshal(data, &rules); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{
		{"format", "cli"}, {"format", "parser"}, {"layout", "syntax"}, {"verify", "format"}, {"app/formatfile", "files"}, {"cli", "format"},
		{"search", "temporal"}, {"temporal", "search"}, {"temporal", "eval"}, {"temporal", "store"},
		{"temporal", "cli"}, {"temporal", "conformance/replay"}, {"app/check", "temporal"},
		{"search", "store"},
		{"search", "eval"},
		{"eval", "compile"},
		{"eval", "optimize"},
		{"optimize", "eval"},
		{"optimize", "search"},
		{"optimize", "store"},
		{"optimize", "parser"},
		{"optimize", "cli"},
		{"optimize", "conformance/compare"},
		{"program", "resolved"},
		{"app/check", "search"},
		{"report", "program"},
		{"trace", "store"},
		{"compile", "parser"},
		{"cli", "eval"},
		{"eval", "report"},
		{"value", "store"},
		{"store", "eval"},
		{"result", "report"},
	} {
		a, b := "internal/"+pair[0], "internal/"+pair[1]
		g := graph{a: {owner: a, imports: []string{b}}, b: {owner: b}}
		if len(violations(g, rules)) == 0 {
			t.Fatal(a, b)
		}
	}
}
