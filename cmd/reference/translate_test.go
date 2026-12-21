package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/translation"
)

// The stand-in exercises the harness with no Java executable or network.
func TestTranslationSurvey(t *testing.T) {
	t.Chdir("../..")
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var trees map[string][]string
	if err := corpus.Read(pluscalFixtures+"/trees.json", &trees); err != nil {
		t.Fatal(err)
	}
	valid := read(pluscalFixtures + "/SwitchP.expected.tla")
	orig := read(pluscalFixtures + "/SwitchP.input.tla")
	block, err := translation.Extract(valid)
	if err != nil {
		t.Fatal(err)
	}
	want := translationFacts{Algorithm: "2dda068", Translation: "d625d7e3", RawTree: "2dda068", BodySHA256: record.Digest([]byte(block.Body))}
	for _, tc := range []struct{ scenario, wantError string }{
		{"positive", ""}, {"catalog", ""}, {"negative", ""}, {"wrong diagnostic", "expected diagnostic"},
		{"unexpected success", "expected diagnostic"}, {"missing output", "ordered translation"},
		{"timeout", "deadline"}, {"process failure", "output limit"}, {"cancelled", "canceled"},
		{"second drift", "second translation"}, {"wrong tree", "exported tree"}, {"missing tree", "AST.tla"},
		{"tree exit", "tree export"}, {"missing warning", "diagnostic"}, {"body warning", "diagnostic"},
		{"unexpected warning", "diagnostic"}, {"rejected SANY", "SANY"}, {"edited body", "checksum"},
		{"reference drift", "reference drift"}, {"saved mismatch", "saved and fresh"}, {"modified rejection", "rejected source"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			p := translationProbe{timeout: time.Second, trees: trees, tools: map[string]record.Tool{"java": {Path: "java"}, "tlc": {Path: "pin.jar"}}}
			p.start = func(ctx context.Context, in record.Invocation, dir, logs string, env []string) record.Capture {
				if dir != logs || in.Path != "java" || !slices.Contains(in.Args, "pin.jar") {
					t.Fatal(in)
				}
				phase := filepath.Base(dir)
				name := in.Args[len(in.Args)-1]
				path := filepath.Join(dir, name)
				writeFile := func(file, text string) {
					if err := os.WriteFile(file, []byte(text), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if tc.scenario == "timeout" {
					<-ctx.Done()
					return record.Capture{}
				}
				if tc.scenario == "process failure" {
					return record.Capture{Failure: "output limit"}
				}
				if slices.Contains(in.Args, "tla2sany.SANY") {
					log := "Semantic processing of module SwitchP\n"
					if tc.scenario == "rejected SANY" {
						return record.Capture{Exit: 1}
					}
					if phase == "source-edit" && tc.scenario != "missing warning" || tc.scenario == "unexpected warning" {
						log += "!! WARNING: The PlusCal algorithm in module SwitchP has changed\n"
					}
					if phase == "body-edit" && tc.scenario != "body warning" {
						log += "!! WARNING: The TLA+ translation in module SwitchP has changed\n"
					}
					return record.Capture{Stdout: log}
				}
				if !slices.Contains(in.Args, "pcal.trans") || !slices.Contains(in.Args, "-nocfg") {
					t.Fatal(in)
				}
				if phase == "reject" {
					msg := read(pluscalFixtures + "/Broken.error.txt")
					if tc.scenario == "wrong diagnostic" {
						msg = "different"
					}
					if tc.scenario == "modified rejection" {
						writeFile(path, "damaged")
					}
					if tc.scenario == "unexpected success" {
						return record.Capture{Stdout: msg}
					}
					return record.Capture{Exit: 255, Stdout: msg}
				}
				if phase == "tree" {
					if !slices.Contains(in.Args, "-writeAST") {
						t.Fatal(in)
					}
					tree := strings.Join(trees["SwitchP"], "\n")
					if tc.scenario == "wrong tree" {
						tree = "[type |-> 1]"
					}
					if tc.scenario != "missing tree" {
						writeFile(filepath.Join(dir, "AST.tla"), "---- MODULE AST ----\nast == \n"+tree+"\n==========================\n")
					}
					code := 255
					if tc.scenario == "tree exit" {
						code = 0
					}
					return record.Capture{Exit: code, Stdout: "Wrote file AST.tla."}
				}
				if phase == "fresh" && read(path) != orig {
					t.Fatal("old block was not removed")
				}
				generated := valid
				if tc.scenario == "second drift" && phase == "repeat" {
					generated += "\n"
				}
				if tc.scenario == "edited body" || tc.scenario == "saved mismatch" && phase == "saved" {
					generated = strings.Replace(generated, "flag' = TRUE", "flag' = FALSE", 1)
				}
				if tc.scenario != "missing output" {
					writeFile(path, generated)
				}
				return record.Capture{Stdout: "Translation completed."}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.scenario == "cancelled" {
				cancel()
			}
			if tc.scenario == "timeout" {
				p.timeout = time.Millisecond
			}
			var err error
			switch tc.scenario {
			case "catalog", "reference drift", "saved mismatch":
				expected := want
				if tc.scenario == "reference drift" {
					expected.Algorithm = "other"
				}
				err = p.catalogCase(ctx, t.TempDir(), &translationTrial{Path: "example/SwitchP.tla"}, valid, expected)
			case "negative", "wrong diagnostic", "unexpected success", "modified rejection":
				path := pluscalFixtures + "/Broken.input.tla"
				err = p.fixture(ctx, t.TempDir(), &translationTrial{Path: path}, read(path))
			default:
				err = p.fixture(ctx, t.TempDir(), &translationTrial{Path: pluscalFixtures + "/SwitchP.input.tla"}, orig)
			}
			if (err == nil) != (tc.wantError == "") || err != nil && !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("got %v, want %q", err, tc.wantError)
			}
		})
	}
}
