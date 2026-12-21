package main

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The project includes unrelated modules and configurations. A successful
// write may change exactly one file. No other mode may replace even that file.
func (p *projectCLI) translate(t *testing.T, name string, code int, diagnostic string, flags ...string) string {
	t.Helper()
	before := p.snapshot()
	info, err := os.Stat(p.path(name))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), p.binary, append([]string{"translate", name}, flags...)...)
	cmd.Dir = p.dir
	cmd.Env = []string{"PATH=/nonexistent", "HOME=" + p.root}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || !strings.Contains(stderr.String(), diagnostic) || diagnostic == "" && stderr.Len() != 0 || (code != 0 || len(flags) > 0) && len(stdout) > 0 {
		t.Fatalf("translate %s %v: want exit %d and %q, got %v, stderr %q stdout %q", name, flags, code, diagnostic, err, stderr.String(), stdout)
	}
	after := p.snapshot()
	if code == 0 && len(flags) > 0 && flags[0] == "--write" {
		if _, ok := after[name]; !ok {
			t.Fatal("removed module")
		}
		before[name] = after[name]
	} else if current, err := os.Stat(p.path(name)); err != nil || !os.SameFile(info, current) {
		t.Fatalf("replaced %s: %v", name, err)
	}
	if !maps.Equal(before, after) {
		t.Fatalf("unexpected project edits from %s %v", name, flags)
	}
	return string(stdout)
}

func (p *projectCLI) translateAndSave(t *testing.T, name, src string) string {
	t.Helper()
	p.write(name, src)
	preview := p.translate(t, name, 0, "")
	p.translate(t, name, 0, "", "--write")
	if saved := p.snapshot()[name]; saved != preview || saved == src {
		t.Fatalf("write disagrees with preview or did nothing: %s", saved)
	}
	p.translate(t, name, 0, "", "--check")
	if again := p.translate(t, name, 0, ""); again != preview {
		t.Fatal("second preview changed")
	}
	return preview
}

const moduleHead = "---- MODULE M ----\n"
const switchAlgorithm = "(* --algorithm SwitchOnce { variable flag = FALSE; { SetFlag: flag := TRUE } } *)\n"
const bareSwitch = moduleHead + switchAlgorithm + "====\n"

func testTranslationRejections(t *testing.T, p *projectCLI) {
	const block = "\\* BEGIN TRANSLATION\nOld == 1\n\\* END TRANSLATION\n"
	reject := func(t *testing.T, src string, code int, reason string) {
		t.Helper()
		p.write("M.tla", src)
		for _, flags := range [][]string{nil, {"--check"}, {"--write"}, {"--write", "--replace"}} {
			p.translate(t, "M.tla", code, reason, flags...)
		}
	}
	for _, tc := range []struct{ name, want string }{
		{"Broken", "M.tla:5:3: expected }"},
		{"DoubleWrite", "M.tla:6:9: missing label"},
		{"MissingLabel", "M.tla:5:14: goto to non-existent label Absent"},
		{"Unicode", "M.tla:3:14: illegal character"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, err := os.ReadFile("../../testdata/pluscal/" + tc.name + ".input.tla")
			if err != nil {
				t.Fatal(err)
			}
			reject(t, strings.Replace(string(src), "MODULE "+tc.name+" ", "MODULE M ", 1), 3, tc.want)
		})
	}
	for _, tc := range []struct{ name, algorithm, reason string }{
		{"duplicate variable", "variable x=0,x=1; {skip}", "duplicate"},
		{"reserved name", "variable pc=0; {skip}", "reserved"},
		{"duplicate label", "{ L: skip; L: skip }", "duplicate label"},
		{"reserved label", "{ Done: skip }", "reserved label"},
		{"invalid return", "{return}", "outside procedure"},
		{"undefined procedure", "{call Nope()}", "undefined"},
		{"undefined macro", "{Nope()}", "undefined"},
		{"overlapping updates", "variable x=0; { L: x[1]:=1 || x:=2 }", "multiple assignment"},
		{"undeclared assignment", "{ x:=1 }", "undeclared"},
		{"read only binding", "variable y=0; { L: with (x=0){x:=1} }", "read-only"},
		{"label in binding", "variable y=0; { L: with (x=0){Inner: skip} }", "inside with"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reject(t, moduleHead+"(* --algorithm A { "+tc.algorithm+" } *)\n"+block+"====", 3, tc.reason)
		})
	}
	for _, tc := range []struct {
		name, body string
		code       int
		reason     string
	}{
		{"no directive", "Text == \"--algorithm Fake\"\n", 3, "missing PlusCal"},
		{"nested comment", "(* (* --algorithm Hidden { {skip} } *) *)\n", 3, "missing PlusCal"},
		{"multiple algorithms", switchAlgorithm + switchAlgorithm, 2, "multiple PlusCal"},
		{"nested module", "---- MODULE Inner ----\n" + switchAlgorithm + "====\n", 2, "primary module"},
		{"companion module", "====\n---- MODULE Other ----\n" + switchAlgorithm, 2, "primary module"},
		{"unrecognized option", "\\* PlusCal options (-unknown)\n" + switchAlgorithm, 2, "option"},
		{"orphan start", switchAlgorithm + "\\* BEGIN TRANSLATION\n", 2, "ambiguous"},
		{"orphan end", switchAlgorithm + "\\* END TRANSLATION\n", 2, "ambiguous"},
		{"reversed region", block + switchAlgorithm, 2, "unsafe translation"},
		{"two regions", switchAlgorithm + block + block, 2, "marker pair"},
		{"bad metadata", switchAlgorithm + strings.Replace(block, "BEGIN TRANSLATION", "BEGIN TRANSLATION (chksum(tla) = \"invalid\")", 1), 3, "malformed"},
		{"checksum on end", switchAlgorithm + strings.Replace(block, "END TRANSLATION", "END TRANSLATION (chksum(tla) = \"a\")", 1), 3, "end marker"},
		{"handwritten action", switchAlgorithm + block + "SetFlag == FALSE\n", 3, "conflicting declaration"},
		{"handwritten spec", switchAlgorithm + "Spec == TRUE\n", 3, "conflicting declaration"},
	} {
		t.Run(tc.name, func(t *testing.T) { reject(t, moduleHead+tc.body+"====\n", tc.code, tc.reason) })
	}
}

func testTranslationLifecycle(t *testing.T, p *projectCLI) {
	const model = "M.tla"
	const config = "SPECIFICATION Spec\n"
	p.write("M.cfg", config)
	check := func(t *testing.T, alg, body string) {
		t.Helper()
		r := p.run(0, "check", p.path(model))
		if !r.Exhaustive || r.Count != 2 || len(r.Translations) != 1 {
			t.Fatalf("%+v", r)
		}
		n := r.Translations[0]
		if n.Algorithm != alg || n.Body != body || n.Source != "saved-tla" {
			t.Fatal(n)
		}
	}
	for _, tc := range []struct{ name, begin, end, algorithm, body string }{
		{"legacy", "\\** BEGIN TRANSLATION", "\\** END TRANSLATION", "unverifiable", "unverifiable"},
		{"compact", "\\*****BEGINTRANSLATION", "\\*****ENDTRANSLATION", "unverifiable", "unverifiable"},
		{"tabs", "\\*\tBEGIN\tTRANSLATION", "\\*\tEND\tTRANSLATION", "unverifiable", "unverifiable"},
		{"disabled", "\\* BEGIN TRANSLATION (chksum(pcal) \\in STRING /\\ chksum(tla) \\in STRING)", "\\* END TRANSLATION", "unverifiable", "unverifiable"},
		{"algorithm only", "\\* BEGIN TRANSLATION (checksum(PlusCal) = \"0\")", "\\* END TRANSLATION", "match", "unverifiable"},
		{"body only", "\\* BEGIN TRANSLATION (chksum(tla+) = \"0\")", "\\* END TRANSLATION", "unverifiable", "match"},
		{"reversed fields", "\\* BEGIN TRANSLATION (checksum(tla) = \"0\" /\\ checksum(pcal) = \"0\")", "\\* END TRANSLATION", "match", "match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := "preamble\n" + moduleHead + switchAlgorithm + "\\* preserved before\n"
			suffix := "\n\\* preserved after\nSafe==flag=TRUE\n====\n---- MODULE Companion ----\nInit == TRUE\n====\npostscript"
			src := prefix + tc.begin + "\nOld == FALSE\n" + tc.end + suffix
			p.write(model, src)
			preview := p.translate(t, model, 0, "")
			if !strings.HasPrefix(preview, prefix+strings.Split(tc.begin, "\"")[0]) || !strings.HasSuffix(preview, tc.end+suffix) || strings.Contains(preview, "Old ==") {
				t.Fatal(preview)
			}
			p.translate(t, model, 2, "--replace", "--write")
			p.translate(t, model, 0, "", "--write", "--replace")
			if p.snapshot()[model] != preview {
				t.Fatal("saved bytes differ from preview")
			}
			p.translate(t, model, 0, "", "--check")
			check(t, tc.algorithm, tc.body)
			fmtRun, _ := formatHelpers(t, p)
			fmtRun(0, "", model, "--write")
			p.translate(t, model, 0, "", "--check")
			check(t, tc.algorithm, tc.body)
		})
	}
	t.Run("fairness option changes verdict after replacement", func(t *testing.T) {
		p.write("M.cfg", config+"PROPERTY Termination\n")
		saved := p.translateAndSave(t, model, bareSwitch)
		for _, directive := range []string{"\\* PlusCal options (-termination)\n", "(* PlusCal options (wf) *)\n"} {
			p.write(model, directive+saved)
			p.translate(t, model, 1, "needs translation", "--check")
			p.translate(t, model, 2, "--replace", "--write")
			r := p.run(1, "check", p.path(model))
			if r.Property != "Termination" || r.Trace == nil || r.Trace.Loop != 1 || len(r.Translations) != 1 || r.Translations[0].Body != "match" {
				t.Fatal(r)
			}
			p.translate(t, model, 0, "", "--write", "--replace")
			p.translate(t, model, 0, "", "--check")
			check(t, "match", "match")
		}
	})
	t.Run("missing dependency belongs to validation", func(t *testing.T) {
		p.write("M.cfg", config)
		p.translateAndSave(t, model, moduleHead+"EXTENDS Library\n"+switchAlgorithm+"====")
		r := p.run(3, "validate", p.path(model))
		if r.Kind != "semantic-error" || !strings.Contains(r.Message, "Library") {
			t.Fatal(r)
		}
		p.write("Library.tla", "---- MODULE Library ----\nValue == 1\n====")
		p.run(0, "validate", p.path(model))
		check(t, "match", "match")
	})
	t.Run("failed assertion reports PlusCal line", func(t *testing.T) {
		p.write("M.cfg", config)
		src := moduleHead + "EXTENDS TLC\n(* --algorithm Verify {\nvariable flag=FALSE;\n{ VerifyFlag: assert flag }\n} *)\n===="
		p.translateAndSave(t, model, src)
		r := p.run(3, "check", p.path(model))
		if r.Kind != "evaluation" || !strings.Contains(r.Message, "Failure of assertion at line 5") || len(r.Translations) != 1 || r.Translations[0].Source != "saved-tla" {
			t.Fatal(r)
		}
	})
	t.Run("print observes the new value", func(t *testing.T) {
		p.write("M.cfg", config)
		src := moduleHead + "EXTENDS TLC\n(* --algorithm Emit { variable x=0; { Step: x:=42; print x } } *)\n===="
		p.translateAndSave(t, model, src)
		cmd := exec.CommandContext(t.Context(), p.binary, "check", model)
		cmd.Dir = p.dir
		cmd.Env = []string{"PATH=/nonexistent", "HOME=" + p.root}
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Pass: 2 distinct states") || !strings.Contains(string(out), "Checked saved TLA+") || !strings.Contains(string(out), "42") {
			t.Fatalf("%v %s", err, out)
		}
	})
}

// Force a counterexample on completion so the CLI exposes every atomic step.
// The expected program counters and values follow the source statements.
func testTranslationTraces(t *testing.T, p *projectCLI) {
	const cfg = "SPECIFICATION Spec\nINVARIANT Running\n"
	const end = "\nRunning == pc # \"Done\"\n====\n"
	for _, tc := range []struct{ name, algorithm, labels, values string }{
		{"sequential reads new value", "{ variables x=1, y=0; { A: x:=2; y:=x; B: x:=y+1 } }", "A B Done", "1 2 3"},
		{"parallel reads old values", "{ variables x=1, y=2; { A: x:=y || y:=x; B: x:=y } }", "A B Done", "1 2 1"},
		{"pascal macro", "variables x=1,y=2; macro Swap(a,b) begin a:=b || b:=a end macro; begin A: Swap(x,y); B: x:=y end algorithm;", "A B Done", "1 2 1"},
		{"macro record target", "{ variable x=0, r = <<[field |-> 0]>>; macro Set(a){a.field:=5} { A:Set(r[1]); B:x:=r[1].field } }", "A B Done", "0 0 5"},
		{"else branch", "{ variable x=0; { A: if(FALSE){x:=1} else {x:=2} } }", "A Done", "0 2"},
		{"pascal elsif", "variable x=0; begin A: if FALSE then x:=1 elsif TRUE then x:=2 else x:=3 end if end algorithm;", "A Done", "0 2"},
		{"pascal loop", "variable x=0; begin A: while x<2 do x:=x+1 end while; B: skip end algorithm;", "A A A B Done", "0 1 2 2 2"},
		{"zero iterations", "{ variable x=4; { A: while(x<2){x:=x+1}; B: skip } }", "A B Done", "4 4 4"},
		{"jump over assignment", "{ variable x=0; { A: goto C; B:x:=3; C:x:=4 } }", "A C Done", "0 0 4"},
		{"early completion", "{ variable x=0; { A: x:=1; goto Done; B:x:=3 } }", "A Done", "0 1"},
		{"dependent bindings", "{ variable x=0; { A: with(i=2,j=i+1){x:=i*j} } }", "A Done", "0 6"},
		{"guarded alternatives", "{ variable x=0; { A: either {await FALSE; x:=1} or {await TRUE; x:=2} } }", "A Done", "0 2"},
		{"user definition", "{ variable x=1; define { Twice(n) == n+n } { A:x:=Twice(x) } }", "A Done", "1 2"},
		{"unlabeled single step", "{ variable x=0; { x:=1 } }", "Lbl_1 Done", "0 1"},
		{"automatic labels", "{ variable x=0; { x:=1; x:=2 } }", "Auto1 Auto2 Done", "0 1 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := moduleHead + "EXTENDS Naturals, Sequences\n(* --algorithm Example " + tc.algorithm + " *)" + end
			if strings.HasPrefix(tc.labels, "Auto") {
				src = "\\* PlusCal options (label, labelRoot Auto)\n" + src
			}
			p.write("M.cfg", cfg)
			p.translateAndSave(t, "M.tla", src)
			r := p.run(1, "check", p.path("M.tla"), "--max-states", "20")
			labels, values := strings.Fields(tc.labels), strings.Fields(tc.values)
			if r.Kind != "invariant" || r.Property != "Running" || r.Trace == nil || r.Trace.Loop != 0 || len(r.Trace.States) != len(labels) || len(r.Trace.Steps) != len(labels) {
				t.Fatalf("%+v trace %+v", r, r.Trace)
			}
			for i, state := range r.Trace.States {
				action := "Init"
				if i != 0 {
					action = labels[i-1]
				}
				step := r.Trace.Steps[i]
				if state["pc"] != "\""+labels[i]+"\"" || state["x"] != values[i] || step.Action != action || step.File != "M.tla" || step.Line <= 0 || step.Column <= 0 {
					t.Fatalf("state %d want pc %s x %s via %s, got %+v via %+v", i, labels[i], values[i], action, state, step)
				}
			}
		})
	}
	t.Run("blocked guard", func(t *testing.T) {
		src := moduleHead + "(* --algorithm Wait { variable x=0; { A: await x=1; x:=2 } } *)\n===="
		p.write("M.cfg", "SPECIFICATION Spec\n")
		p.translateAndSave(t, "M.tla", src)
		r := p.run(1, "check", p.path("M.tla"))
		if r.Kind != "deadlock" || r.Trace == nil || len(r.Trace.States) != 1 || r.Trace.States[0]["x"] != "0" {
			t.Fatal(r)
		}
		if r := p.run(0, "check", p.path("M.tla"), "--no-deadlock"); !r.Exhaustive || r.Count != 1 {
			t.Fatal(r)
		}
	})
}
