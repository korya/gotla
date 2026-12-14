package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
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
		c := record.Case{ID: id, Root: id, Config: id + ".cfg", Checks: []string{"Bounded"}, Workload: true}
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
