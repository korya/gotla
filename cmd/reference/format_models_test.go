package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
	"github.com/korya/gotla/internal/testbinary"
)

// Reuse the reviewed verdicts and trace replay rules on formatted copies.
func TestFormattedModels(t *testing.T) {
	t.Chdir("../..")
	bin := testbinary.Candidate(t, "./cmd/gotla")
	tool, err := binary(bin)
	if err != nil {
		t.Fatal(err)
	}
	var pub corpus.Manifest
	if err := corpus.Read("testdata/suites/public.json", &pub); err != nil {
		t.Fatal(err)
	}
	s := session{base: t.TempDir()}
	s.run.Suite = "local"
	s.run.Mode = "accept"
	if err := s.selectCases(pub, ""); err != nil {
		t.Fatal(err)
	}
	scenarios, err := s.scenarios(tool)
	if err != nil {
		t.Fatal(err)
	}
	for _, sc := range scenarios[:len(s.run.Cases)] {
		t.Run(sc.model.ID, func(t *testing.T) {
			work := t.TempDir()
			if err := s.stageScenario(sc.model, work); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(work, "*.tla"))
			if err != nil || len(files) == 0 {
				t.Fatal(files, err)
			}
			env := []string{"PATH=/nonexistent", "HOME=.", "LC_ALL=C", "TZ=UTC"}
			for _, file := range files {
				before, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.CommandContext(t.Context(), bin, "fmt", file, "--write")
				cmd.Dir, cmd.Env = work, env
				out, err := cmd.CombinedOutput()
				if sc.expected.Kind == "syntax-error" && filepath.Base(file) == sc.model.Root+".tla" {
					after, readErr := os.ReadFile(file)
					if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 3 || readErr != nil || !bytes.Equal(before, after) {
						t.Fatalf("invalid source must be rejected unchanged: %v %s %v", err, out, readErr)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s: %v %s", file, err, out)
				}
			}
			raw := preserveProject(runner.Run)(t.Context(), record.Invocation{Path: bin, Args: sc.args}, work, t.TempDir(), env)
			if err := validateScenario(sc, raw); err != nil {
				t.Fatal(err)
			}
		})
	}
}
