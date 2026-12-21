package testbinary

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type FormatCase struct {
	Name, Input, Expected string
}

// FormatCases pairs Name[.variant].input.tla with one reviewed Name.expected.tla.
func FormatCases(t testing.TB, dir string) []FormatCase {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	seen := map[string]string{}
	used := map[string]bool{}
	var cases []FormatCase
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".input.tla")
		if !ok {
			continue
		}
		base, _, _ := strings.Cut(name, ".")
		input := read(e.Name())
		if other, ok := seen[input]; ok {
			t.Fatalf("%s duplicates %s", name, other)
		}
		seen[input] = name
		expected := base + ".expected.tla"
		used[expected] = true
		cases = append(cases, FormatCase{name, input, read(expected)})
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".expected.tla") && !used[e.Name()] {
			t.Errorf("unused %s", e.Name())
		}
	}
	if len(cases) < 100 || len(used) < 60 {
		t.Errorf("only %d inputs and %d outputs", len(cases), len(used))
	}
	return cases
}
