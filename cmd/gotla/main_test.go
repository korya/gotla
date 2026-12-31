package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/korya/gotla/internal/app/check"
	"github.com/korya/gotla/internal/app/load"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/cli"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/report"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
)

func TestCommands(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "gotla")
	if b, e := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}

	for _, tc := range []struct {
		name string
		test func(*testing.T, *projectCLI)
	}{
		{"limits and output", testLimits},
		{"recursive checks", testRecursiveChecks},
		{"recursive operators", testRecursiveOperators},
		{"recursive translation", testRecursiveTranslation},
		{"text translation", testTextTranslation},
		{"text authoring", testTextAuthoring},
		{"tuple comparisons", testTupleAuthoring},
		{"sort sequence", testSortAuthoring},
		{"formatting", testFormatting},
		{"translated models", testTranslatedModels},
		{"translation workflow", testTranslation},
		{"translation rejection", testTranslationRejections},
		{"translation lifecycle", testTranslationLifecycle},
		{"translation traces", testTranslationTraces},
		{"saved translation", testSavedTranslation},
		{"trace metadata", testSteps},
		{"predicate roles", testRoles},
		{"action semantics", testActions},
		{"configuration selection", testConfig},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.test(t, stage(t, binary)) })
	}
}

type projectCLI struct {
	root, dir, binary string
	write             func(string, string)
	run               func(int, ...string) result.Result
	path              func(string) string
	check             func(int, string, ...string) result.Result
	orig              map[string]string
	snapshot          func() map[string]string
}

func stage(t *testing.T, binary string) *projectCLI {
	t.Helper()
	c := emptyStage(t, binary)
	if e := os.CopyFS(c.dir, os.DirFS("../../testdata/models")); e != nil {
		t.Fatal(e)
	}
	c.orig = c.snapshot()
	return c
}

// Self-contained scenarios need only their own input files.
func emptyStage(t *testing.T, binary string) *projectCLI {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "project with spaces")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	snap := func() map[string]string {
		files, e := os.ReadDir(dir)
		if e != nil {
			t.Fatal(e)
		}
		m := map[string]string{}
		for _, f := range files {
			b, e := os.ReadFile(filepath.Join(dir, f.Name()))
			if e != nil {
				t.Fatal(e)
			}
			m[f.Name()] = string(b)
		}
		return m
	}
	write := func(n, data string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, n), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	run := func(code int, args ...string) result.Result {
		t.Helper()
		before := snap()
		cmd := exec.CommandContext(t.Context(), binary, append(args, "--json")...)
		cmd.Dir = root
		cmd.Env = []string{"PATH=/nonexistent", "HOME=" + root}
		out, err := cmd.CombinedOutput()
		var r result.Result
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || json.Unmarshal(out, &r) != nil || r.Version != 1 || !maps.Equal(before, snap()) {
			t.Fatalf("%v: %s %v", args, out, err)
		}
		return r
	}
	path := func(file string) string { return filepath.Join(dir, file) }
	check := func(code int, cfg string, extra ...string) result.Result {
		return run(code, append([]string{"check", path("Counter.tla"), "--config", path(cfg)}, extra...)...)
	}

	return &projectCLI{snapshot: snap, root: root, dir: dir, binary: binary, write: write, run: run, path: path, check: check, orig: map[string]string{}}
}

func testLimits(t *testing.T, c *projectCLI) {
	// Use unmodified counter source with several different configurations.
	if r := c.check(0, "Bounded.cfg", "--max-states", "3"); !r.Exhaustive || r.Count != 3 {
		t.Fatal(r)
	}
	if r := c.check(2, "Bounded.cfg", "--max-states", "2"); r.Cause != "state-limit" || len(r.Pending) != 2 || r.Exhaustive || r.Trace != nil {
		t.Fatal(r)
	}
	for _, bad := range []string{"0", "-1", "4294967296", "1.5", ""} {
		if r := c.check(3, "Bounded.cfg", "--max-states", bad); r.Kind != "arguments" || r.Line != 0 {
			t.Fatal(r)
		}
	}
	if r := c.check(1, "Combined.cfg"); r.Kind != "action" || r.Property != "NoWrap" || !slices.Equal(r.Pending, []string{"Bounded", "deadlock"}) {
		t.Fatal(r)
	}
	for _, file := range []string{"Counter.tla", "Bounded.cfg"} {
		if r := c.check(4, "Bounded.cfg", "--output", c.path(file)); r.Cause != "write" {
			t.Fatal(r)
		}
	}
	for _, format := range []string{"text", "json"} {
		output := filepath.Join(c.root, "new "+format)
		args := []string{"check", c.path("Counter.tla"), "--config", c.path("Bounded.cfg"), "--output", output}
		if format == "json" {
			args = append(args, "--json")
		}
		cmd := exec.CommandContext(t.Context(), c.binary, args...)
		if data, e := cmd.CombinedOutput(); e != nil || len(data) != 0 {
			t.Fatal(e, string(data))
		}
		data, e := os.ReadFile(output)
		if e != nil {
			t.Fatal(e)
		}
		var r result.Result
		if format == "json" && (json.Unmarshal(data, &r) != nil || !r.Exhaustive || r.Count != 3) || format == "text" && !bytes.HasPrefix(data, []byte("Pass")) {
			t.Fatal(string(data))
		}
		if r = c.check(4, "BelowTwo.cfg", "--output", output); r.Cause != "write" {
			t.Fatal(r)
		}
		if after, e := os.ReadFile(output); e != nil || !bytes.Equal(data, after) {
			t.Fatal("changed existing output")
		}
	}
}

func testSteps(t *testing.T, c *projectCLI) {
	// Source references are a parallel array. State maps contain only variables.
	r := c.check(1, "BelowTwo.cfg")
	init := result.Step{Action: "Init", File: "Counter.tla", Line: 4, Column: 11}
	next := result.Step{Action: "Next", File: "Counter.tla", Line: 5, Column: 12}
	if !validSteps(r.Trace, init, next, next) {
		t.Fatal(r.Trace)
	}
	for _, steps := range [][]result.Step{{init, next}, {next, init, next}, {init, {}, next}} {
		bad := *r.Trace
		bad.Steps = steps
		if validSteps(&bad, init, next, next) {
			t.Fatal("accepted invalid metadata")
		}
	}
	r = c.run(1, "check", c.path("Seeds.tla"))
	if !validSteps(r.Trace, result.Step{Action: "Init", File: "Seeds.tla", Line: 4, Column: 11}) {
		t.Fatal(r.Trace)
	}
	r = c.run(1, "check", c.path("Switch.tla"))
	if !validSteps(r.Trace, result.Step{Action: "Init", File: "Switch.tla", Line: 13, Column: 9}, result.Step{Action: "SetFlag", File: "Switch.tla", Line: 16, Column: 12}) || r.Trace.States[1]["pc"] != `"Done"` {
		t.Fatal(r.Trace)
	}
}

func testRoles(t *testing.T, c *projectCLI) {
	// Preserve the configured name when the predicate is wrapped or aliased.
	c.write("Counter.tla", strings.Replace(c.orig["Counter.tla"], "====", "AlwaysBelow == []BelowTwo\nPositive == n > 0\n====", 1))
	const base = "INIT Init\nNEXT Next\n"
	c.write("Prop.cfg", base+"PROPERTY BelowTwo\n")
	if r := c.check(0, "Prop.cfg"); r.Count != 3 {
		t.Fatal(r)
	}
	c.write("Prop.cfg", base+"PROPERTY AlwaysBelow\n")
	if r := c.check(1, "Prop.cfg"); r.Kind != "invariant" || r.Property != "AlwaysBelow" || len(r.Trace.States) != 3 {
		t.Fatal(r)
	}
	c.write("Prop.cfg", base+"PROPERTY Positive\n")
	if r := c.check(1, "Prop.cfg"); r.Kind != "initial" || r.Property != "Positive" || len(r.Trace.States) != 1 {
		t.Fatal(r)
	}
	for _, condition := range []string{"FALSE", "TRUE"} {
		c.write("Shared.tla", "---- MODULE Shared ----\nASSUME "+condition+"\n====")
		c.write("Counter.tla", strings.Replace(c.orig["Counter.tla"], "Naturals, TLC", "Naturals, TLC, Shared", 1))
		if condition == "FALSE" {
			if r := c.check(3, "Bounded.cfg"); r.Kind != "assumption" || r.File != "Shared.tla" || r.Line != 2 || r.Column != 8 || r.Trace != nil {
				t.Fatal(r)
			}
		} else {
			c.check(0, "Bounded.cfg")
		}
	}
	c.write("Counter.tla", c.orig["Counter.tla"])
}

func testActions(t *testing.T, c *projectCLI) {
	// Confirm raw action semantics under the boxed specification.
	probe := func(code int, initial, step, pred string, extra ...string) result.Result {
		c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Naturals\nVARIABLE x\nInit == "+initial+"\nNext == "+step+"\nSpec == Init /\\ [][Next]_x\ndeadlock == "+pred+"\n====")
		c.write("Probe.cfg", "SPECIFICATION Spec\nINVARIANT deadlock\n")
		return c.run(code, append([]string{"check", c.path("Probe.tla")}, extra...)...)
	}
	const seed = "x = FALSE"
	const boolPred = `x \in BOOLEAN`
	for _, step := range []string{`FALSE /\ x' = TRUE`, `x' = TRUE /\ x' = FALSE`, `x' = TRUE /\ UNCHANGED x`} {
		if r := probe(1, seed, step, boolPred); r.Property != "@deadlock" || r.Kind != "deadlock" || !slices.Equal(r.Pending, []string{"deadlock"}) {
			t.Fatal(r)
		}
	}
	if r := probe(0, seed, "UNCHANGED x", boolPred); r.Count != 1 || !slices.Equal(r.Completed, []string{"deadlock", "@deadlock"}) {
		t.Fatal(r)
	}
	if r := probe(1, seed, "x' = TRUE", "~x"); r.Kind != "invariant" || r.Property != "deadlock" || !slices.Equal(r.Pending, []string{"@deadlock"}) {
		t.Fatal(r)
	}
	if r := probe(0, seed, "UNCHANGED x", boolPred, "--no-deadlock"); !slices.Equal(r.Completed, []string{"deadlock"}) {
		t.Fatal(r)
	}
	for _, step := range []string{seed, `x' = TRUE \/ x = TRUE`} {
		if r := probe(3, seed, step, boolPred); r.Kind != "incomplete-assignment" || r.Property != "x" {
			t.Fatal(r)
		}
	}
	if r := probe(3, seed, "x' = x + 1", boolPred); r.Kind != "evaluation" {
		t.Fatal(r)
	}
	if r := probe(0, `x = FALSE \/ x = FALSE`, "x' = TRUE", boolPred); r.Count != 2 {
		t.Fatal(r)
	}
	for _, empty := range []string{`x = FALSE /\ x = TRUE`, `x \in {}`} {
		if r := probe(0, empty, "x' = TRUE", boolPred); !r.Exhaustive || r.Count != 0 {
			t.Fatal(r)
		}
	}
	if r := probe(3, "TRUE", "x' = TRUE", boolPred); r.Kind != "constant-init" {
		t.Fatal(r)
	}
	c.write("Pair.tla", `---- MODULE Pair ----
VARIABLES last, first
Start == first \in {FALSE, TRUE} /\ last \in BOOLEAN
Step == last' = first /\ first' = ~last
OK == first \in BOOLEAN /\ last \in BOOLEAN
====`)
	c.write("Pair.cfg", "NEXT Step\nINIT Start\nINVARIANT OK\n")
	if r := c.run(0, "check", c.path("Pair.tla")); r.Count != 4 {
		t.Fatal(r)
	}
}

func testConfig(t *testing.T, c *projectCLI) {
	if r := c.run(0, "validate", c.path("Counter.tla")); r.Outcome != "validated" {
		t.Fatal(r)
	}
	verdict := func(code int, name string, completed, pending []string, options ...string) {
		t.Helper()
		r := c.run(code, append([]string{"check", c.path(name)}, options...)...)
		if !slices.Equal(r.Completed, completed) || !slices.Equal(r.Pending, pending) || r.Exhaustive != (code == 0) {
			t.Fatal(r)
		}
		if code == 1 && (r.Trace == nil || r.Property != completed[0]) {
			t.Fatal(r)
		}
	}
	c.write("Never.cfg", c.orig["Switch.cfg"])
	c.write("Switch.cfg", c.orig["Pass.cfg"])
	verdict(0, "Switch.tla", []string{"TypeOK", "deadlock"}, nil)
	verdict(1, "Switch.tla", []string{"NeverSet"}, []string{"deadlock"}, "--config", c.path("Never.cfg"))
	verdict(1, "Terminal.tla", []string{"deadlock"}, []string{"BooleanState"})
	verdict(0, "Terminal.tla", []string{"BooleanState"}, nil, "--no-deadlock")
	verdict(0, "Terminal.tla", []string{"BooleanState"}, nil, "--config", c.path("Allow.cfg"))
	if r := c.run(3, "check", c.path("Switch.tla"), "--config", c.path("missing.cfg")); r.Kind != "missing" {
		t.Fatal(r)
	}
	c.write("Broken.cfg", "\n\nINIT Init\nNEXT   Missing\n")
	if r := c.run(3, "check", c.path("Switch.tla"), "--config", c.path("Broken.cfg")); r.File != "Broken.cfg" || r.Line != 4 || r.Column != 8 || r.Property != "Missing" {
		t.Fatal(r)
	}
	c.write("Switch.cfg", "not valid")
	verdict(1, "Switch.tla", []string{"NeverSet"}, []string{"deadlock"}, "--config", c.path("Never.cfg"))
	if r := c.run(3, "check", c.path("Switch.tla")); r.Kind != "config-error" {
		t.Fatal(r)
	}
	c.write("Envelope.tla", "---- MODULE Envelope ----\nF == )\n====")
	if r := c.run(3, "validate", c.path("UseLimit.tla")); r.File != "Envelope.tla" || r.Line != 2 || r.Column != 6 {
		t.Fatal(r)
	}
	if r := c.run(4, "validate", c.dir); r.Cause != "read" {
		t.Fatal(r)
	}
	if r := c.run(3, "validate", c.path("Syntax.tla")); r.File != "Syntax.tla" || r.Line != 3 || r.Column != 13 {
		t.Fatal(r)
	}
}

func TestInterrupt(t *testing.T) {
	// A child blocks in an injected reader. Signal only after its handler and
	// reader are both ready, avoiding a race with sub-millisecond project loads.
	if os.Getenv("GOTLA_TEST_WAIT") == "1" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		l := load.Loader{Read: func(ctx context.Context, _ string) (*source.File, *source.Error) {
			fmt.Println("ready")
			<-ctx.Done()
			return nil, &source.Error{Kind: "cancelled"}
		}, Parse: parser.Parse}
		o := project.Operations{Load: l.Load}
		c := cli.CLI{Check: check.Operations{Bind: o.Prepare}.Run, Write: report.Write}
		os.Exit(c.Run(ctx, []string{"check", "A.tla", "--json"}, os.Stdout, os.Stderr))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestInterrupt$")
	dir := t.TempDir()
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTLA_TEST_WAIT=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	in := bufio.NewReader(out)
	if line, err := in.ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatal(line, err)
	}
	if err = cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	var r result.Result
	if err = json.NewDecoder(in).Decode(&r); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	if !errors.As(cmd.Wait(), &exit) || exit.ExitCode() != 2 || r.Cause != "cancelled" || r.Outcome != "incomplete" {
		t.Fatal(r, stderr.String())
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) > 0 {
		t.Fatal(entries, e)
	}
}

func validSteps(tr *result.Trace, want ...result.Step) bool {
	return tr != nil && len(tr.States) == len(tr.Steps) && slices.Equal(tr.Steps, want)
}
