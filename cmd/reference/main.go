// Command reference is a development-only comparison driver.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".tmp", append(b, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func output(cmd string, args ...string) string {
	b, _ := exec.Command(cmd, args...).Output()
	return strings.TrimSpace(string(b))
}

func external(path string) error {
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(cwd, dir)
	if err != nil {
		return err
	}
	if filepath.IsLocal(rel) {
		return errors.New("use a location outside the checkout")
	}
	return nil
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: reference fetch | verify | measure | report")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	base := flags.String("cache", filepath.Join(home, ".local/share/gotla"), "external tool and run directory")
	suite := flags.String("suite", "public", "public or full")
	private := flags.String("private", "", "external manifest for full suite")
	timeout := flags.Duration("timeout", 3*time.Minute, "per-process timeout")
	if err = flags.Parse(args[1:]); err != nil {
		return err
	}
	if args[0] == "report" && flags.NArg() == 1 {
		return regenerate(flags.Arg(0))
	}
	if flags.NArg() != 0 || !slices.Contains([]string{"fetch", "verify", "measure"}, args[0]) {
		return errors.New("expected fetch, verify, measure or report DIR")
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return errors.New("reference pins require macOS arm64")
	}
	if !filepath.IsAbs(*base) || *timeout <= 0 {
		return errors.New("use an absolute cache path and positive timeout")
	}
	if err = os.MkdirAll(*base, 0700); err != nil {
		return err
	}
	if err = external(*base); err != nil {
		return err
	}
	var pub corpus.Manifest
	var pins []record.Tool
	if err = corpus.Read("testdata/suites/public.json", &pub); err != nil {
		return err
	}
	if err = corpus.Read("testdata/tools.json", &pins); err != nil {
		return err
	}
	if args[0] == "fetch" {
		return corpus.Install(*base, pub.Files, pins)
	}
	plan := session{base: *base, timeout: *timeout}
	plan.run.Mode, plan.run.Suite = args[0], *suite
	if err := plan.selectCases(pub, *private); err != nil {
		return err
	}
	return plan.collect(ctx, pins, runner.Run)
}

var names = []string{"tlc", "manyan", "everystate"}

type session struct {
	run     record.Run
	base    string
	sources map[string]string
	timeout time.Duration
}

func (s *session) selectCases(pub corpus.Manifest, private string) error {
	if err := corpus.Read("testdata/expected/public.json", &pub.Expected); err != nil {
		return err
	}
	cases, err := pub.Resolve()
	if err != nil {
		return err
	}
	if len(cases) != 30 {
		return errors.New("public suite must contain 30 cases")
	}
	s.sources = map[string]string{}
	for _, c := range cases {
		s.sources[c.ID] = "testdata/models"
	}
	s.run.Expected = pub.Expected
	s.run.Cases = cases
	switch s.run.Suite {
	case "full":
		if err := s.includePrivate(private); err != nil {
			return err
		}
	case "public":
		if private != "" || s.run.Mode == "measure" {
			return errors.New("private workloads and measurement require -suite full")
		}
	default:
		return errors.New("unknown suite")
	}
	if s.run.Mode == "measure" {
		s.run.Cases = slices.DeleteFunc(s.run.Cases, func(c record.Case) bool { return !c.Workload })
		if len(s.run.Cases) != 4 {
			return errors.New("expected four workloads")
		}
	}
	identities := map[string]bool{}
	for i, c := range s.run.Cases {
		if identities[c.Identity()] {
			return errors.New("duplicate workload")
		}
		identities[c.Identity()] = true
		s.run.Cases[i].Directives, err = corpus.Configuration(c, s.sources[c.ID], s.base)
		if err != nil {
			return err
		}
		if err = corpus.Stage(c, s.sources[c.ID], s.base, ""); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) includePrivate(path string) error {
	if path == "" {
		return errors.New("full suite incomplete: -private manifest required")
	}
	if err := external(path); err != nil {
		return err
	}
	var m corpus.Manifest
	if err := corpus.Read(path, &m); err != nil {
		return err
	}
	if err := external(m.Directory); err != nil {
		return err
	}
	more, err := m.Resolve()
	if err != nil {
		return err
	}
	if len(more) != 2 {
		return errors.New("full suite needs two private workloads")
	}
	for i, c := range more {
		if c.ID != fmt.Sprintf("private-%d", i+1) || !c.Workload {
			return errors.New("expected private-1 and private-2 workloads")
		}
		for _, f := range c.Files {
			if f.URL != "" {
				return errors.New("private inputs must be local")
			}
		}
		s.sources[c.ID] = m.Directory
		s.run.Expected[c.ID] = m.Expected[c.ID]
	}
	s.run.Cases = append(s.run.Cases, more...)
	return nil
}

func (s *session) collect(ctx context.Context, pins []record.Tool, start process) error {
	parent := filepath.Join(s.base, "runs")
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	if err := external(parent); err != nil {
		return err
	}
	r := &s.run
	dest, err := os.MkdirTemp(parent, r.Mode+"-")
	if err != nil {
		return err
	}
	fmt.Println(dest)
	r.Version = record.Schema
	r.Started = time.Now().UTC().Format(time.RFC3339)
	r.Host = strings.Join([]string{
		output("sw_vers", "-productVersion"), runtime.GOARCH,
		output("sysctl", "-n", "machdep.cpu.brand_string"), output("sysctl", "-n", "hw.memsize"),
		record.Digest([]byte(output("hostname")))[:12],
	}, " ")
	r.Go = runtime.Version()
	r.Revision = output("git", "describe", "--always", "--dirty")
	r.Environment = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "LANG=C", "TZ=UTC", "HOME=."}
	r.Tools = corpus.Tools(s.base, pins)
	r.Timeout = s.timeout.String()
	rounds := 2
	if r.Mode == "measure" {
		rounds = 5
	}
	for round := 1; round <= rounds; round++ {
		for _, c := range r.Cases {
			for i := range names {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				name := names[(i+round-1)%len(names)]
				fmt.Fprintf(os.Stderr, "%d/%d %s %s\\n", round, rounds, c.ID, name)
				trial, err := s.one(ctx, dest, c, name, round, start)
				if err != nil {
					return err
				}
				r.Trials = append(r.Trials, trial)
				if err = write(filepath.Join(dest, "run.json"), r); err != nil {
					return err
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
			}
		}
	}
	return regenerate(dest)
}

func (s *session) one(ctx context.Context, dest string, c record.Case, name string, round int, start process) (record.Trial, error) {
	trial := record.Trial{CaseID: c.ID, Identity: c.Identity(), Tool: name, Round: round}
	logs := filepath.Join(dest, trialName(round, c.ID, name))
	if err := os.Mkdir(logs, 0700); err != nil {
		return trial, err
	}
	tool := s.run.Tools[name]
	command, err := adapter.Prepare(c, tool, s.run.Tools["java"].Path)
	if err != nil {
		return trial, err
	}
	trial.Command = command
	if command.Path == "" || tool.Path == "" {
		trial.Capture.Failure = "missing tool or checksum mismatch"
		return trial, nil
	}
	trial.Capture, err = execute(ctx, s.timeout, c, command, logs, s.sources[c.ID], s.base, s.run.Environment, start)
	return trial, err
}

type process func(context.Context, record.Invocation, string, string, []string) record.Capture

func execute(ctx context.Context, timeout time.Duration, c record.Case, in record.Invocation, logs, source, base string, env []string, start process) (record.Capture, error) {
	work, err := os.MkdirTemp(logs, "work-")
	if err != nil {
		return record.Capture{}, err
	}
	defer os.RemoveAll(work)
	if err = corpus.Stage(c, source, base, work); err != nil {
		return record.Capture{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result := start(ctx, in, work, logs, env)
	return result, corpus.Stage(c, source, base, "")
}
