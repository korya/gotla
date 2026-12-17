package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/adapter"
	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

const surveyFile = "survey.json"
const surveyBudget = 6 * time.Second
const surveyJobs = 5
const surveyRounds = 2

type observation struct {
	Name, Key, Stage string
	Round            int
	Command          record.Invocation
	Env              []string
	Raw              record.Capture
	Binding          string
}
type survey struct {
	Side, Profile, Platform, Started, Revision, Reviews string
	Tools                                               map[string]record.Tool
	Inventory                                           compat.Inventory
	Trials                                              []observation
}

func surveyInputs() (compat.Catalog, string, error) {
	var c compat.Catalog
	data, err := os.ReadFile("testdata/compatibility/catalog.json")
	if err != nil {
		return c, "", err
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return c, "", err
	}
	pins, err := os.ReadFile("testdata/tools.json")
	profile := fmt.Sprintf("v1 %s %s %s workers=1 jobs=%d rounds=%d 512MiB local-first", record.Digest(data), record.Digest(pins), surveyBudget, surveyJobs, surveyRounds)
	return c, profile, err
}

func schedule(inv compat.Inventory, side string) []observation {
	stages := []string{"sany", "tlc"}
	if side == "candidate" {
		stages = []string{"validate", "check"}
	}
	var trials []observation
	for round := 1; round <= surveyRounds; round++ {
		for i, p := range inv.Pairs {
			for _, stage := range stages {
				trials = append(trials, observation{Name: fmt.Sprintf("%03d-%d-%s", i, round, stage), Key: p.Key(), Stage: stage, Round: round})
			}
		}
	}
	return trials
}

func (s survey) streams() []string {
	var names []string
	for _, t := range s.Trials {
		names = append(names, t.Name)
	}
	return names
}

func surveyTree(root string, tree map[string][]byte, strict bool) error {
	expected := map[string]bool{}
	for name, data := range tree {
		local := filepath.FromSlash(name)
		hash, err := fileDigest(filepath.Join(root, local))
		if err != nil || hash != record.Digest(data) {
			return fmt.Errorf("staged input changed: %s", name)
		}
		for n := local; n != "."; n = filepath.Dir(n) {
			expected[n] = true
		}
	}
	if !strict {
		return nil
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !expected[rel] || d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("unexpected candidate entry %s", path)
		}
		return nil
	})
}

type inspector func(dir string, p compat.Pair) string

func (s survey) collect(ctx context.Context, dir string, i int, p compat.Pair, tree map[string][]byte, start process, inspect inspector) error {
	return s.collectWithin(ctx, dir, i, p, tree, start, inspect, surveyBudget)
}

func (s survey) collectWithin(ctx context.Context, dir string, i int, p compat.Pair, tree map[string][]byte, start process, inspect inspector, budget time.Duration) error {
	t := &s.Trials[i]
	logs := filepath.Join(dir, t.Name)
	if err := os.Mkdir(logs, 0700); err != nil {
		return err
	}
	if p.Gap != "" {
		t.Raw = record.Capture{Exit: -1, Failure: p.Gap}
		for _, stream := range []string{"stdout", "stderr"} {
			if err := os.WriteFile(filepath.Join(logs, stream), nil, 0600); err != nil {
				return err
			}
		}
		return nil
	}
	work, err := os.MkdirTemp(logs, "work-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	root := filepath.Join(work, "tree")
	for name, data := range tree {
		dest := filepath.Join(root, name)
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if err = os.WriteFile(dest, data, 0600); err != nil {
			return err
		}
	}
	cwd := filepath.Join(root, filepath.Dir(p.Module))
	t.Command, t.Env, err = s.invocation(p, t.Stage, work)
	if err != nil {
		return err
	}
	if err = surveyTree(root, tree, true); err != nil {
		return err
	}
	child, cancel := context.WithTimeout(ctx, budget)
	t.Raw = start(child, t.Command, cwd, logs, t.Env)
	cancel()
	if t.Stage == "check" && inspect != nil {
		t.Binding = inspect(cwd, p)
	}
	return surveyTree(root, tree, s.Side == "candidate")
}

func (s survey) run(ctx context.Context, dir string, files, libs map[string][]byte, inspect inspector) error {
	var wg sync.WaitGroup
	jobs := make(chan int)
	errs := make([]error, len(s.Trials))
	for range surveyJobs {
		wg.Go(func() {
			for i := range jobs {
				p := s.Inventory.Pairs[i/2%len(s.Inventory.Pairs)]
				errs[i] = s.collect(ctx, dir, i, p, p.Tree(files, libs), runner.Run, inspect)
			}
		})
	}
	for i := range s.Trials {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("%s: %w", s.Trials[i].Name, err)
		}
	}
	return ctx.Err()
}

func surveyRequire(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestCompatibility(t *testing.T) {
	side := os.Getenv("GOTLA_COMPAT")
	if side == "" {
		t.Skip("opt in with GOTLA_COMPAT")
	}
	t.Chdir("../..")
	cat, profile, err := surveyInputs()
	surveyRequire(t, err)
	home, err := os.UserHomeDir()
	surveyRequire(t, err)
	cache := filepath.Join(home, ".local/share/gotla")
	base := os.Getenv("GOTLA_COMPAT_DIR")
	surveyRequire(t, external(base))
	if !filepath.IsAbs(base) {
		t.Fatal("use an absolute evidence directory")
	}
	if side == "report" {
		reportSurvey(t, base, profile, cat)
		return
	}
	examples := os.Getenv("GOTLA_EXAMPLES")
	if !filepath.IsAbs(examples) {
		t.Fatal("use an absolute Examples directory")
	}
	inputs := func() (map[string][]byte, map[string][]byte) {
		files, e := compat.Load(os.DirFS(examples), cat.Files, false)
		surveyRequire(t, e)
		libs, e := compat.Load(os.DirFS(filepath.Join(cache, "inputs")), cat.Libraries, true)
		surveyRequire(t, e)
		return files, libs
	}
	files, libs := inputs()
	if side == "graphs" {
		graphControl(t, cache, files, libs)
		return
	}
	inv, err := compat.Discover(files)
	surveyRequire(t, err)
	s := survey{Side: side, Profile: profile, Started: time.Now().UTC().Format(time.RFC3339), Platform: runtime.GOOS + "/" + runtime.GOARCH, Inventory: inv, Trials: schedule(inv, side)}
	var inspect inspector
	switch side {
	case "reference":
		var pins []record.Tool
		surveyRequire(t, corpus.Read("testdata/tools.json", &pins))
		tools := corpus.Tools(cache, pins)
		s.Tools = map[string]record.Tool{"tlc": tools["tlc"], "java": tools["java"]}
	case "candidate":
		tool, e := binary(os.Getenv("GOTLA_CANDIDATE"))
		surveyRequire(t, e)
		s.Tools = map[string]record.Tool{"gotla": tool}
		s.Revision, err = surveyBuild(tool)
		surveyRequire(t, err)
		reviews := surveyReviews(t)
		s.Reviews = reviews.digest()
		inspect = reviews.inspect
	default:
		t.Fatal("unknown survey side")
	}
	verify := func() {
		for k := range s.Tools {
			surveyRequire(t, verifyTool(s.Tools, k))
		}
	}
	verify()
	dir, err := os.MkdirTemp(base, side+"-")
	surveyRequire(t, err)
	t.Log(dir, inv.Manifests, inv.Modules, inv.Modes)
	surveyRequire(t, s.run(t.Context(), dir, files, libs, inspect))
	verify()
	if side == "candidate" {
		rev, e := surveyBuild(s.Tools["gotla"])
		surveyRequire(t, e)
		if rev != s.Revision {
			t.Fatal("candidate revision changed")
		}
	}
	after, other := inputs()
	if !reflect.DeepEqual(after, files) || !reflect.DeepEqual(other, libs) {
		t.Fatal("source drift")
	}
	surveyRequire(t, write(filepath.Join(dir, surveyFile), s))
	surveyRequire(t, seal(dir, surveyFile, record.Digest([]byte(profile+s.Reviews)), s.streams()))
}

func (s survey) invocation(p compat.Pair, stage, work string) (record.Invocation, []string, error) {
	var cmd record.Invocation
	var err error
	mod := filepath.Base(p.Module)
	c := record.Case{Root: strings.TrimSuffix(mod, ".tla"), Config: filepath.Base(p.Config)}
	env := []string{"HOME=" + work, "TMPDIR=" + work, "PATH=/usr/bin:/bin", "LANG=C", "LC_ALL=C", "TZ=UTC", "GOMEMLIMIT=512MiB"}
	if s.Side == "reference" {
		cmd, err = adapter.Prepare(c, s.Tools["tlc"], s.Tools["java"].Path)
		if stage == "sany" {
			cmd.Args = []string{"-cp", s.Tools["tlc"].Path, "tla2sany.SANY", mod}
		}
		cmd.Args = append([]string{"-Xmx512m", "-Djava.io.tmpdir=" + work}, cmd.Args...)
	} else {
		cmd, err = adapter.Prepare(c, s.Tools["gotla"], "")
		if stage == "validate" {
			cmd.Args = []string{"validate", mod, "--json"}
		}
	}
	return cmd, env, err
}
