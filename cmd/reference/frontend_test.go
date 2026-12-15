package main

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
)

func TestFrontend(t *testing.T) {
	t.Chdir("../..")
	cache := t.TempDir()
	bin := filepath.Join(cache, "gotla")
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/gotla").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if err := run(t.Context(), []string{"frontend", "-suite", "local", "-cache", cache, "-candidate", bin}); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(filepath.Join(cache, "frontend-*", "frontend.json"))
	if err != nil || len(names) != 1 {
		t.Fatal(names, err)
	}
	var report frontReport
	if err = corpus.Read(names[0], &report); err != nil || len(report.Trials) != 68 {
		t.Fatal(err, len(report.Trials))
	}
	for _, tcase := range report.Trials {
		if tcase.Gap != "" {
			t.Fatal(tcase.Gap)
		}
	}
	bad := record.Capture{Exit: 2, WallNS: 1, PeakBytes: 1, Stdout: `{"version":1,"outcome":"incomplete","cause":"unsupported:temporal"}`}
	tc := record.Case{ID: "Switch-Stutter", Checks: []string{"Termination", "deadlock"}}
	good := bad
	good.Stdout = `{"version":1,"outcome":"incomplete","cause":"unsupported:temporal","pending":["Termination","deadlock"]}`
	if _, err := checkProcess(tc, record.FrontFacts{}, record.Expectation{}, good); err != nil {
		t.Fatal(err)
	}
	if _, err := checkProcess(tc, record.FrontFacts{}, record.Expectation{}, bad); err == nil {
		t.Fatal("missing pending check")
	}
}
