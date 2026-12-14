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
	dir := filepath.Join(root, "project with spaces")
	if e := os.CopyFS(dir, os.DirFS("../../testdata/models")); e != nil {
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
	if r := run(0, "validate", path("Counter.tla")); r.Outcome != "validated" {
		t.Fatal(r)
	}
	pending := func(name string, want []string, options ...string) {
		t.Helper()
		r := run(2, append([]string{"check", path(name)}, options...)...)
		if r.Outcome != "incomplete" || r.Cause != "exploration unavailable" || !slices.Equal(r.Pending, want) || len(r.Completed) > 0 {
			t.Fatal(r)
		}
	}
	orig := snap()
	write("Never.cfg", orig["Switch.cfg"])
	write("Switch.cfg", orig["Pass.cfg"])
	pending("Switch.tla", []string{"TypeOK", "deadlock"})
	pending("Switch.tla", []string{"NeverSet", "deadlock"}, "--config", path("Never.cfg"))
	pending("Terminal.tla", []string{"BooleanState", "deadlock"})
	pending("Terminal.tla", []string{"BooleanState"}, "--no-deadlock")
	pending("Terminal.tla", []string{"BooleanState"}, "--config", path("Allow.cfg"))
	if r := run(3, "check", path("Switch.tla"), "--config", path("missing.cfg")); r.Kind != "missing" {
		t.Fatal(r)
	}
	write("Broken.cfg", "\n\nINIT Init\nNEXT   Missing\n")
	if r := run(3, "check", path("Switch.tla"), "--config", path("Broken.cfg")); r.File != "Broken.cfg" || r.Line != 4 || r.Column != 8 || r.Property != "Missing" {
		t.Fatal(r)
	}
	write("Switch.cfg", "not valid")
	pending("Switch.tla", []string{"NeverSet", "deadlock"}, "--config", path("Never.cfg"))
	if r := run(3, "check", path("Switch.tla")); r.Kind != "config-error" {
		t.Fatal(r)
	}
	write("Envelope.tla", "---- MODULE Envelope ----\nF == )\n====")
	if r := run(3, "validate", path("UseLimit.tla")); r.File != "Envelope.tla" || r.Line != 2 || r.Column != 6 {
		t.Fatal(r)
	}
	if r := run(4, "validate", dir); r.Cause != "read" {
		t.Fatal(r)
	}
	if r := run(3, "validate", path("Syntax.tla")); r.File != "Syntax.tla" || r.Line != 3 || r.Column != 13 {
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
		c := cli.CLI{Check: o.Check, Write: report.Write}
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
