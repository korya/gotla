package main

import (
	"os"
	"strings"
	"testing"
)

func testTranslation(t *testing.T, p *projectCLI) {
	const input = "---- MODULE M ----\n(* --algorithm SwitchOnce {\nvariables flag = FALSE;\n{ SetFlag: flag := TRUE; }\n} *)\n===="
	const name = "M.tla"
	read := func() string {
		data, err := os.ReadFile(p.path(name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	info := func() os.FileInfo {
		st, err := os.Lstat(p.path(name))
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	run := func(code int, want string, args ...string) string {
		t.Helper()
		return p.translate(t, name, code, want, args...)
	}
	p.write(name, input)
	run(1, "needs translation", "--check")
	preview := run(0, "")
	if !strings.Contains(preview, "chksum(pcal) = \"2dda068\"") || !strings.HasSuffix(preview, "\n====") {
		t.Fatal(preview)
	}
	run(0, "", "--write")
	if read() != preview {
		t.Fatal("preview and write disagree")
	}
	run(0, "", "--check")
	st := info()
	run(0, "", "--write")
	if !os.SameFile(st, info()) {
		t.Fatal("rewrote unchanged file")
	}
	p.write(name, strings.Replace(preview, "2dda068", "0", 1))
	run(0, "", "--write")
	if read() != preview {
		t.Fatal("metadata-only repair")
	}
	for _, changed := range []string{
		strings.Replace(preview, "--algorithm", "--fair algorithm", 1),
		strings.Replace(preview, "flag' = (TRUE)", "flag' = (FALSE)", 1),
		strings.Replace(preview, "\nVARIABLES", "\n\nVARIABLES", 1),
	} {
		p.write(name, changed)
		run(1, "needs translation", "--check")
		fresh := run(0, "")
		run(2, "--write --replace", "--write")
		run(0, "", "--write", "--replace")
		if read() != fresh || fresh == changed {
			t.Fatal("replacement did not use preview")
		}
		run(0, "", "--check")
	}
	for _, args := range [][]string{{"--check", "--write"}, {"--replace"}, {"--check", "--replace"}, {"--write", "--replace", "--replace"}, {"--json"}, {"other.tla"}} {
		run(3, "usage", args...)
	}
	p.write(name, strings.Replace(preview, "2dda068", "oops", 1))
	run(3, "malformed", "--write", "--replace")
	p.write(name, strings.Replace(input, "====", "Init == FALSE\n====", 1))
	run(3, "conflicting declaration of Init", "--write", "--replace")
	p.write(name, strings.Replace(input, "====", "---- MODULE Inner ----\nInit == FALSE\n====\n====", 1))
	run(0, "", "--write")
	p.write(name, strings.Replace(input, "====", "\\* BEGIN TRANSLATION\n====", 1))
	run(2, "ambiguous", "--write", "--replace")
	p.write(name, "---- MODULE M ----\n====")
	run(3, "missing PlusCal algorithm")
	for _, eol := range []string{"\n", "\r\n", "\r"} {
		src := strings.ReplaceAll("preamble\n"+input+"\npostscript\n", "\n", eol)
		p.write(name, src)
		run(0, "", "--write")
		out := read()
		if strings.ContainsAny(strings.ReplaceAll(out, eol, ""), "\r\n") || !strings.HasSuffix(out, eol+"postscript"+eol) {
			t.Fatal("line ending drift")
		}
		run(0, "", "--check")
	}
	p.write(name, input)
	p.write(name+".gotla.lock", "busy")
	run(4, "lock", "--write")
	if err := os.Remove(p.path(name + ".gotla.lock")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(p.path(name), p.path("Real.tla")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("Real.tla", p.path(name)); err == nil {
		run(4, "regular file", "--write")
		if err := os.Remove(p.path(name)); err != nil {
			t.Fatal(err)
		}
	}
	// A cross-procedure tail call restores outgoing locals, while the
	// parameter keeps its current value. Check the saved preview itself.
	p.write(name, `---- MODULE M ----
EXTENDS Naturals, Sequences
(* --algorithm A {
procedure F(a) { L: return }
procedure G(b) variable y=5; {
  First: y:=8;
  R: if(b>0){call F(b);return} else return
}
{ S:call G(1) }
} *)
Safe == pc # "Done" \/ (b=1 /\ y=5 /\ a=0 /\ stack = <<>>)
====
`)
	run(0, "", "--write")
	p.write("M.cfg", "SPECIFICATION Spec\nCONSTANT defaultInitValue = 0\nINVARIANT Safe\n")
	if r := p.run(0, "check", p.path(name), "--config", p.path("M.cfg")); !r.Exhaustive || r.Count != 5 {
		t.Fatal(r)
	}
}
