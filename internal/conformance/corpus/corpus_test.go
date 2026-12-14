package corpus

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

func public(t testing.TB) Manifest {
	t.Helper()
	var m Manifest
	if err := Read("../../../testdata/suites/public.json", &m); err != nil {
		t.Fatal(err)
	}
	if err := Read("../../../testdata/expected/public.json", &m.Expected); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestManifest(t *testing.T) {
	m := public(t)
	cases, err := m.Resolve()
	if err != nil || len(cases) != PublicCases {
		t.Fatal(len(cases), err)
	}
	for _, c := range cases {
		if !c.Workload {
			if err := Stage(c, "../../../testdata/models", "", ""); err != nil {
				t.Fatal(err)
			}
		} else if c.Root == "MCPaxos" {
			for _, name := range []string{"TLAPS.tla", "Paxos.tla", "Functions.tla", "Folds.tla", "Consensus.tla"} {
				if _, ok := c.Files[name]; !ok {
					t.Errorf("missing dependency %s", name)
				}
			}
		}
	}
	for _, change := range []func(*Manifest){
		func(m *Manifest) { m.Cases[0].ID = m.Cases[1].ID },
		func(m *Manifest) { m.Cases[0].Root = m.Cases[1].Root },
		func(m *Manifest) { delete(m.Files, "TLAPS.tla") },
		func(m *Manifest) { m.Cases[0].Config = "../test.cfg" },
		func(m *Manifest) { delete(m.Expected, m.Cases[0].ID) },
		func(m *Manifest) { m.Cases = nil },
	} {
		n := Manifest{Cases: slices.Clone(m.Cases), Expected: maps.Clone(m.Expected), Files: maps.Clone(m.Files)}
		change(&n)
		if _, err := n.Resolve(); err == nil {
			t.Fatal("accepted broken manifest")
		}
	}
}

func TestStage(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	bytes := []byte("module\n")
	file := filepath.Join(src, "M.tla")
	if err := os.WriteFile(file, bytes, 0600); err != nil {
		t.Fatal(err)
	}
	c := record.Case{Files: map[string]record.File{"M.tla": {SHA256: record.Digest(bytes)}}}
	if err := Stage(c, src, "", dest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "M.tla"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Stage(c, src, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if Stage(c, src, "", "") == nil {
		t.Fatal("missed changed source")
	}
}

func BenchmarkResolve(b *testing.B) {
	m := public(b)
	for b.Loop() {
		cases, err := m.Resolve()
		if err != nil || len(cases) != PublicCases {
			b.Fatal(err)
		}
	}
}
