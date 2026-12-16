package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
	"github.com/korya/gotla/internal/conformance/runner"
)

// Native acceptance runs independently of Java and of the three reference
// executables. Only the reviewed cases, expected facts and replay rules cross
// this boundary. The product can replace its wire format in one adapter.
type scenario struct {
	model     record.Case
	args      []string
	expected  record.Expectation
	interrupt bool
	text      bool
}

func binary(path string) (record.Tool, error) {
	var tool record.Tool
	if path == "" {
		return tool, errors.New("native checker pending: provide -candidate PATH")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return tool, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return tool, err
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return tool, fmt.Errorf("not an executable: %s", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return tool, err
	}
	digest := record.Digest(b)
	return record.Tool{Name: "gotla", Path: path, Version: digest[:12], SHA256: digest}, nil
}

func checkBuild(tool record.Tool) error {
	current, err := binary(tool.Path)
	if err != nil {
		return err
	}
	if current.SHA256 != tool.SHA256 {
		return errors.New("candidate changed during run")
	}
	return nil
}

func (s *session) scenarios(candidate record.Tool) ([]scenario, error) {
	var all []scenario
	for _, c := range s.run.Cases {
		cmd, err := adapter.Prepare(c, candidate, "")
		if err != nil {
			return nil, err
		}
		all = append(all, scenario{model: c, args: cmd.Args, expected: s.run.Expected[c.ID]})
	}
	// These additional invocations test CLI behavior that has no TLC analogue.
	return append(all, cliScenarios()...), nil
}

func cliScenarios() []scenario {
	makeCase := func(id, kind, property string, args ...string) scenario {
		return scenario{model: record.Case{ID: id}, args: append([]string{"check"}, args...), expected: record.Expectation{Fact: record.Fact{Kind: kind, Property: property}}}
	}
	implicit := makeCase("implicit", "pass", "", "Switch.tla")
	implicit.text = true
	adjacent := makeCase("implicit-violation", "invariant", "NeverSet", "Switch.tla")
	adjacent.text = true
	explicit := makeCase("explicit", "invariant", "NeverSet", "Switch.tla", "--config", "Never.cfg", "--json")
	explicit.model.Root = "Switch"
	explicit.model.Checks = []string{"NeverSet", "deadlock"}
	interrupt := makeCase("interrupt", "incomplete", "cancelled", "Growing.tla", "--json")
	interrupt.interrupt = true
	return []scenario{
		implicit, adjacent, explicit, interrupt,
		makeCase("limit", "incomplete", "state-limit", "Growing.tla", "--max-states", "1", "--json"),
		makeCase("unsupported", "incomplete", "unsupported:Nat enumeration", "Infinite.tla", "--json"),
		makeCase("write-error", "execution-error", "write", "Switch.tla", "--output", ".", "--json"),
	}
}

const growing = `---- MODULE Growing ----
EXTENDS Naturals
VARIABLE n
Init == n = 0
Next == n' = n + 1
Nonnegative == n >= 0
====
`
const infinite = `---- MODULE Infinite ----
EXTENDS Naturals
VARIABLE n
Init == n \in Nat
Next == UNCHANGED n
Nonnegative == n >= 0
====
`
const simpleConfig = "INIT Init\nNEXT Next\nINVARIANT Nonnegative\n"

func extraFiles(id string) map[string]string {
	switch id {
	case "limit", "interrupt":
		return map[string]string{"Growing.tla": growing, "Growing.cfg": simpleConfig}
	case "unsupported":
		return map[string]string{"Infinite.tla": infinite, "Infinite.cfg": simpleConfig}
	}
	return nil
}

// The matching configuration must pass while an explicit override violates
// NeverSet. Copy bytes from the same verified translation for both tests.
func (s *session) stageScenario(c record.Case, work string) error {
	if source := s.sources[c.ID]; source != "" {
		return corpus.Stage(c, source, s.base, work)
	}
	if files := extraFiles(c.ID); files != nil {
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(work, name), []byte(body), 0600); err != nil {
				return err
			}
		}
		return nil
	}
	files := map[string]string{"Switch.tla": "Switch.tla", "Switch.cfg": "Pass.cfg"}
	if c.ID == "implicit-violation" {
		files["Switch.cfg"] = "Switch.cfg"
	}
	if c.ID == "explicit" {
		files["Never.cfg"] = "Switch.cfg"
	}
	for to, from := range files {
		data, err := os.ReadFile(filepath.Join("testdata/models", from))
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(work, to), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func snapshot(dir string) (map[string]string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, f := range files {
		if !f.Type().IsRegular() {
			return nil, fmt.Errorf("unexpected entry %s", f.Name())
		}
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, err
		}
		result[f.Name()] = record.Digest(b)
	}
	return result, nil
}

var humanPass = regexp.MustCompile(`(?im)^pass\b`)

// Check only candidate runs. Reference tools may create scratch files.
func preserveProject(start process) process {
	return func(ctx context.Context, cmd record.Invocation, work, logs string, env []string) record.Capture {
		before, err := snapshot(work)
		if err != nil {
			return record.Capture{Failure: err.Error(), Exit: -1}
		}
		raw := start(ctx, cmd, work, logs, env)
		after, err := snapshot(work)
		if err != nil {
			raw.Failure = err.Error()
		} else if !maps.Equal(before, after) {
			raw.Failure = "checker changed project files"
		}
		return raw
	}
}

type acceptanceReport struct {
	Version                         int
	Candidate                       record.Tool
	Suite, Filter, Revision, Inputs string
	Trials                          []acceptanceTrial
}

type acceptanceTrial struct {
	Case    string
	Round   int
	Command record.Invocation
	Capture record.Capture
	Failure string `json:",omitempty"`
}

func (s *session) runScenario(ctx context.Context, candidate record.Tool, sc scenario, logs string, trial *acceptanceTrial) error {
	if err := os.Mkdir(logs, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(logs, "model with spaces-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err = s.stageScenario(sc.model, work); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	trial.Command = record.Invocation{Path: candidate.Path, Args: sc.args, Interrupt: sc.interrupt}
	raw := preserveProject(runner.Run)(ctx, trial.Command, work, logs, []string{"PATH=/nonexistent", "HOME=.", "LC_ALL=C", "TZ=UTC"})
	trial.Capture = raw
	return validateScenario(sc, raw)
}

func validateScenario(sc scenario, raw record.Capture) error {
	if raw.Failure != "" {
		return errors.New(raw.Failure)
	}
	if sc.text {
		if sc.expected.Kind == "invariant" {
			if raw.Exit != 1 || !strings.Contains(raw.Stdout+raw.Stderr, sc.expected.Property) {
				return errors.New("implicit configuration missed the violation")
			}
			return nil
		}
		if raw.Exit != 0 || !humanPass.MatchString(raw.Stdout) {
			return errors.New("implicit configuration did not produce a successful result")
		}
		return nil
	}
	o, err := adapter.Native(sc.model, raw)
	if err != nil {
		return err
	}
	if err = compare.Match(sc.model, sc.expected, "gotla", o); err != nil {
		return err
	}
	return replay.Check(sc.model, o)
}

func (s *session) accept(ctx context.Context, path, filter string) error {
	candidate, err := binary(path)
	if err != nil {
		return err
	}
	scenarios, err := s.scenarios(candidate)
	if err != nil {
		return err
	}
	dest, err := os.MkdirTemp(s.base, "accept-")
	if err != nil {
		return err
	}
	fmt.Println(dest)
	var results []acceptanceTrial
	failures := 0
	for round := 1; round <= 2; round++ {
		for _, sc := range scenarios {
			if filter != "" && sc.model.ID != filter {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := checkBuild(candidate); err != nil {
				return err
			}
			r := acceptanceTrial{Case: sc.model.ID, Round: round}
			logs := filepath.Join(dest, trialName(round, r.Case, "gotla"))
			if err := s.runScenario(ctx, candidate, sc, logs, &r); err != nil {
				failures++
				r.Failure = err.Error()
				fmt.Fprintf(os.Stderr, "%s round %d: %v\n", r.Case, round, err)
			}
			results = append(results, r)
		}
	}
	if len(results) == 0 {
		return fmt.Errorf("no matching case %q", filter)
	}
	result := acceptanceReport{
		Version: record.Schema, Candidate: candidate, Suite: s.run.Suite, Filter: filter, Trials: results,
		Revision: output("git", "rev-parse", "HEAD"), Inputs: requestDigest(s.run.Cases, s.run.Expected),
	}
	if err := write(filepath.Join(dest, "acceptance.json"), result); err != nil {
		return err
	}
	if s.run.Suite == "full" && filter == "" {
		if err := seal(dest, "acceptance.json", result.Inputs, acceptanceStreams(results)); err != nil {
			return err
		}
	}
	fmt.Printf("%d/%d native trials passed (suite %s, filter %q)\n", len(results)-failures, len(results), s.run.Suite, filter)
	if failures > 0 {
		return errors.New("native acceptance failed")
	}
	return nil
}
