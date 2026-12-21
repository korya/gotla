package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPlusCalFrontend(t *testing.T) {
	work := t.TempDir()
	fixture := func(name string) string {
		t.Helper()
		b, e := os.ReadFile(filepath.Join("../../testdata/pluscal", name))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	write := func(path, text string) {
		t.Helper()
		p := filepath.Join(work, path)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
	}
	var trees map[string][]string
	if e := json.Unmarshal([]byte(fixture("trees.json")), &trees); e != nil {
		t.Fatal(e)
	}
	tree := strings.Join(trees["Names"], "\n")
	generated := fixture("Names.expected.tla")
	row := translationTrial{Path: "Names.input.tla"}
	input := fixture(row.Path)
	for _, tc := range []struct{ tree, generated, want string }{
		{tree, generated, ""},
		{tree, strings.Replace(generated, "vars == << pc, v_, v >>", "vars == << pc, v, v_ >>", 1), "declarations:"},
		{tree, strings.Replace(generated, "right == Step", "right(self) == Step", 1), "declarations:"},
		{strings.Replace(tree, "Names", "Other", 1), generated, "algorithm name"},
		{strings.Replace(tree, "Step", "Other", 1), generated, "labels:"},
		{strings.Replace(tree, "unfair", "wf", 1), generated, "process fairness"},
		{tree, strings.Replace(generated, "changed to Step_", "changed to Other", 1), "renamed labels"},
	} {
		write("tree/AST.tla", tc.tree)
		write("fresh/Names.tla", tc.generated)
		got, e := compareAlgorithm(t.Context(), work, &row, input)
		if tc.want != "" {
			if e == nil || !strings.Contains(e.Error(), tc.want) {
				t.Errorf("want %q, got %v", tc.want, e)
			}
		} else if e != nil || !slices.Equal(got.Actions, []string{"Step_", "Step"}) {
			t.Fatalf("%v %v", got, e)
		}
	}
	row = translationTrial{Path: "MissingLabel.input.tla", Rejection: "goto to non-existent label at line 5, column 9"}
	bad := fixture(row.Path)
	if got, e := compareAlgorithm(t.Context(), work, &row, bad); e != nil || got.Diagnostic == "" {
		t.Fatal(got, e)
	}
	row.Rejection = "Missing label at line 5, column 9"
	if _, e := compareAlgorithm(t.Context(), work, &row, bad); e == nil {
		t.Error("accepted wrong reason")
	}
	row.Rejection = "goto to non-existent label at line 6, column 9"
	for _, src := range []string{bad, input} {
		if _, e := compareAlgorithm(t.Context(), work, &row, src); e == nil {
			t.Error("accepted incorrect rejection")
		}
	}
}
