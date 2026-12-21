package main

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/result"
)

func testSavedTranslation(t *testing.T, p *projectCLI) {
	check := func(code int, module, config string, extra ...string) result.Result {
		t.Helper()
		return p.run(code, append([]string{"check", p.path(module), "--config", p.path(config)}, extra...)...)
	}
	expect := func(r result.Result, file, algorithm, body, source string) {
		t.Helper()
		if len(r.Translations) != 1 {
			t.Fatalf("missing translation evidence %+v", r)
		}
		n := r.Translations[0]
		if n.File != file || n.Algorithm != algorithm || n.Body != body || n.Source != source || n.Line < 1 || n.Column < 1 || !strings.Contains(n.Hint, "gotla translate") {
			t.Fatal(n)
		}
	}
	src := p.orig["Switch.tla"]
	orig := check(1, "Switch.tla", "Switch.cfg")
	expect(orig, "Switch.tla", "match", "match", "saved-tla")
	// The source no longer sets flag. The saved TLA+ still violates NeverSet.
	changed := strings.Replace(src, ":= TRUE", ":= FALSE", 1)
	p.write("Switch.tla", changed)
	stale := check(1, "Switch.tla", "Switch.cfg")
	expect(stale, "Switch.tla", "mismatch", "match", "saved-tla")
	stale.Translations = nil
	orig.Translations = nil
	if !reflect.DeepEqual(stale, orig) {
		t.Fatal("saved verdict or trace changed", stale, orig)
	}
	expect(check(0, "Switch.tla", "Pass.cfg"), "Switch.tla", "mismatch", "match", "saved-tla")
	expect(check(2, "Switch.tla", "Pass.cfg", "--max-states", "1"), "Switch.tla", "mismatch", "match", "saved-tla")
	expect(check(3, "Switch.tla", "Broken.cfg"), "Switch.tla", "mismatch", "match", "not-run")
	if r := p.run(0, "validate", p.path("Switch.tla")); len(r.Translations) != 0 {
		t.Fatal(r)
	}
	for _, tc := range []struct{ config, text string }{{"Pass.cfg", "Checked saved TLA+"}, {"Broken.cfg", "No model ran"}} {
		cmd := exec.CommandContext(t.Context(), p.binary, "check", p.path("Switch.tla"), "--config", p.path(tc.config))
		data, _ := cmd.CombinedOutput()
		for _, want := range []string{"Switch.tla:7:1", tc.text, "Algorithm checksum mismatch", "gotla translate --check"} {
			if !strings.Contains(string(data), want) {
				t.Fatal(string(data))
			}
		}
	}
	// An edited saved action changes the verdict, regardless of algorithm metadata.
	p.write("Switch.tla", strings.Replace(src, "flag' = TRUE", "flag' = FALSE", 1))
	expect(check(0, "Switch.tla", "Switch.cfg"), "Switch.tla", "match", "mismatch", "saved-tla")
	p.write("Switch.tla", strings.Replace(changed, "flag' = TRUE", "flag' = FALSE", 1))
	expect(check(0, "Switch.tla", "Switch.cfg"), "Switch.tla", "mismatch", "mismatch", "saved-tla")
	p.write("Switch.tla", strings.Replace(src, "flag := TRUE", "futureSyntax()", 1))
	expect(check(1, "Switch.tla", "Switch.cfg"), "Switch.tla", "unverifiable", "match", "saved-tla")
	// The Java algorithm checksum is blind to this fairness edit.
	p.write("Switch.tla", src)
	translate := func(args ...string) *exec.Cmd {
		return exec.CommandContext(t.Context(), p.binary, append([]string{"translate", p.path("Switch.tla")}, args...)...)
	}
	native, err := translate().Output()
	if err != nil {
		t.Fatal(err)
	}
	p.write("Switch.tla", string(native))
	if err := translate("--check").Run(); err != nil {
		t.Fatal(err)
	}
	p.write("Switch.tla", strings.Replace(string(native), "--algorithm", "--fair algorithm", 1))
	if e, ok := translate("--check").Run().(*exec.ExitError); !ok || e.ExitCode() != 1 {
		t.Fatal(e)
	}
	fair := check(1, "Switch.tla", "Stutter.cfg")
	expect(fair, "Switch.tla", "match", "match", "saved-tla")
	if fair.Kind != "temporal" || fair.Trace == nil || fair.Trace.Loop != 1 {
		t.Fatal(fair)
	}
	// Syntax errors in the saved body win over metadata discrepancies.
	p.write("Switch.tla", strings.Replace(src, "flag' = TRUE", "flag' = )", 1))
	bad := check(3, "Switch.tla", "Switch.cfg")
	if bad.Kind != "syntax-error" || bad.File != "Switch.tla" {
		t.Fatal(bad)
	}
	expect(bad, "Switch.tla", "match", "mismatch", "not-run")
	const alg = "(* --algorithm A { { skip } } *)\n"
	const base = "---- MODULE M ----\n"
	const counter = "VARIABLE x\nInit == x=0\nNext == x'=x\n"
	const end = "====\n"
	p.write("M.cfg", "INIT Init\nNEXT Next\n")
	run := func(text string, code int) result.Result {
		t.Helper()
		p.write("M.tla", text)
		return check(code, "M.tla", "M.cfg")
	}
	missing := run(base+alg+counter+end, 3)
	if missing.Kind != "missing-translation" || missing.Line != 2 {
		t.Fatal(missing)
	}
	expect(missing, "M.tla", "unverifiable", "missing", "not-run")
	if r := p.run(0, "validate", p.path("M.tla")); len(r.Translations) != 0 {
		t.Fatal(r)
	}
	const inner = "---- MODULE Helper ----\n" + alg + "Value == 1\n" + end
	p.write("Helper.tla", inner)
	for _, r := range []result.Result{
		run(base+"EXTENDS Helper\n"+counter+end, 3),
		run(base+"EXTENDS Helper\n"+counter+end+inner, 3),
		run(base+inner+"H == INSTANCE Helper\n"+counter+end, 3),
	} {
		if r.Kind != "missing-translation" || !strings.Contains(r.Message, "Helper") {
			t.Fatal(r)
		}
	}
	for _, text := range []string{base + inner + counter + end, base + counter + end + inner, base + "(* Documentation about --algorithm syntax *)\n" + counter + end} {
		if r := run(text, 0); r.Count != 1 || len(r.Translations) != 0 {
			t.Fatal(r)
		}
	}
	unresolved := run(base+"EXTENDS AbsentModule\n"+alg+counter+end, 3)
	if unresolved.Kind != "semantic-error" || len(unresolved.Translations) != 0 {
		t.Fatal(unresolved)
	}
	const legacy = "---- MODULE Helper ----\n" + alg + "\\** BEGIN TRANSLATION\nValue == 1\n\\** END TRANSLATION\n" + end
	p.write("Helper.tla", legacy)
	expect(run(base+"EXTENDS Helper\n"+counter+end, 0), "Helper.tla", "unverifiable", "unverifiable", "saved-tla")
	expect(run(base+"EXTENDS Helper\n"+counter+end+legacy, 0), "M.tla", "unverifiable", "unverifiable", "saved-tla")
	expect(run(base+legacy+"H == INSTANCE Helper\n"+counter+end, 0), "M.tla", "unverifiable", "unverifiable", "saved-tla")
}
