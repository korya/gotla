package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

// TestSafetyComparison is an opt-in developer experiment, separate from
// release measurement. See docs/development.md for the three build names.
func TestSafetyComparison(t *testing.T) {
	dir := os.Getenv("GOTLA_COMPARE")
	if dir == "" {
		t.Skip("set GOTLA_COMPARE to the directory of comparison builds")
	}
	if !filepath.IsAbs(dir) || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Fatal("requires an absolute path on macOS arm64")
	}
	t.Chdir("../..")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	base := session{base: filepath.Join(home, ".local/share/gotla"), timeout: 3 * time.Minute}
	if err := external(base.base); err != nil {
		t.Fatal(err)
	}
	var pins []record.Tool
	if err := corpus.Read("testdata/tools.json", &pins); err != nil {
		t.Fatal(err)
	}
	var pub corpus.Manifest
	if err := corpus.Read("testdata/suites/public.json", &pub); err != nil {
		t.Fatal(err)
	}
	manifest := os.Getenv("GOTLA_COMPARE_PRIVATE")
	base.run.Mode = "probe"
	base.run.Suite = "public"
	want := 1
	if manifest != "" {
		base.run.Suite = "full"
		want = 3
	}
	if err := base.selectCases(pub, manifest); err != nil {
		t.Fatal(err)
	}
	for _, c := range base.run.Cases {
		if !c.Workload || c.ID == "EWD840-EWD840" {
			continue
		}
		want--
		t.Run(c.ID, func(t *testing.T) { compareBuilds(t, base, c, dir, pins) })
	}
	if want != 0 {
		t.Fatal("unexpected safety workload selection")
	}
}

func compareBuilds(t *testing.T, base session, c record.Case, dir string, pins []record.Tool) {
	type series struct {
		session
		label, tool, dest string
	}
	runs := []series{{label: "base"}, {label: "without-membership"}, {label: "manyan"}, {label: "candidate"}}
	digests := map[string]bool{}
	for i := range runs {
		r := &runs[i]
		r.session = base
		r.run.Cases = []record.Case{c}
		r.tool = "manyan"
		if r.label != "manyan" {
			tool, err := binary(filepath.Join(dir, r.label))
			if err != nil {
				t.Fatal(err)
			}
			if digests[tool.SHA256] {
				t.Fatal("identical builds", r.label)
			}
			digests[tool.SHA256] = true
			r.tool, r.candidate = "gotla", tool
		}
		r.setup(pins)
		r.run.Timeout = r.timeout.String()
		dest, err := os.MkdirTemp(r.base, "safety-comparison-")
		if err != nil {
			t.Fatal(err)
		}
		r.dest = dest
		t.Log(r.label, dest)
	}
	for round := 1; round <= 5; round++ {
		for index := range runs {
			if round%2 == 0 {
				index = len(runs) - 1 - index
			}
			r := &runs[index]
			trial, err := r.one(t.Context(), r.dest, c, r.tool, round, runner.Run)
			if err != nil {
				t.Fatal(err)
			}
			if err := analyze(r.dest, r.run, c, &trial); err != nil {
				t.Fatal(r.label, round, err)
			}
			r.run.Trials = append(r.run.Trials, trial)
			if err := write(filepath.Join(r.dest, "probe.json"), r.run); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, r := range runs {
		s := compare.Summarize(r.run, c, r.tool)
		if s.Gap != "" || s.Valid != 5 {
			t.Fatal(r.label, s.Valid, s.Gap)
		}
		t.Logf("%s %.3f ms %.3f MiB", r.label, float64(s.Median.WallNS)/1e6, float64(s.Median.PeakBytes)/(1<<20))
	}
}
