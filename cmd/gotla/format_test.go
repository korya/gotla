package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/app/formatfile"
	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/files"
	"github.com/korya/gotla/internal/format"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/testbinary"
	"github.com/korya/gotla/internal/verify"
)

func formatHelpers(t *testing.T, p *projectCLI) (func(int, string, ...string) string, func(string, string) os.FileInfo) {
	run := func(code int, wantErr string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), p.binary, append([]string{"fmt"}, args...)...)
		cmd.Dir = p.dir
		cmd.Env = []string{"PATH=/nonexistent", "HOME=" + p.root}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || wantErr == "" && stderr.Len() != 0 || !strings.Contains(stderr.String(), wantErr) || code != 0 && len(out) != 0 {
			t.Fatalf("%q: %v stdout=%q stderr=%s", args, err, out, stderr.String())
		}
		return string(out)
	}
	assertFile := func(name, want string) os.FileInfo {
		t.Helper()
		path := filepath.Join(p.dir, name)
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s changed: %q (%v)", path, got, err)
		}
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	return run, assertFile
}

func testFormatting(t *testing.T, p *projectCLI) {
	for _, tc := range testbinary.FormatCases(t, "../../testdata/format") {
		t.Run(tc.Name, func(t *testing.T) {
			run, assertFile := formatHelpers(t, p)
			stem, _, _ := strings.Cut(tc.Name, ".")
			name := "fixture-" + stem + ".tla"
			if err := os.WriteFile(p.path(name), []byte(tc.Input), 0600); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(p.path(name))
			before := assertFile(name, tc.Input)
			if got := run(0, "", name); got != tc.Expected {
				t.Fatalf("preview: %q", got)
			}
			if tc.Input != tc.Expected {
				run(1, "needs formatting", "--check", name)
			} else {
				run(0, "", "--check", name)
			}
			if !os.SameFile(before, assertFile(name, tc.Input)) {
				t.Fatal("read-only command replaced source")
			}
			if run(0, "", "--write", name) != "" {
				t.Fatal("write produced output")
			}
			saved := assertFile(name, tc.Expected)
			run(0, "", "--check", name)
			run(0, "", "--write", name)
			if !os.SameFile(saved, assertFile(name, tc.Expected)) {
				t.Fatal("clean write replaced source")
			}
		})
	}
	for _, tc := range []struct {
		name, body string
		code       int
	}{
		{"empty", "", 3}, {"encoding", "\xff", 3}, {"missing header", "A==1\n====", 3},
		{"truncated", "---- MODULE Bad ----\nA==1", 3},
		{"string", "---- MODULE Bad ----\nA==\"oops\n====", 3},
		{"comment", "---- MODULE Bad ----\n(* (* nested *)\n====", 3},
		{"incomplete", "---- MODULE Bad ----\nA==IF x THEN y\n====", 3},
		{"unmatched", "---- MODULE Bad ----\nA==[1,2}\n====", 3},
		{"legacy orphan", "---- MODULE Bad ----\n\\***** END TRANSLATION\n====", 2},
		{"legacy nested", "---- MODULE Bad ----\n\\** BEGIN TRANSLATION\n\\* BEGIN TRANSLATION\n\\** END TRANSLATION\n====", 2},
		{"dangling end", "---- MODULE Bad ----\n\\* END TRANSLATION\n====", 2},
		{"nested markers", "---- MODULE Bad ----\n\\* BEGIN TRANSLATION\n\\* BEGIN TRANSLATION\n\\* END TRANSLATION\n====", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run, assertFile := formatHelpers(t, p)
			const name = "Bad.tla"
			if err := os.WriteFile(p.path(name), []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(p.path(name))
			before := assertFile(name, tc.body)
			for _, args := range [][]string{{name}, {name, "--check"}, {name, "--write"}} {
				diagnostic := name
				if tc.code == 2 {
					diagnostic = "translation"
				}
				run(tc.code, diagnostic, args...)
				if !os.SameFile(before, assertFile(name, tc.body)) {
					t.Fatal("failed command replaced source")
				}
			}
		})
	}
	run, assertFile := formatHelpers(t, p)
	const file = "Sample.tla"
	const raw = "---- MODULE Sample ----\r\nEXTENDS Absent\r\nA==1\r\n===="
	p.write(file, raw)
	before := assertFile(file, raw)
	preview := run(0, "", file)
	if preview != strings.Replace(raw, "A==1", "A == 1", 1) {
		t.Fatal(preview)
	}
	run(1, "needs formatting", "--check", file)
	for _, args := range [][]string{{}, {file, file}, {file, "--check", "--write"}, {file, "--check", "--check"}, {file, "--json"}} {
		run(3, "usage", args...)
	}
	if !os.SameFile(before, assertFile(file, raw)) {
		t.Fatal("preview replaced file")
	}
	if run(0, "", file, "--write") != "" {
		t.Fatal("unexpected output")
	}
	after := assertFile(file, preview)
	if before.Mode() != after.Mode() {
		t.Fatal("permissions changed")
	}
	run(0, "", file, "--check")
	run(0, "", "--write", file)
	if !os.SameFile(after, assertFile(file, preview)) {
		t.Fatal("replaced clean file")
	}
	for _, flag := range []string{"--check", "--write"} {
		run(3, "Syntax.tla", "Syntax.tla", flag)
		assertFile("Syntax.tla", p.orig["Syntax.tla"])
		bad := "---- MODULE Sample ----\n\\* BEGIN TRANSLATION\nA==1\n===="
		p.write(file, bad)
		run(2, "translation", file, flag)
		assertFile(file, bad)
	}
	run(3, "missing.tla", "missing.tla")
	run(4, "regular file", ".", "--write")
	if err := os.Symlink(file, p.path("alias.tla")); err == nil {
		run(4, "regular file", "alias.tla", "--write")
	}
	frozen := p.orig["Switch.tla"]
	p.write("Switch.tla", strings.Replace(frozen, "NeverSet == ~flag", "NeverSet==~flag", 1))
	if got := run(0, "", "Switch.tla"); got != frozen {
		t.Fatal(got)
	}
	run(0, "", "Switch.tla", "--write")
	assertFile("Switch.tla", frozen)
	for _, name := range []string{"Inner", "Outer"} {
		run(0, "", name+".tla", "--write")
		status := 0
		if name == "Inner" {
			status = 3
		}
		p.run(status, "check", p.path(name+".tla"), "--config", p.path("Layout.cfg"))
	}
}

func BenchmarkFormatFile(b *testing.B) {
	op := formatfile.Operations{
		Open: files.OpenSource, Parse: parser.Parse, Preflight: verify.Preflight,
		Render: format.Render, Compare: verify.Compare,
	}
	for _, name := range []string{"Counter", "Switch", "Values"} {
		b.Run(name, func(b *testing.B) {
			req := authoring.Request{Path: "../../testdata/models/" + name + ".tla"}
			for b.Loop() {
				if _, e := op.Run(b.Context(), req); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

// A candidate can parse and remain stable while changing the model. Check the
// actual wiring on corruptions a token-only comparator would accept.
func TestFormatGuardIntegration(t *testing.T) {
	for _, pair := range [][2]string{
		{`P == \/ /\ FALSE
        /\ \/ FALSE
           \/ TRUE`, `P == \/ /\ FALSE
        /\ \/ FALSE
     \/ TRUE`},
		{"K == 1 \\* note", "K == 1\n\\* note"},
		{"\\* BEGIN TRANSLATION\nK==1\n\\* END TRANSLATION", "\\* BEGIN TRANSLATION\nK == 1\n\\* END TRANSLATION"},
	} {
		wrap := func(body string) string { return "---- MODULE Sample ----\n" + body + "\n====\n" }
		path := filepath.Join(t.TempDir(), "Sample.tla")
		original := wrap(pair[0])
		if err := os.WriteFile(path, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		op := formatfile.Operations{Open: files.OpenSource, Parse: parser.Parse, Preflight: verify.Preflight, Compare: verify.Compare,
			Render: func(context.Context, *syntax.Tree) ([]byte, error) { return []byte(wrap(pair[1])), nil }}
		for _, mode := range []authoring.Mode{authoring.Preview, authoring.Check, authoring.Write} {
			r, e := op.Run(t.Context(), authoring.Request{Path: path, Mode: mode})
			if e == nil || e.Kind != "execution-error" || len(r.Preview) != 0 || r.Changed {
				t.Fatalf("%v accepted drift: %+v %v", mode, r, e)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != original {
				t.Fatalf("source damaged: %q %v", b, err)
			}
		}
	}
}
