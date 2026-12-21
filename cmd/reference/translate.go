package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
	"github.com/korya/gotla/internal/conformance/sany"
	"github.com/korya/gotla/internal/conformance/translation"
)

const pluscalFixtures = "testdata/pluscal"

type translationFacts struct {
	Algorithm, Translation, RawTree, BodySHA256 string
}

type translationTrial struct {
	Native                        *algorithmFacts `json:",omitempty"`
	Path, SourceSHA256, Directory string
	translationFacts
	SavedBodyChanged bool
	Rejection        string
	Failure          string
}

type translationProbe struct {
	trees   map[string][]string
	tools   map[string]record.Tool
	timeout time.Duration
	start   process
}

// Keep each invocation's stdout, stderr and generated files separate. Java
// may create a backup and -writeAST always uses the same output filename.
func (p translationProbe) invoke(ctx context.Context, dir, name, input, main string, args ...string) (record.Capture, error) {
	if err := ctx.Err(); err != nil {
		return record.Capture{}, err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return record.Capture{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(input), 0600); err != nil {
		return record.Capture{}, err
	}
	argv := []string{"-Djava.io.tmpdir=" + dir, "-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-XX:ActiveProcessorCount=2", "-cp", p.tools["tlc"].Path, main}
	argv = append(append(argv, args...), name)
	child, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	raw := p.start(child, record.Invocation{Path: p.tools["java"].Path, Args: argv}, dir, dir, []string{"PATH=/usr/bin:/bin", "HOME=.", "LC_ALL=C", "TZ=UTC"})
	if raw.Failure != "" {
		return raw, errors.New(raw.Failure)
	}
	return raw, child.Err()
}

func readTranslationFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, runner.MaxLog+1))
	if len(b) > runner.MaxLog {
		return "", errors.New("translation output limit exceeded")
	}
	return string(b), err
}

func (p translationProbe) translate(ctx context.Context, dir, name, input string) (string, error) {
	raw, err := p.invoke(ctx, dir, name, input, "pcal.trans", "-nocfg")
	if err != nil {
		return "", err
	}
	if raw.Exit != 0 || !strings.Contains(raw.Stdout, "Translation completed.") {
		return "", fmt.Errorf("translation exit %d in %s", raw.Exit, filepath.Base(dir))
	}
	return readTranslationFile(filepath.Join(dir, name))
}

func (p translationProbe) observe(ctx context.Context, dir, name, input string, row *translationTrial) (translation.Block, error) {
	first, err := p.translate(ctx, filepath.Join(dir, "fresh"), name, input)
	if err != nil {
		return translation.Block{}, err
	}
	b, err := translation.Extract(first)
	if err != nil {
		return b, err
	}
	if err = b.ValidateFresh(); err != nil {
		return b, err
	}
	row.Algorithm, row.Translation, row.BodySHA256 = b.Algorithm, b.Translation, record.Digest([]byte(b.Body))
	again, err := p.translate(ctx, filepath.Join(dir, "repeat"), name, first)
	if err != nil {
		return b, err
	}
	if first != again {
		return b, errors.New("second translation changed bytes")
	}
	astDir := filepath.Join(dir, "tree")
	raw, err := p.invoke(ctx, astDir, name, first, "pcal.trans", "-nocfg", "-writeAST")
	if err != nil {
		return b, err
	}
	// The pinned -writeAST path exits 255 even after a successful dump.
	// Require its message and a complete new file in this isolated directory.
	if raw.Exit != 255 || !strings.Contains(raw.Stdout, "Wrote file AST.tla.") {
		return b, fmt.Errorf("unexpected tree export (exit %d)", raw.Exit)
	}
	text, err := readTranslationFile(filepath.Join(astDir, "AST.tla"))
	if err != nil {
		return b, err
	}
	tree, err := translation.RawTree(text)
	if err != nil {
		return b, err
	}
	if strings.HasPrefix(row.Path, pluscalFixtures+"/") && strings.Join(p.trees[strings.TrimSuffix(name, ".tla")], "\n") != tree {
		return b, errors.New("exported tree differs from reviewed fixture")
	}
	row.RawTree = translation.Checksum(tree)
	return b, nil
}

func (p translationProbe) catalogCase(ctx context.Context, dir string, row *translationTrial, input string, want translationFacts) error {
	saved, err := translation.Extract(input)
	if err != nil {
		return err
	}
	name := filepath.Base(row.Path)
	fresh, err := p.observe(ctx, dir, name, saved.Before+saved.After, row)
	if err != nil {
		return err
	}
	if row.translationFacts != want {
		return fmt.Errorf("reference drift: got %+v, want %+v", row.translationFacts, want)
	}
	out, err := p.translate(ctx, filepath.Join(dir, "saved"), name, input)
	if err != nil {
		return err
	}
	regenerated, err := translation.Extract(out)
	if err != nil {
		return err
	}
	if fresh.Body != regenerated.Body {
		return errors.New("saved and fresh translations differ")
	}
	if saved.Footer != regenerated.Footer {
		return errors.New("end marker changed")
	}
	if saved.Algorithm == "" {
		if regenerated.Header != saved.Header {
			return errors.New("legacy marker changed")
		}
	} else if fresh.Algorithm != regenerated.Algorithm || fresh.Translation != regenerated.Translation {
		return errors.New("regenerated checksums differ")
	}
	row.SavedBodyChanged = saved.Body != fresh.Body
	return nil
}

func (p translationProbe) fixture(ctx context.Context, dir string, row *translationTrial, input string) error {
	stem := strings.TrimSuffix(row.Path, ".input.tla")
	name := filepath.Base(stem) + ".tla"
	rejection, err := os.ReadFile(stem + ".error.txt")
	if err == nil {
		raw, err := p.invoke(ctx, filepath.Join(dir, "reject"), name, input, "pcal.trans", "-nocfg")
		if err != nil {
			return err
		}
		want := strings.TrimSpace(string(rejection))
		if raw.Exit != 255 || want == "" || !strings.Contains(raw.Stdout+raw.Stderr, want) {
			return fmt.Errorf("expected diagnostic %q, exit %d", want, raw.Exit)
		}
		after, err := readTranslationFile(filepath.Join(dir, "reject", name))
		if err != nil {
			return err
		}
		if after != input {
			return errors.New("rejected source changed")
		}
		row.Rejection = want
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	want, err := os.ReadFile(stem + ".expected.tla")
	if err != nil {
		return err
	}
	b, err := p.observe(ctx, dir, name, input, row)
	if err != nil {
		return err
	}
	// Java emits one trailing space on a freshly inserted end marker.
	if b.Before+b.Header+b.Body+strings.TrimRight(b.Footer, " \n")+"\n"+b.After != string(want) {
		return errors.New("generated module differs from reviewed fixture")
	}
	module := b.Before + b.Header + b.Body + b.Footer + b.After
	if err := p.validate(ctx, filepath.Join(dir, "validate"), name, module, ""); err != nil {
		return err
	}
	if name == "SwitchP.tla" {
		sourceEdit := strings.Replace(module, ":= TRUE", ":= FALSE", 1)
		if err := p.validate(ctx, filepath.Join(dir, "source-edit"), name, sourceEdit, "The PlusCal algorithm in module SwitchP has changed"); err != nil {
			return err
		}
		bodyEdit := strings.Replace(module, "flag' = TRUE", "flag' = FALSE", 1)
		return p.validate(ctx, filepath.Join(dir, "body-edit"), name, bodyEdit, "The TLA+ translation in module SwitchP has changed")
	}
	return nil
}

func (p translationProbe) validate(ctx context.Context, dir, name, input, warning string) error {
	raw, err := p.invoke(ctx, dir, name, input, "tla2sany.SANY")
	if err != nil {
		return err
	}
	if err := sany.Check(strings.TrimSuffix(name, ".tla"), raw, ""); err != nil {
		return err
	}
	log := raw.Stdout + raw.Stderr
	warned := strings.Contains(log, "!! WARNING: The PlusCal") || strings.Contains(log, "!! WARNING: The TLA+ translation")
	if warned != (warning != "") || !strings.Contains(log, warning) {
		return fmt.Errorf("unexpected SANY checksum diagnostic in %s", filepath.Base(dir))
	}
	return nil
}

func (s *session) translationSurvey(ctx context.Context, pins []record.Tool) error {
	tools := corpus.Tools(s.base, pins)
	if err := verifyTool(tools, "tlc"); err != nil {
		return err
	}
	var catalog compatibility.Catalog
	if err := corpus.Read("testdata/compatibility/catalog.json", &catalog); err != nil {
		return err
	}
	inputs, err := compatibility.Load(os.DirFS(filepath.Join(s.base, "compatibility", "examples")), catalog.Files, false)
	if err != nil {
		return err
	}
	var expected map[string]translationFacts
	if err = corpus.Read(pluscalFixtures+"/catalog.json", &expected); err != nil {
		return err
	}
	paths := slices.Sorted(maps.Keys(expected))
	fixtures, err := filepath.Glob(pluscalFixtures + "/*.input.tla")
	if err != nil {
		return err
	}
	if len(paths) != 35 || len(fixtures) < 12 {
		return errors.New("incomplete PlusCal reference suite")
	}
	dir, err := os.MkdirTemp(s.base, "translate-")
	if err != nil {
		return err
	}
	fmt.Println(dir)
	probe := translationProbe{tools: tools, timeout: s.timeout, start: runner.Run}
	if err := corpus.Read(pluscalFixtures+"/trees.json", &probe.trees); err != nil {
		return err
	}
	var rows []translationTrial
	failures, changed, treeDiff, rejected := 0, 0, 0, 0
	for _, path := range append(paths, fixtures...) {
		if err := ctx.Err(); err != nil {
			return err
		}
		want, example := expected[path]
		var data []byte
		if example {
			data = inputs[path]
			if len(data) == 0 {
				return fmt.Errorf("missing pinned input %s", path)
			}
		} else {
			data, err = os.ReadFile(path)
			if err != nil {
				return err
			}
		}
		row := translationTrial{Path: path, SourceSHA256: record.Digest(data), Directory: fmt.Sprintf("%03d", len(rows))}
		work := filepath.Join(dir, row.Directory)
		if err = os.Mkdir(work, 0700); err != nil {
			return err
		}
		if example {
			err = probe.catalogCase(ctx, work, &row, string(data), want)
		} else {
			err = probe.fixture(ctx, work, &row, string(data))
		}
		if err == nil {
			err = probe.native(ctx, work, &row, string(data), example)
		}
		if err != nil {
			row.Failure = err.Error()
			failures++
			fmt.Printf("%s: %v\n", path, err)
		} else if example {
			if row.SavedBodyChanged {
				changed++
			}
			if row.RawTree != row.Algorithm {
				treeDiff++
			}
		} else if row.Rejection != "" {
			rejected++
		}
		rows = append(rows, row)
	}
	if err = verifyTool(tools, "tlc"); err != nil {
		return err
	}
	if err = write(filepath.Join(dir, "results.json"), map[string]any{"Options": []string{"-nocfg"}, "TreeOptions": []string{"-nocfg", "-writeAST"}, "Revision": catalog.Revision, "Java": tools["java"], "Jar": tools["tlc"], "Cases": rows}); err != nil {
		return err
	}
	fmt.Printf("%d examples (%d saved bodies changed, %d raw tree mismatches), %d fixtures (%d expected errors), %d failures\n", len(paths), changed, treeDiff, len(fixtures), rejected, failures)
	if failures > 0 {
		return errors.New("PlusCal reference comparison failed")
	}
	return ctx.Err()
}
