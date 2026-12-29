package main

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

const predicateModule = "---- MODULE Probe ----\nEXTENDS Integers, TLC\n" + cycle +
	"Allow == TRUE\nDeny == FALSE\nCheck == x<=1\n"
const predicateBehavior = "INIT Init\nNEXT Next\n"

func TestConfiguredPredicates(t *testing.T) {
	bin := testbinary.Candidate(t, ".")
	type scenario struct {
		name, defs, cfg string
		exit, count     int
		kind, property  string
	}
	check := func(tc scenario) {
		t.Run(tc.name, func(t *testing.T) {
			c := emptyStage(t, bin)
			c.write("Support.tla", "---- MODULE Support ----\nF == TRUE\n====")
			c.write("Probe.tla", predicateModule+tc.defs+"\n====")
			c.write("Probe.cfg", predicateBehavior+tc.cfg+"\n")
			r := c.run(tc.exit, "check", c.path("Probe.tla"))
			if r.Outcome != []string{"pass", "violation", "incomplete", "input-error"}[tc.exit] || r.Exhaustive != (tc.exit == 0) || (r.Trace != nil) != (tc.exit == 1) || tc.kind != "" && r.Kind != tc.kind {
				t.Fatal(r)
			}
			switch tc.exit {
			case 0:
				if r.Count != tc.count || len(r.Pending) != 0 || !slices.Contains(r.Completed, "deadlock") || tc.property != "" && !slices.Contains(r.Completed, tc.property) {
					t.Fatal(r)
				}
			case 1:
				if r.Property != tc.property || len(r.Trace.States) != tc.count || len(r.Trace.Steps) != tc.count || r.Trace.Loop != 0 || r.Line == 0 {
					t.Fatal(r)
				}
				for i, row := range r.Trace.States {
					action := "Next"
					if i == 0 {
						action = "Init"
					}
					step := r.Trace.Steps[i]
					if row["x"] != strconv.Itoa(i) || step.Action != action || step.Line == 0 || step.Column == 0 || !strings.HasSuffix(step.File, "Probe.tla") {
						t.Fatal(r.Trace)
					}
				}
			case 2:
				if strings.HasPrefix(tc.name, "postcondition/") && r.Cause != "unsupported:postcondition without a run observation" {
					t.Fatal(r)
				}
				if r.Cause == "" || !slices.Contains(r.Pending, tc.property) {
					t.Fatal(r)
				}
			case 3:
				if r.Line == 0 || r.Column == 0 || r.File == "" || tc.property != "" && r.Property != tc.property {
					t.Fatal(r)
				}
			}
		})
	}
	for _, directive := range []string{"CONSTRAINT", "ACTION_CONSTRAINT", "INVARIANT", "PROPERTY"} {
		constraint := strings.HasSuffix(directive, "CONSTRAINT")
		run := func(name, defs, root, setting string, exit, count int, kind string) {
			request := directive + " " + root
			prop := root
			if constraint {
				request += "\nINVARIANT Check"
				if exit != 3 {
					prop = "Check"
				}
			}
			for _, order := range []string{"first", "last"} {
				cfg := request
				if setting != "" {
					if order == "first" {
						cfg = setting + "\n" + request
					} else {
						cfg = request + "\n" + setting
					}
				} else if order == "last" {
					continue
				}
				check(scenario{directive + "/" + name + "/" + order, defs, cfg, exit, count, kind, prop})
			}
		}
		exit, kind := 0, ""
		if constraint {
			exit, kind = 1, "invariant"
		}
		for _, def := range []string{"C == FALSE", "CONSTANT C", "C == x=1", "C == x'=1", "C == <>(x=9)", "C == (1 \\div 0) = 0"} {
			run(def, def, "C", "CONSTANT C = TRUE", exit, 3, kind)
		}
		run("wrapped", "C == FALSE\nUse == C", "Use", "CONSTANT C = TRUE", exit, 3, kind)
		run("replacement", "C == FALSE", "C", "CONSTANT C <- Allow", exit, 3, kind)
		run("terminal literal", "C == TRUE\nD == FALSE", "C", "CONSTANT C <- D\nCONSTANT D = TRUE", exit, 3, kind)
		run("unsupported signature", "C(i) == FALSE", "C", "CONSTANT C = TRUE", 2, 0, "unsupported")
		for _, val := range []string{"FALSE", "1", "{TRUE}", "\"TRUE\"", "Atom"} {
			run("invalid "+val, "C == TRUE", "C", "CONSTANT C = "+val, 3, 0, "config-error")
		}
		run("two replacements", "C == TRUE\nD == TRUE", "C", "CONSTANT C <- D\nCONSTANT D <- Deny", 3, 0, "config-error")
		switch directive {
		case "CONSTRAINT", "ACTION_CONSTRAINT":
			count := 0
			if directive == "ACTION_CONSTRAINT" {
				count = 1
			}
			run("deny", "C == TRUE", "C", "CONSTANT C <- Deny", 0, count, "")
			run("bare false", "C == FALSE", "C", "", 3, 0, "config-error")
			run("disabled alias", "C == TRUE\nUse == C", "Use", "CONSTANT C = FALSE", 3, 0, "config-error")
		case "INVARIANT":
			run("deny", "C == TRUE", "C", "CONSTANT C <- Deny", 1, 1, "invariant")
		case "PROPERTY":
			run("deny", "C == TRUE", "C", "CONSTANT C <- Deny", 3, 0, "config-error")
		}
	}
	for _, tc := range []scenario{
		{"genuinely empty", "C == x=1", "CONSTRAINT C\nINVARIANT Check", 0, 0, "", "Check"},
		{"second constraint", "C == FALSE\nLimit == x<1", "CONSTRAINT C Limit\nCONSTANT C = TRUE\nINVARIANT Check", 0, 1, "", "Check"},
		{"second action constraint", "C == FALSE\nLimit == x'<1", "ACTION_CONSTRAINT C Limit\nCONSTANT C = TRUE\nINVARIANT Check", 0, 1, "", "Check"},
		{"another invariant", "C == x=1\nOther == C /\\ x<1", "INVARIANT C Other\nCONSTANT C = TRUE", 1, 2, "invariant", "Other"},
		{"assumption", "C == FALSE\nASSUME FALSE", "INVARIANT C\nCONSTANT C = TRUE", 3, 0, "assumption", ""},
		{"invalid terminal assignment", "C == TRUE\nD == TRUE", "CONSTANT C <- D\nCONSTANT D = FALSE\nPROPERTY C", 3, 0, "config-error", "C"},
		{"replaced conjunction", "C == TRUE\nD == TRUE /\\ FALSE", "PROPERTY C\nCONSTANT C <- D", 3, 0, "config-error", "C"},
		{"replaced alias", "C == TRUE\nD == Deny", "PROPERTY C\nCONSTANT C <- D", 3, 0, "config-error", "C"},
		{"literal in behavior", "C == FALSE", "INVARIANT Init\nCONSTANT Init = TRUE", 3, 0, "config-error", "Init"},
	} {
		check(tc)
	}
	for _, invalid := range []struct{ name, defs, cfg string }{
		{"duplicate", "", "CONSTANT C = TRUE"},
		{"bad replacement", "", "CONSTANT Check <- Unknown"},
		{"unknown", "", "INVARIANT Unknown"},
		{"missing assignment", "CONSTANT K", "INVARIANT Check"},
		{"missing argument", "I(k) == INSTANCE Support", "PROPERTY I!F"},
	} {
		const unsupported = "CONSTANT C = TRUE\nPROPERTY C"
		for _, order := range []string{"first", "last"} {
			cfg := unsupported + "\n" + invalid.cfg
			if order == "last" {
				cfg = invalid.cfg + "\n" + unsupported
			}
			check(scenario{"unsupported plus " + invalid.name + "/" + order, "C(i) == FALSE\n" + invalid.defs, cfg, 3, 0, "config-error", ""})
		}
	}
	for _, body := range []string{"1=2", "IF TRUE THEN FALSE ELSE TRUE", "~TRUE", "FALSE \\/ FALSE", "~Allow", "PrintT(42) /\\ 1=2"} {
		check(scenario{"evaluated/" + body, "C == TRUE\nD == " + body, "PROPERTY C\nCONSTANT C <- D", 1, 1, "initial", "C"})
	}
	for _, body := range []string{"x>0 /\\ Assert(FALSE,\"stop\")", "x>0 /\\ (1 \\div 0 = 1)", "x>0 /\\ PrintT(42)"} {
		check(scenario{"guard/" + body, "C == " + body, "PROPERTY C", 1, 1, "initial", "C"})
	}
	for _, value := range []string{"FALSE", "1", "\"TRUE\"", "{TRUE}", "Atom"} {
		for _, expr := range []string{"x>0 /\\ D", "D /\\ x>0", "E /\\ x>=0", "x>=0 /\\ E"} {
			check(scenario{"exposed/" + value + "/" + expr, "CONSTANT D\nE == x=0 /\\ D\nC == " + expr, "PROPERTY C\nCONSTANT D = " + value, 3, 0, "config-error", "C"})
		}
		check(scenario{"hidden/" + value, "CONSTANT D\nC == x=0 \\/ D", "PROPERTY C\nCONSTANT D = " + value, 0, 3, "", "C"})
	}
	for _, root := range []string{"F", "Use"} {
		for _, val := range []string{"TRUE", "FALSE"} {
			check(scenario{"postcondition/" + root + "/" + val, "F == FALSE\nUse == F", "POSTCONDITION " + root + "\nCONSTANT F = " + val, 2, 0, "unsupported", root})
		}
	}
}

func TestPredicateAuthoring(t *testing.T) {
	c := emptyStage(t, testbinary.Candidate(t, "."))
	src := predicateModule + "C == PrintT(5) /\\ FALSE \\* configured\n===="
	c.write("Probe.tla", src)
	c.write("Probe.cfg", predicateBehavior+"CONSTRAINT C\nCONSTANT C = TRUE\nINVARIANT Check")
	format, assertFile := formatHelpers(t, c)
	path := c.path("Probe.tla")
	for range 2 {
		c.run(0, "validate", path)
		r := c.run(1, "check", path)
		if r.Property != "Check" || r.Trace == nil || len(r.Trace.States) != 3 {
			t.Fatal(r)
		}
		cmd := exec.CommandContext(t.Context(), c.binary, "check", path, "--json")
		data, err := cmd.Output()
		var got observation
		if err == nil || cmd.ProcessState.ExitCode() != 1 || json.Unmarshal(data, &got) != nil || len(got.Values) != 0 {
			t.Fatal(string(data))
		}
		text, err := exec.CommandContext(t.Context(), c.binary, "check", path).CombinedOutput()
		if err == nil || !strings.Contains(string(text), "Check") {
			t.Fatal(string(text))
		}
		out := format(0, "", "Probe.tla")
		assertFile("Probe.tla", src)
		if !strings.Contains(out, "configured") {
			t.Fatal(out)
		}
		src = out
		c.write("Probe.tla", src)
	}
}

func TestPredicateComposition(t *testing.T) {
	bin := testbinary.Candidate(t, ".")
	t.Run("shared state predicate", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Probe.tla", `---- MODULE Probe ----
EXTENDS Integers
VARIABLE x
C == x = 1
Init == x=0
Next == C /\ x'=(x+1)%3
Check == x<=1
====`)
		c.write("Probe.cfg", predicateBehavior+"CONSTRAINT C\nCONSTANT C = TRUE\nINVARIANT Check")
		r := c.run(1, "check", c.path("Probe.tla"))
		if r.Property != "Check" || r.Trace == nil || len(r.Trace.States) != 3 || r.Trace.States[2]["x"] != "2" {
			t.Fatal(r)
		}
	})
	t.Run("independent liveness", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Probe.tla", predicateModule+`C == FALSE
Goal == <>(x = 3)
Spec == Init /\ [][Next]_x /\ WF_x(Next)
====`)
		c.write("Probe.cfg", "SPECIFICATION Spec\nCONSTANT C = TRUE\nCONSTRAINT C\nPROPERTY C Goal")
		r := c.run(1, "check", c.path("Probe.tla"))
		if r.Kind != "temporal" || r.Property != "Goal" || r.Trace == nil || r.Trace.Loop == 0 || len(r.Trace.States) < 3 {
			t.Fatal(r)
		}
		for i, state := range r.Trace.States {
			j := i + 1
			if j == len(r.Trace.States) {
				j = r.Trace.Loop - 1
			}
			if state["x"] != strconv.Itoa(i%3) || r.Trace.States[j]["x"] != strconv.Itoa((i+1)%3) {
				t.Fatal(r.Trace)
			}
		}
	})
	t.Run("limit leaves checks pending", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Probe.tla", predicateModule+"deadlock == FALSE\n====")
		c.write("Probe.cfg", predicateBehavior+"CONSTRAINT deadlock\nINVARIANT deadlock Check\nCONSTANT deadlock = TRUE")
		r := c.run(2, "check", c.path("Probe.tla"), "--max-states", "2")
		if r.Exhaustive || r.Trace != nil || r.Cause != "state-limit" || !slices.Equal(r.Pending, []string{"deadlock", "Check", "@deadlock"}) {
			t.Fatal(r)
		}
	})
	t.Run("deadlock remains active", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Probe.tla", predicateModule+"C == FALSE\nStop == x=1 /\\ Next\n====")
		c.write("Probe.cfg", "INIT Init\nNEXT Stop\nCONSTRAINT C\nCONSTANT C = TRUE")
		r := c.run(1, "check", c.path("Probe.tla"))
		if r.Kind != "deadlock" || r.Trace == nil || len(r.Trace.States) != 1 {
			t.Fatal(r)
		}
	})
	t.Run("scoped and sibling predicates", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Support.tla", "---- MODULE Support ----\nF == FALSE\n====")
		c.write("Probe.tla", predicateModule+"I == INSTANCE Support\nJ == INSTANCE Support\nOther == ~J!F\n====")
		c.write("Probe.cfg", predicateBehavior+"CONSTRAINT I!F\nINVARIANT Other Check\nCONSTANT I!F = TRUE\nCONSTANT F = [Support] FALSE")
		r := c.run(1, "check", c.path("Probe.tla"))
		if r.Property != "Check" || r.Trace == nil || len(r.Trace.States) != 3 {
			t.Fatal(r)
		}
	})
	t.Run("configuration location", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Probe.tla", predicateModule+"CONSTANT D\nC == x>0 /\\ D\n====")
		c.write("Probe.cfg", predicateBehavior+"PROPERTY C\nCONSTANT D = 1")
		r := c.run(3, "check", c.path("Probe.tla"))
		if r.Kind != "config-error" || r.Property != "C" || r.File != "Probe.cfg" || r.Line != 4 || r.Column != 14 {
			t.Fatal(r)
		}
	})
	t.Run("constant only", func(t *testing.T) {
		c := emptyStage(t, bin)
		c.write("Probe.tla", "---- MODULE Probe ----\nC == FALSE\n====")
		c.write("Probe.cfg", "PROPERTY C\nCONSTANT C = TRUE")
		r := c.run(0, "check", c.path("Probe.tla"))
		if !r.Exhaustive || r.Count != 0 || !slices.Equal(r.Completed, []string{"C"}) {
			t.Fatal(r)
		}
	})
}
