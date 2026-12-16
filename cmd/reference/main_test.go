package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

func TestProcessContract(t *testing.T) {
	fake := func(_ context.Context, in record.Invocation, dir, logs string, env []string) record.Capture {
		if _, err := os.Stat(filepath.Join(dir, "M.tla")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "M.tla"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		return record.Capture{Exit: 0, Stdout: "model\n"}
	}
	for _, start := range []process{fake, runner.Run} {
		src, logs := t.TempDir(), t.TempDir()
		path := filepath.Join(src, "M.tla")
		data := []byte("model\n")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		c := record.Case{Files: map[string]record.File{"M.tla": {SHA256: record.Digest(data)}}}
		in := record.Invocation{Path: "/bin/cat", Args: []string{"M.tla"}}
		result, err := execute(t.Context(), time.Second, c, in, logs, src, "", nil, start)
		if err != nil || result.Exit != 0 || result.Stdout != "model\n" {
			t.Fatal(result, err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != string(data) {
			t.Fatal("source changed", err)
		}
		if dirs, _ := filepath.Glob(filepath.Join(logs, "work-*")); len(dirs) != 0 {
			t.Fatal("scratch data retained")
		}
	}
}

func TestReportRejectsIncomplete(t *testing.T) {
	d := t.TempDir()
	if err := write(filepath.Join(d, "run.json"), record.Run{Version: record.Schema, Suite: "full", Mode: "measure"}); err != nil {
		t.Fatal(err)
	}
	if regenerate(d) == nil {
		t.Fatal("empty suite passed")
	}
	// On macOS the same checkout can be reached through /tmp and /private/tmp.
	link := filepath.Join(t.TempDir(), "checkout")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(cwd, link); err != nil {
		t.Fatal(err)
	}
	if external(link) == nil {
		t.Fatal("accepted link to checkout")
	}
	if external(".") == nil {
		t.Fatal("accepted checkout for private files")
	}
}

// Exercise the entire report path with recorded output, without calling any
// reference tool. Keep the raw run unchanged across analysis attempts.
func TestRegenerateMeasurement(t *testing.T) {
	dir := t.TempDir()
	r := record.Run{Version: record.Schema, Mode: "measure", Suite: "full", Host: "one mac",
		Tools: map[string]record.Tool{}, Expected: map[string]record.Expectation{}}
	for _, name := range []string{"tlc", "java", "manyan", "everystate"} {
		r.Tools[name] = record.Tool{Name: name, Path: name, Version: "pinned", SHA256: record.Digest([]byte(name))}
	}
	const log = "Model checking completed. No error has been found.\n4 states generated, 3 distinct states found, 0 states left on queue.\n"
	var target string
	for _, id := range []string{"a", "b", "c", "d"} {
		c := record.Case{ID: id, Root: id, Config: id + ".cfg", Checks: []string{"Bounded"}, Workload: true, Directives: "INVARIANT Bounded CHECK_DEADLOCK FALSE"}
		c.Files = map[string]record.File{c.Config: {SHA256: record.Digest([]byte(c.Directives))}}
		r.Cases = append(r.Cases, c)
		r.Expected[id] = record.Expectation{Fact: record.Fact{Kind: "pass", Count: 3}}
		for _, name := range names {
			cmd, err := adapter.Prepare(c, r.Tools[name], "java")
			if err != nil {
				t.Fatal(err)
			}
			for round := 1; round <= 5; round++ {
				trial := record.Trial{CaseID: id, Identity: c.Identity(), Tool: name, Round: round, Command: cmd, Capture: record.Capture{WallNS: int64(round) * 1e6, PeakBytes: int64(6-round) * 1024}}
				r.Trials = append(r.Trials, trial)
				logs := filepath.Join(dir, trialName(round, id, name))
				if err := os.Mkdir(logs, 0700); err != nil {
					t.Fatal(err)
				}
				target = filepath.Join(logs, "stdout")
				if err := os.WriteFile(target, []byte(log), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(logs, "stderr"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := write(filepath.Join(dir, "run.json"), r); err != nil {
		t.Fatal(err)
	}
	if err := regenerate(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "report.md")
	good, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(good), "5 | 3.000 | 3072") {
		t.Fatal("incorrect medians", err)
	}
	if err := os.WriteFile(target, []byte("Model checking completed. No error has been found.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := regenerate(dir); err == nil {
		t.Fatal("accepted truncated capture")
	}
	if err := os.WriteFile(target, []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	if err := regenerate(dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(good) {
		t.Fatal("report changed without new evidence", err)
	}
}

func BenchmarkSnapshot(b *testing.B) {
	dir := b.TempDir()
	for _, name := range []string{"Switch.tla", "Switch.cfg"} {
		data, err := os.ReadFile(filepath.Join("../../testdata/models", name))
		if err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		got, err := snapshot(dir)
		if err != nil || len(got) != 2 {
			b.Fatal(got, err)
		}
	}
}

// Drive a complete four-tool measurement at the two-second and 2.5x RSS
// boundaries. Exceeding either on just one model must fail on replay.
func TestCandidateMeasurement(t *testing.T) {
	s, pins, fake := measurement(t)
	cache := s.base
	if err := s.collect(t.Context(), pins, fake); err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join(cache, "runs", "measure-*"))
	if err != nil || len(dirs) != 1 || len(s.run.Trials) != 80 {
		t.Fatal(dirs, err)
	}
	dir := dirs[0]
	reportBytes, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil || !strings.Contains(string(reportBytes), "at or below 2.5 times Manyan's median") {
		t.Fatal("missing peak RSS limit", err)
	}
	reject := func(r record.Run, want string) {
		t.Helper()
		if err := write(filepath.Join(dir, "run.json"), r); err != nil {
			t.Fatal(err)
		}
		if regenerate(dir) == nil {
			t.Fatal("false pass", want)
		}
		b, err := os.ReadFile(filepath.Join(dir, "report.md"))
		if err != nil || !strings.Contains(string(b), want) {
			t.Fatal(want, err)
		}
	}
	r := s.run
	r.Trials = r.Trials[1:]
	reject(r, "missing trial")
	for i, trial := range s.run.Trials {
		if trial.Tool == "gotla" && trial.CaseID == "three" {
			s.run.Trials[i].Capture.WallNS++
		}
	}
	reject(s.run, "wall time exceeds")
	for i, t := range s.run.Trials {
		if t.Tool == "gotla" && t.CaseID == "three" {
			s.run.Trials[i].Capture.WallNS--
			s.run.Trials[i].Capture.PeakBytes++
		}
	}
	reject(s.run, "median peak RSS exceeds 2.5 times Manyan's median")
	s.run.Cases[0].Checks = append(s.run.Cases[0].Checks, "Phantom")
	reject(s.run, "differ from manifest")
	s.run.Cases[0].Directives = ""
	reject(s.run, "missing or changed configuration snapshot")
}

func measurement(t *testing.T) (*session, []record.Tool, process) {
	t.Helper()
	cache := t.TempDir()
	s := &session{base: cache, timeout: time.Second, sources: map[string]string{}}
	s.run = record.Run{Mode: "measure", Suite: "full", Expected: map[string]record.Expectation{}}
	var pins []record.Tool
	for _, name := range []string{"java", "tlc", "everystate", "manyan", "gotla"} {
		digest := record.Digest([]byte(name))
		dir := filepath.Join(cache, "tools", digest)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0700); err != nil {
			t.Fatal(err)
		}
		if name == "gotla" {
			var err error
			s.candidate, err = binary(path)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			pins = append(pins, record.Tool{Name: name, Version: "1", Path: name, SHA256: digest})
		}
	}
	const cfg = "INVARIANT Bounded"
	for _, id := range []string{"one", "two", "three", "four"} {
		c := record.Case{ID: id, Root: id, Config: id + ".cfg", Checks: []string{"Bounded", "deadlock"}, Directives: cfg, Workload: true}
		c.Files = map[string]record.File{c.Config: {SHA256: record.Digest([]byte(cfg))}}
		if err := os.WriteFile(filepath.Join(cache, c.Config), []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}
		s.sources[id] = cache
		s.run.Cases = append(s.run.Cases, c)
		s.run.Expected[id] = record.Expectation{Fact: record.Fact{Kind: "pass", Count: 3}}
	}
	fake := func(_ context.Context, in record.Invocation, _, logs string, _ []string) record.Capture {
		wall, peak := 12*time.Second, int64(100)
		log := "Model checking completed. No error has been found.\n4 states generated, 3 distinct states found, 0 states left on queue.\n"
		if in.Path == s.candidate.Path {
			wall, peak = 14*time.Second, 250
			log = `{"version":1,"outcome":"pass","exhaustive":true,"count":3,"completed":["Bounded","deadlock"]}`
		}
		if err := os.WriteFile(filepath.Join(logs, "stdout"), []byte(log), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(logs, "stderr"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		return record.Capture{WallNS: int64(wall), PeakBytes: peak}
	}

	return s, pins, fake
}

func TestCounterProbe(t *testing.T) {
	args := []string{"probe", "-case", "Counter-Bounded", "-candidate", "fake"}
	for _, bad := range [][]string{
		args[:3], {"probe", "-case", "unknown", "-candidate", "fake"}, append(args, "-suite", "full"),
		append(args, "extra"), {"probe", "-candidate", "fake"}, {"measure", "-case", "Counter-Bounded"},
	} {
		if run(t.Context(), bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
	prepare := func() (*session, []record.Tool, process) {
		s, pins, fake := measurement(t)
		s.run.Mode = "probe"
		s.run.Suite = "public"
		s.run.Cases[0].ID = "Counter-Bounded"
		s.run.Expected["Counter-Bounded"] = s.run.Expected["one"]
		s.sources["Counter-Bounded"] = s.base
		return s, pins, fake
	}
	s, pins, fake := prepare()
	if err := s.probe(t.Context(), pins, fake); err != nil {
		t.Fatal(err)
	}
	r := s.run
	if len(r.Trials) != 11 || r.Trials[0].Tool != "tlc" || r.Trials[1].Tool == r.Trials[3].Tool {
		t.Fatal("wrong order")
	}
	if compare.Release(r, r.Pins) == nil || (&report{Run: r}).evaluate(s.base) == nil {
		t.Fatal("probe qualified as a release")
	}
	r.Trials = r.Trials[:10]
	if summarizeProbe(r, r.Cases[0], s.base) == nil {
		t.Fatal("accepted missing sample")
	}
	s, pins, fake = prepare()
	if err := os.WriteFile(s.candidate.Path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if s.probe(t.Context(), pins, fake) == nil {
		t.Fatal("accepted changed executable")
	}
	s, pins, _ = prepare()
	if s.probe(t.Context(), pins, func(context.Context, record.Invocation, string, string, []string) record.Capture {
		return record.Capture{Failure: "failed"}
	}) == nil {
		t.Fatal("lost failed reference")
	}
}
