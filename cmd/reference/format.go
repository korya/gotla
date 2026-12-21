package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/formatting"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
	"github.com/korya/gotla/internal/conformance/runner"
	"github.com/korya/gotla/internal/conformance/sany"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/verify"
)

type formatProbe struct {
	*session
	dir   string
	tool  record.Tool
	tools map[string]record.Tool
	libs  map[string][]byte
}

type formatOutcome struct {
	Path, Status, SANY, Detail string
	Variants                   int
}

func (p formatProbe) capture(ctx context.Context, dir string, cmd record.Invocation, env ...string) record.Capture {
	child, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	return runner.Run(child, cmd, dir, dir, append([]string{"PATH=/usr/bin:/bin", "HOME=.", "LC_ALL=C", "TZ=UTC"}, env...))
}

func (p formatProbe) preview(ctx context.Context, dir, name, procs string) (string, error) {
	cap := p.capture(ctx, dir, record.Invocation{Path: p.tool.Path, Args: []string{"fmt", name}}, "GOMAXPROCS="+procs)
	if cap.Failure != "" || cap.Exit != 0 || cap.Stderr != "" || cap.Stdout == "" {
		return "", fmt.Errorf("fmt exit %d %s %s", cap.Exit, cap.Failure, cap.Stderr)
	}
	return cap.Stdout, nil
}

func (p formatProbe) checkSANY(ctx context.Context, dir, name string) error {
	root := strings.TrimSuffix(name, ".tla")
	// SANY extracts standard modules into java.io.tmpdir. Parallel
	// invocations must not share or overwrite those files.
	tmp, err := os.MkdirTemp(dir, "sany-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	raw := p.capture(ctx, dir, record.Invocation{Path: p.tools["java"].Path, Args: []string{"-Djava.io.tmpdir=" + tmp, "-XX:ActiveProcessorCount=2", "-cp", p.tools["tlc"].Path, "tla2sany.SANY", name}})
	if err := sany.Check(root, raw, ""); err != nil {
		log := strings.TrimSpace(raw.Stdout + "\n" + raw.Stderr)
		return fmt.Errorf("%w: %s", err, log[max(len(log)-500, 0):])
	}
	return nil
}

// Compare only one edited root per trial. Keep the dependency bytes fixed.
func (p formatProbe) example(ctx context.Context, path string, files map[string][]byte) (r formatOutcome) {
	r.Path = path
	r.Status = "failed"
	name := filepath.Base(path)
	original := string(files[path])
	f, e := source.New(name, original)
	if e != nil {
		r.Status = "parse"
		r.Detail = e.Error()
		return
	}
	t, e := parser.Parse(ctx, f)
	if e != nil {
		r.Status = "parse"
		r.Detail = e.Error()
		return
	}
	if err := verify.Preflight(t); err != nil {
		r.Status = "unsupported"
		r.Detail = err.Error()
		return
	}
	dir, err := os.MkdirTemp(p.dir, "module-")
	if err != nil {
		r.Detail = err.Error()
		return
	}
	defer os.RemoveAll(dir)
	depot := dir
	dir = filepath.Join(depot, filepath.Dir(path))
	for file, raw := range (compatibility.Pair{Module: path}).Tree(files, p.libs) {
		dst := filepath.Join(depot, file)
		if err = os.MkdirAll(filepath.Dir(dst), 0700); err == nil {
			err = os.WriteFile(dst, raw, 0600)
		}
		if err != nil {
			r.Detail = err.Error()
			return
		}
	}
	candidate, err := p.preview(ctx, dir, name, "1")
	if err != nil {
		r.Detail = err.Error()
		return
	}
	if !formatting.SameTranslations(original, candidate) {
		r.Detail = "saved translation bytes changed"
		return
	}
	cf, ce := source.New(name, candidate)
	if ce != nil {
		r.Detail = ce.Error()
		return
	}
	u, ce := parser.Parse(ctx, cf)
	if ce != nil {
		r.Detail = ce.Error()
		return
	}
	if err = verify.Compare(t, u); err != nil {
		r.Detail = err.Error()
		return
	}
	again, err := p.preview(ctx, dir, name, "4")
	if err != nil || candidate != again {
		r.Detail = "process drift"
		return
	}
	before := p.checkSANY(ctx, dir, name)
	target := filepath.Join(dir, name)
	trial := func(input string) error {
		if err := os.WriteFile(target, []byte(input), 0600); err != nil {
			return err
		}
		got, err := p.preview(ctx, dir, name, "2")
		if err != nil {
			return err
		}
		if got != candidate {
			return errors.New("canonical output differs")
		}
		return nil
	}
	formatting.Variants(t, func(v string) {
		if err != nil {
			return
		}
		vf, ve := source.New(name, v)
		if ve != nil {
			return
		}
		u, ve := parser.Parse(ctx, vf)
		if ve == nil && verify.Compare(t, u) == nil {
			r.Variants++
			err = trial(v)
		}
	})
	if err == nil {
		err = trial(candidate)
	}
	if err != nil {
		r.Detail = err.Error()
		return
	}
	after := p.checkSANY(ctx, dir, name)
	switch {
	case before != nil:
		r.SANY = "inconclusive"
		r.Detail = before.Error()
	case after != nil:
		r.SANY = "regression"
		r.Detail = after.Error()
		return
	default:
		r.SANY = "paired"
	}
	r.Status = "changed"
	if candidate == original {
		r.Status = "clean"
	}
	return
}

func (p formatProbe) model(ctx context.Context, c record.Case) error {
	for _, formatted := range []bool{false, true} {
		dir, err := os.MkdirTemp(p.dir, "model-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err = corpus.Stage(c, p.sources[c.ID], p.base, dir); err != nil {
			return err
		}
		name := c.Root + ".tla"
		path := filepath.Join(dir, name)
		// Exercise a real change outside the saved algorithm and translation.
		if c.Root == "Switch" {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err = os.WriteFile(path, []byte(strings.Replace(string(raw), "NeverSet == ~flag", "NeverSet==~flag", 1)), 0600); err != nil {
				return err
			}
		}
		if formatted {
			candidate, err := p.preview(ctx, dir, name, "1")
			if err != nil {
				return err
			}
			if c.Root == "Switch" && !strings.Contains(candidate, "NeverSet == ~flag") {
				return errors.New("Switch edit missing")
			}
			if err = os.WriteFile(path, []byte(candidate), 0600); err != nil {
				return err
			}
		}
		if err = p.checkSANY(ctx, dir, name); err != nil {
			return err
		}
		cmd, err := adapter.Prepare(c, p.tools["tlc"], p.tools["java"].Path)
		if err != nil {
			return err
		}
		o, err := adapter.Decode(c, "tlc", p.capture(ctx, dir, cmd))
		if err != nil {
			return err
		}
		if err = compare.Match(c, p.run.Expected[c.ID], "tlc", o); err != nil {
			return err
		}
		if err = replay.Check(c, o); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) formatSurvey(ctx context.Context, path string, pins []record.Tool) error {
	tool, err := binary(path)
	if err != nil {
		return err
	}
	tools := corpus.Tools(s.base, pins)
	if err = verifyTool(tools, "tlc"); err != nil {
		return err
	}
	var catalog compatibility.Catalog
	if err = corpus.Read("testdata/compatibility/catalog.json", &catalog); err != nil {
		return err
	}
	inputs, err := compatibility.Load(os.DirFS(filepath.Join(s.base, "compatibility", "examples")), catalog.Files, false)
	if err != nil {
		return err
	}
	libs, err := compatibility.Load(os.DirFS(filepath.Join(s.base, "inputs")), catalog.Libraries, true)
	if err != nil {
		return err
	}
	var paths []string
	for name := range inputs {
		if filepath.Ext(name) == ".tla" {
			paths = append(paths, name)
		}
	}
	slices.Sort(paths)
	dir, err := os.MkdirTemp(s.base, "format-")
	if err != nil {
		return err
	}
	fmt.Println(dir)
	p := formatProbe{s, dir, tool, tools, libs}
	models := map[string]string{}
	for _, c := range s.run.Cases {
		if s.run.Expected[c.ID].Kind == "syntax-error" {
			continue
		}
		if err = p.model(ctx, c); err != nil {
			models[c.ID] = err.Error()
			fmt.Println(c.ID, err)
		} else {
			models[c.ID] = "paired"
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	rows := make([]formatOutcome, len(paths))
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Go(func() {
			for i := worker; i < len(paths) && ctx.Err() == nil; i += 4 {
				rows[i] = p.example(ctx, paths[i], inputs)
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err = checkBuild(tool); err != nil {
		return err
	}
	if err = write(filepath.Join(dir, "results.json"), map[string]any{"Revision": catalog.Revision, "Candidate": tool, "Models": models, "Modules": rows}); err != nil {
		return err
	}
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Status]++
		if r.SANY != "" {
			counts[r.SANY]++
		}
		counts["variants"] += r.Variants
	}
	fmt.Println(counts)
	if err := formatGate(models, counts); err != nil {
		return err
	}
	fmt.Printf("%d paired SANY and TLC models\n", len(models))
	return nil
}

func formatGate(models map[string]string, counts map[string]int) error {
	for _, id := range []string{"Counter-Bounded", "Switch-Switch", "Outer-Layout", "Inner-Layout"} {
		if models[id] != "paired" {
			return fmt.Errorf("missing required pair %s", id)
		}
	}
	for _, v := range models {
		if v != "paired" {
			return errors.New("reference comparison failed")
		}
	}
	if counts["failed"] != 0 || counts["paired"] == 0 || counts["variants"] == 0 {
		return errors.New("formatting comparison failed")
	}
	return nil
}
