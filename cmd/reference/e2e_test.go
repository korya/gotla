package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/corpus"
)

// This stand-in only replays canned responses. It tests the driver, never the
// product. Match the exact argv independently of the production adapter.
func canned(t *testing.T, m corpus.Manifest) string {
	t.Helper()
	var script strings.Builder
	script.WriteString(`#!/bin/sh
[ "$PATH" = /nonexistent ] || exit 99
case "$*" in
"check Switch.tla")
  while read -r directive name; do
    if [ "$directive" = INVARIANT ] && [ "$name" = NeverSet ]; then echo "Violation NeverSet"; exit 1; fi
  done < Switch.cfg
  echo "Pass"; exit 0 ;;
"check Growing.tla --json")
  trap 'echo "{\"version\":1,\"outcome\":\"incomplete\",\"cause\":\"cancelled\"}"; exit 2' INT
  while :; do :; done ;;
"check Growing.tla --max-states 1 --json")
  echo '{"version":1,"outcome":"incomplete","cause":"state-limit"}'; exit 2 ;;
"check Infinite.tla --json")
  echo '{"version":1,"outcome":"incomplete","cause":"unsupported:Nat enumeration"}'; exit 2 ;;
"check Switch.tla --output . --json")
  echo '{"version":1,"outcome":"execution-error","cause":"write"}'; exit 4 ;;
`)
	for _, c := range m.Cases {
		if c.Workload {
			continue
		}
		e := m.Expected[c.ID]
		a := adapter.NativeResult{Version: 1, Count: e.Count, Values: e.Values, Property: e.Property}
		code := 0
		switch {
		case e.Kind == "pass":
			a.Outcome = "pass"
			a.Exhaustive = true
			a.Completed = c.Checks
		case e.Violation():
			a.Trace = e.Example
			code = 1
			a.Outcome = "violation"
			a.Kind = e.Kind
			a.Completed = []string{e.Property}
			for _, check := range c.Checks {
				if check != e.Property {
					a.Pending = append(a.Pending, check)
				}
			}
		default:
			code = 3
			a.Outcome = "input-error"
			a.Kind = e.Kind
			a.File = c.Root + ".tla"
			switch e.Kind {
			case "syntax-error":
				a.Line, a.Column = 3, 13
			case "config-error":
				a.File = c.Config
				a.Line, a.Column = 2, 6
			case "constant-false":
				a.Line, a.Column = 5, 1
			case "incomplete-assignment":
				a.Line, a.Column = 4, 1
			default:
				t.Fatal(c.ID)
			}
		}
		data, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		args := "check " + c.Root + ".tla --config " + c.Config + " --json --workers 1"
		if c.DisableDeadlock {
			args += " --no-deadlock"
		}
		if c.ID == "Switch-Switch" {
			script.WriteString(`"check Switch.tla --config Never.cfg --json"|`)
		}
		fmt.Fprintf(&script, "%q) printf '%%s\\n' '%s'; exit %d ;;\n", args, strings.ReplaceAll(string(data), "'", "'\\''"), code)
	}
	return script.String() + "*) exit 99 ;;\nesac\n"
}

func TestCLI(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	bin := filepath.Join(t.TempDir(), "reference")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if err := os.CopyFS(filepath.Join(dir, "testdata"), os.DirFS("../../testdata")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var m corpus.Manifest
	if err := corpus.Read("testdata/suites/public.json", &m); err != nil {
		t.Fatal(err)
	}
	if err := corpus.Read("testdata/expected/public.json", &m.Expected); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(t.TempDir(), "test double")
	install := func(script string) {
		t.Helper()
		if err := os.WriteFile(candidate, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	invoke := func(ok bool, want string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = []string{"HOME=" + cache, "PATH=/nonexistent"}
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok || !strings.Contains(string(out), want) {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	install(canned(t, m))
	out := invoke(true, "82/82 native trials passed", "accept", "-candidate", candidate, "-timeout", "5s")
	var results struct {
		Trials []struct {
			Case  string
			Round int
		}
	}
	data, err := os.ReadFile(filepath.Join(strings.Split(out, "\n")[0], "acceptance.json"))
	if err != nil || json.Unmarshal(data, &results) != nil || len(results.Trials) != 82 {
		t.Fatal("missing evidence", err)
	}
	counts := map[string]int{}
	for _, r := range results.Trials {
		counts[r.Case] |= r.Round
	}
	if len(counts) != 41 {
		t.Fatal(counts)
	}
	for id, rounds := range counts {
		if rounds != 3 {
			t.Fatal(id, rounds)
		}
	}
	invoke(false, "provide -candidate", "accept")
	invoke(false, "no matching case", "accept", "-candidate", candidate, "-case", "unknown")
	invoke(false, "unknown suite", "accept", "-suite", "typo", "-candidate", candidate)
	invoke(false, "-private manifest required", "accept", "-suite", "full", "-candidate", candidate)
	invoke(false, "positive timeout", "accept", "-timeout", "0")
	invoke(false, "use -case", "report", "-case", "implicit", cache)
	invoke(false, "outside the checkout", "accept", "-cache", dir)
	invoke(false, "run.json", "report", cache)
	for _, tc := range []struct{ id, script, want string }{
		{"implicit-violation", "echo Pass", "missed the violation"},
		{"implicit", "exit 0", "implicit configuration"},
		{"implicit", "echo pass; echo changed > Switch.tla", "changed project files"},
		{"implicit", "echo pass; echo junk > scratch", "changed project files"},
		{"interrupt", "exit 0", "before interrupt"},
		{"Counter-Bounded", "echo junk", "decode result"},
		{"Counter-Bounded", `echo '{"Version":1,"Outcome":"pass","Exhaustive":true,"Count":3,"Completed":["Bounded"]}'`, "unknown check"},
		{"Counter-Bounded", `echo '{"Version":1,"Outcome":"pass","Exhaustive":true,"Count":3,"Completed":["Bounded","deadlock"]}'; exit 1`, "disagrees with exit"},
		{"Counter-BelowTwo", `echo '{"Version":1,"Outcome":"violation","Kind":"invariant","Property":"BelowTwo","Completed":["BelowTwo"],"Pending":["deadlock"],"Trace":{"States":[{"n":"2"}]}}'; exit 1`, "invalid or unsupported"},
		{"Counter-Report", `echo '{"Version":1,"Outcome":"pass","Exhaustive":true,"Count":3,"Completed":["Report","deadlock"],"Values":["0","1"]}'`, "expected"},
	} {
		install("#!/bin/sh\n" + tc.script + "\n")
		invoke(false, tc.want, "accept", "-candidate", candidate, "-case", tc.id)
	}
	install("#!/bin/sh\nexec /bin/sleep 5\n")
	invoke(false, "deadline exceeded", "accept", "-candidate", candidate, "-case", "implicit", "-timeout", "50ms")
	m.Cases[0].Checks = append(m.Cases[0].Checks, "NonexistentInvariant")
	m.Expected = nil
	if err := write("testdata/suites/public.json", m); err != nil {
		t.Fatal(err)
	}
	invoke(false, "differ from manifest", "accept", "-candidate", candidate)
}

// Exercise incremental development against a real process that supports only
// the selected case. A partial run must identify its filter in the evidence.
func TestFocusedAcceptance(t *testing.T) {
	t.Chdir("../..")
	cache := t.TempDir()
	candidate := filepath.Join(t.TempDir(), "partial")
	script := `#!/bin/sh
[ "$*" = "check Counter.tla --config Bounded.cfg --json --workers 1" ] || exit 4
echo '{"version":1,"outcome":"pass","exhaustive":true,"count":3,"completed":["Bounded","deadlock"]}'
`
	if err := os.WriteFile(candidate, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"accept", "-candidate", candidate, "-cache", cache, "-case", "Counter-Bounded"}
	if err := run(t.Context(), args); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(cache, "accept-*", "acceptance.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	b, err := os.ReadFile(files[0])
	if err != nil || !strings.Contains(string(b), `"Filter": "Counter-Bounded"`) {
		t.Fatal("no filter", err)
	}
	for _, id := range []string{"explicit", "limit", "implicit", "missing"} {
		args[len(args)-1] = id
		if err := run(t.Context(), args); err == nil {
			t.Fatal("accepted partial checker", id)
		}
	}
}
