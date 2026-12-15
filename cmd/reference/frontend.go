package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/frontend"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
	"github.com/korya/gotla/internal/conformance/runner"
	"github.com/korya/gotla/internal/conformance/sany"
)

type frontTrial struct {
	ID, Outcome string
	Round       int
	Command     record.Invocation
	Capture     record.Capture
	Gap         string `json:",omitempty"`
}

type processMedian struct{ WallNS, PeakBytes int64 }

type frontReport struct {
	Host, Started             string
	ProcessCost               map[string]processMedian
	Suite, Go, Arch, Revision string
	Candidate                 record.Tool
	Tools                     map[string]record.Tool
	Inputs                    map[string]string
	Trials                    []frontTrial
}

func (s *session) frontend(ctx context.Context, path, externalFacts string, pins []record.Tool) error {
	tool, err := binary(path)
	if err != nil {
		return err
	}
	var facts map[string]record.FrontFacts
	if err = corpus.Read("testdata/frontend/public.json", &facts); err != nil {
		return err
	}
	if len(facts) != corpus.PublicCases {
		return errors.New("missing public front-end facts")
	}
	if s.run.Suite == "full" {
		if externalFacts == "" {
			return errors.New("full frontend suite requires -facts")
		}
		if err = external(externalFacts); err != nil {
			return err
		}
		var extra map[string]record.FrontFacts
		if err = corpus.Read(externalFacts, &extra); err != nil {
			return err
		}
		if len(extra) != 2 || extra["private-1"].Identity == "" || extra["private-2"].Identity == "" {
			return errors.New("expected two private front-end entries")
		}
		for k, f := range extra {
			facts[k] = f
		}
	}
	report := frontReport{Host: strings.Join([]string{runtime.GOOS, output("sw_vers", "-productVersion"), output("sysctl", "-n", "machdep.cpu.brand_string"), output("sysctl", "-n", "hw.memsize")}, " "), Started: time.Now().UTC().Format(time.RFC3339), ProcessCost: map[string]processMedian{}, Candidate: tool, Suite: s.run.Suite, Arch: runtime.GOARCH, Go: runtime.Version(), Revision: output("git", "describe", "--always", "--dirty"), Inputs: map[string]string{}}
	if s.run.Suite != "local" {
		report.Tools = corpus.Tools(s.base, pins)
		if report.Tools["tlc"].Path == "" || report.Tools["java"].Path == "" {
			return errors.New("missing pinned Java or TLC")
		}
	}
	for _, c := range s.run.Cases {
		report.Inputs[c.ID] = c.Identity()
		if facts[c.ID].Identity != c.Identity() {
			return fmt.Errorf("%s: invalid front-end identity", c.ID)
		}
	}
	dest, err := os.MkdirTemp(s.base, "frontend-")
	if err != nil {
		return err
	}
	fmt.Println(dest)
	gaps := 0
	for round := 1; round <= 5; round++ {
		verified := map[string]bool{}
		for _, c := range s.run.Cases {
			if round > 2 && !c.Workload {
				continue
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			if err = checkBuild(tool); err != nil {
				return err
			}
			trial := frontTrial{ID: c.ID, Round: round}
			logs := filepath.Join(dest, trialName(round, c.ID, "frontend"))
			if err = s.frontTrial(ctx, logs, c, facts[c.ID], &trial, &report, verified); err != nil {
				gaps++
				trial.Gap = err.Error()
				fmt.Fprintf(os.Stderr, "%s round %d: %v\n", c.ID, round, err)
			}
			report.Trials = append(report.Trials, trial)
		}
	}
	for _, c := range s.run.Cases {
		if !c.Workload {
			continue
		}
		var wall, rss []int64
		for _, trial := range report.Trials {
			if trial.ID == c.ID && trial.Gap == "" {
				wall = append(wall, trial.Capture.WallNS)
				rss = append(rss, trial.Capture.PeakBytes)
			}
		}
		if len(wall) == 5 {
			slices.Sort(wall)
			slices.Sort(rss)
			report.ProcessCost[c.ID] = processMedian{wall[2], rss[2]}
			fmt.Printf("%s check invocation: %.3f ms, %d bytes peak RSS\n", c.ID, float64(wall[2])/1e6, rss[2])
		}
	}
	if err = write(filepath.Join(dest, "frontend.json"), report); err != nil {
		return err
	}
	fmt.Printf("%d front-end trials, %d gaps.\n", len(report.Trials), gaps)
	if gaps != 0 {
		return errors.New("front-end comparison failed")
	}
	return nil
}

func (s *session) frontTrial(ctx context.Context, logs string, c record.Case, f record.FrontFacts, t *frontTrial, report *frontReport, verified map[string]bool) error {
	if err := os.Mkdir(logs, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(logs, "model with spaces-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err = corpus.Stage(c, s.sources[c.ID], s.base, work); err != nil {
		return err
	}
	t.Command, err = adapter.Prepare(c, report.Candidate, "")
	if err != nil {
		return err
	}
	bindingErr := frontend.Check(ctx, work, c, f)
	child, cancel := context.WithTimeout(ctx, s.timeout)
	t.Capture = preserveProject(runner.Run)(child, t.Command, work, logs, []string{"PATH=/nonexistent", "LC_ALL=C", "LANG=C", "TZ=UTC", "HOME=."})
	cancel()
	t.Outcome, err = checkProcess(c, f, s.run.Expected[c.ID], t.Capture)
	if err = errors.Join(bindingErr, err); err != nil {
		return err
	}
	if t.Round <= 2 && report.Tools != nil {
		key := c.Root + ":" + c.Files[c.Root+".tla"].SHA256
		if !verified[key] {
			if err = verifySANY(ctx, s.timeout, work, logs, c.Root, report.Tools, f); err != nil {
				return err
			}
			verified[key] = true
		}
	}
	return corpus.Stage(c, s.sources[c.ID], s.base, "")
}

var safetyCases = []string{
	"Counter-Bounded", "Counter-BelowTwo", "Seeds-Seeds", "Terminal-Terminal", "Terminal-Allow",
	"Switch-Pass", "Switch-Switch", "Inner-Layout", "Outer-Layout", "Bad-Bad", "Syntax-Bounded", "Counter-Wrong",
}

// Deferred cases must still bind their complete request. Never accept a
// generic fallback, a dropped check or a release verdict for this group.
// Public forms are pinned by feature. The private cases keep their
// expectations outside the repository.
var deferred = map[string]string{
	"Choices-Choices": "membership", "Values-Values": "DOMAIN",
	"Clip-Action": "constraint", "Clip-Clip": "constraint", "Clip-Invariant": "constraint",
	"Counter-Combined": "action", "Counter-NoWrap": "action", "Counter-Report": "PrintT",
	"Mixed-Correct": "fairness", "Mixed-NoFair": "composite property",
	"Mixed-WrongStart": "fairness", "Mixed-WrongStep": "fairness",
	"Quiet-Quiet": "temporal", "Switch-Stutter": "temporal",
	"EWD840-EWD840": "configuration assignment", "MCPaxos-MCPaxosTiny": "configuration assignment",
	"Progress-BaseFALSE": "configuration assignment", "Progress-BaseTRUE": "configuration assignment",
	"Progress-StrongFALSE": "configuration assignment", "Progress-StrongTRUE": "configuration assignment",
	"Progress-WeakFALSE": "configuration assignment", "Progress-WeakTRUE": "configuration assignment",
	"UseLimit-Override": "configuration assignment", "UseLimit-UseLimit": "configuration assignment",
}

func completePending(a adapter.NativeResult, want []string) bool {
	return !a.Exhaustive && len(a.Completed) == 0 && len(a.Trace.States) == 0 && a.Trace.Loop == 0 && slices.Equal(a.Pending, want)
}

func checkProcess(c record.Case, f record.FrontFacts, want record.Expectation, raw record.Capture) (string, error) {
	if raw.PeakBytes <= 0 || raw.WallNS <= 0 {
		return "", errors.New("missing process metrics")
	}
	var a adapter.NativeResult
	if err := json.Unmarshal([]byte(raw.Stdout), &a); err != nil {
		return "", err
	}
	o, err := adapter.Native(c, raw)
	if err != nil {
		return a.Outcome, err
	}
	switch {
	case slices.Contains(safetyCases, c.ID):
		if f.Error != "" && fmt.Sprintf("%s:%s:%d:%d", a.Kind, a.File, a.Line, a.Column) != f.Error {
			return a.Outcome, errors.New("unexpected input diagnostic")
		}
		if err = compare.Match(c, want, "gotla", o); err == nil {
			err = replay.Check(c, o)
		}
	case deferred[c.ID] != "" || c.ID == "private-1" || c.ID == "private-2":
		if cause := deferred[c.ID]; cause != "" && a.Cause != "unsupported:"+cause {
			return a.Outcome, fmt.Errorf("expected unsupported %s", cause)
		}
		if a.Outcome != "incomplete" || !strings.HasPrefix(a.Cause, "unsupported:") || len(a.Cause) <= len("unsupported:") || !completePending(a, c.Checks) {
			err = errors.New("expected unsupported feature and all checks pending")
		}
	default:
		err = fmt.Errorf("unclassified process case %q", c.ID)
	}
	return a.Outcome, err
}

func verifySANY(ctx context.Context, timeout time.Duration, work, logs, root string, tools map[string]record.Tool, f record.FrontFacts) error {
	for _, class := range []string{"tla2sany.SANY", "tla2sany.xml.XMLExporter"} {
		dir := filepath.Join(logs, class)
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		args := []string{"-cp", tools["tlc"].Path, class}
		if class != "tla2sany.SANY" {
			args = append(args, "-o")
		}
		cmd := record.Invocation{Path: tools["java"].Path, Args: append(args, root+".tla")}
		child, cancel := context.WithTimeout(ctx, timeout)
		raw := runner.Run(child, cmd, work, dir, []string{"PATH=/usr/bin:/bin", "HOME=.", "LC_ALL=C", "TZ=UTC"})
		cancel()
		if class == "tla2sany.SANY" {
			if err := sany.Check(root, raw, f.Error); err != nil {
				return err
			}
			if raw.Exit != 0 {
				return nil
			}
		} else if err := sany.Export(root, raw, f); err != nil {
			return err
		}
	}
	return nil
}
