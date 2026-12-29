package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

// A true guard advances the counter. A false guard returns it to zero.
// Error cases check diagnostics separately from conclusive TLC verdicts.
func TestInstanceOverrides(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const base = "I == INSTANCE Support\nJ == INSTANCE Support"
	const support = "F == FALSE\nUse == F"
	const param = "CONSTANT K\nF == K\nUse == F\nG(v) == K /\\ v"
	const applied = "I(k) == INSTANCE Support WITH K <- k"
	const fixed = "I == INSTANCE Support WITH K <- FALSE"
	const defs = `Allow == TRUE
Deny == FALSE
Neg(a) == ~a
First(a,b) == a
Second(a,b) == b
One(a,b,c) == a
Two(a,b,c) == b
Three(a,b,c) == c
Apply(Op(_),u) == Op(u)
Via(Op(_),u) == Apply(Op,u)
`
	probe := func(t *testing.T, imports, src, middle, guard, setting string, code int) {
		t.Helper()
		c := stage(t, binary)
		c.write("Support.tla", "---- MODULE Support ----\n"+src+"\n====")
		if middle != "" {
			c.write("Middle.tla", "---- MODULE Middle ----\n"+middle+"\n====")
		}
		if !strings.HasPrefix(imports, ",") {
			imports = "\n" + imports
		}
		c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Integers, Sequences"+imports+"\n"+defs+"VARIABLE x\nInit == x=0\nNext == x'=IF "+guard+" THEN (x+1)%3 ELSE 0\nCheck == x<=1\n====")
		c.write("Probe.cfg", "INIT Init\nNEXT Next\nINVARIANT Check\nCONSTANT "+setting+"\n")
		r := c.run(code, "check", c.path("Probe.tla"))
		switch code {
		case 0:
			expected := 1
			if guard == "I(x=1)!F" {
				expected = 2
			}
			if !r.Exhaustive || r.Count != expected || !slices.Contains(r.Completed, "Check") {
				t.Fatal(r)
			}
		case 1:
			if r.Kind != "invariant" || r.Property != "Check" || r.Trace == nil || len(r.Trace.States) != 3 || len(r.Trace.Steps) != 3 {
				t.Fatal(r)
			}
			for i, s := range r.Trace.States {
				if s["x"] != fmt.Sprint(i) {
					t.Fatal(r.Trace)
				}
			}
		case 2:
			if r.Cause == "" || r.Exhaustive || !slices.Equal(r.Pending, []string{"Check", "deadlock"}) {
				t.Fatal(r)
			}
		case 3:
			if strings.Contains(setting, "Allow <- Deny") && !strings.Contains(r.Message, "Allow") {
				t.Fatal(r)
			}
			if r.Kind != "config-error" || !strings.HasSuffix(r.File, "Probe.cfg") || r.Line == 0 {
				t.Fatal(r)
			}
		}
	}
	for _, setting := range []string{"I!F = TRUE", "I!F <- Allow", "F = [Support] TRUE", "F <- [Support] Allow"} {
		for _, guard := range []string{"I!F", "J!F", "I!Use", "J!Use"} {
			code := 0
			if guard == "I!F" || strings.Contains(setting, "[Support]") {
				code = 1
			}
			t.Run(setting+"/"+guard, func(t *testing.T) { probe(t, base, support, "", guard, setting, code) })
		}
	}
	for _, setting := range []string{"F = TRUE", "F <- Allow", "F = [Support] TRUE", "F <- [Support] Allow"} {
		for _, guard := range []string{"F", "Use"} {
			t.Run("anonymous/"+setting+"/"+guard, func(t *testing.T) { probe(t, "INSTANCE Support", support, "", guard, setting, 1) })
		}
	}
	for _, tc := range []struct {
		guard, setting string
		code           int
	}{
		{"I(FALSE)!F", "I!F = TRUE", 1},
		{"I(FALSE)!F /\\ ~I(TRUE)!F", "I!F <- Neg", 1},
		{"I(FALSE)!G(TRUE)", "I!G <- First", 0},
		{"I(FALSE)!G(TRUE)", "I!G <- Second", 1},
		{"I(1 \\div 0 = 0)!F", "I!F = TRUE", 1},
		{"I(FALSE)!G(1 \\div 0 = 0)", "I!G = TRUE", 1},
		{"I(TRUE)!G(FALSE)", "I!G <- First", 1},
		{"I(TRUE)!G(FALSE)", "I!G <- Second", 0},
		{"I(x=1)!F", "I!F <- Neg", 0},
		{"I(FALSE)!F", "I!F <- Allow", 3},
		{"I(FALSE)!F", "I!F <- I!F", 3},
		{"I(FALSE)!F", "I!F = TRUE\nINVARIANT I!F", 3},
		{"Apply(I(FALSE)!G,TRUE)", "I!G <- Second", 2},
		{"Apply(I(FALSE)!G,TRUE)", "I!G = FALSE", 2},
		{"I(FALSE)!G(TRUE)", "I!G <- Neg", 3},
		{"I(FALSE)!G(TRUE)", "G <- [Support] Neg", 2},
	} {
		t.Run(tc.guard+"/"+tc.setting, func(t *testing.T) { probe(t, applied, param, "", tc.guard, tc.setting, tc.code) })
	}
	t.Run("empty sequence skips predicate", func(t *testing.T) {
		probe(t, fixed+"\nFail(v) == 1 \\div 0 = 0", param, "", "SelectSeq(<<>>,I!G) = <<>>", "I!G <- Fail", 1)
	})
	for _, g := range []string{"Apply(I!G,FALSE)", "Via(I!G,FALSE)", "SelectSeq(<<FALSE>>,I!G) = <<FALSE>>"} {
		t.Run(g, func(t *testing.T) { probe(t, fixed, param, "", g, "I!G <- Neg", 1) })
	}
	for _, setting := range []string{"F = TRUE", "F <- Allow", "F = [Support] TRUE"} {
		for _, with := range []string{"", " WITH F <- F"} {
			t.Run("supplier/"+setting+with, func(t *testing.T) {
				probe(t, "INSTANCE Support WITH K <- FALSE\nM == INSTANCE Middle"+with, param, "CONSTANT F\nCall == F", "M!Call", setting, 1)
			})
		}
	}
	for _, setting := range []string{"I!F <- Allow\nAllow <- Deny", "Allow <- Deny\nI!F <- Allow", "I!F = TRUE\nI!F = FALSE", "I!F <- Missing", "I!F <- J!F\nJ!F <- I!F"} {
		t.Run("reject/"+setting, func(t *testing.T) { probe(t, base, support, "", "I!F", setting, 3) })
	}
	for _, setting := range []string{"I!F <- Allow\nAllow = FALSE", "Allow = FALSE\nI!F <- Allow"} {
		t.Run(setting, func(t *testing.T) { probe(t, base, support, "", "I!F", setting, 0) })
	}
	for code, val := range []string{"FALSE", "TRUE"} {
		for _, guard := range []string{"Apply(I!G,TRUE)", "Via(I!G,TRUE)"} {
			t.Run(guard+"/"+val, func(t *testing.T) { probe(t, fixed, param, "", guard, "I!G = "+val, code) })
		}
		t.Run("predicate/"+val, func(t *testing.T) {
			probe(t, fixed, param, "", "SelectSeq(<<FALSE>>,I!G) = <<FALSE>>", "I!G = "+val, 2)
		})
	}
	// A call written inside Middle supplies only the arguments visible there.
	for code, name := range []string{"First", "Second"} {
		for _, direct := range []bool{false, true} {
			guard, want := "I(TRUE)!H", code
			if direct {
				guard, want = "I(TRUE)!J(FALSE)!G(TRUE)", 2
			}
			t.Run(name+"/"+guard, func(t *testing.T) {
				probe(t, "I(k) == INSTANCE Middle WITH W <- k", param, "CONSTANT W\nJ(j) == INSTANCE Support WITH K <- W /\\ j\nH == J(FALSE)!G(TRUE)", guard, "J!G <- [Middle] "+name, want)
			})
		}
	}
	for index, name := range []string{"One", "Two", "Three"} {
		for i := range 3 {
			v := []string{"FALSE", "FALSE", "FALSE"}
			v[i] = "TRUE"
			guard := fmt.Sprintf("I(%s)!J(%s)!G(%s)", v[0], v[1], v[2])
			code := 0
			if i == index {
				code = 1
			}
			t.Run(name+"/"+guard, func(t *testing.T) {
				probe(t, "I(k) == INSTANCE Middle WITH W <- k", param, "CONSTANT W\nJ(j) == INSTANCE Support WITH K <- W /\\ j", guard, "I!J!G <- "+name, code)
			})
		}
	}
	for _, row := range []struct {
		setting string
		want    [3]int
	}{
		{"I!Len <- Zero", [3]int{1, 0, 0}},
		{"Len <- [Support] Zero", [3]int{1, 1, 1}},
		{"Len <- Zero", [3]int{0, 0, 1}},
	} {
		for i, g := range []string{"I!Len(<<1>>) = 0", "J!Len(<<1>>) = 0", "I!Use"} {
			t.Run(g+"/"+row.setting, func(t *testing.T) {
				probe(t, base+"\nZero(s)==0", "EXTENDS Sequences\nUse == Len(<<1>>) = 0", "", g, row.setting, row.want[i])
			})
		}
	}
	// The three columns are the direct path, a call in Middle and one in Support.
	for _, row := range []struct {
		settings string
		want     [3]int
	}{
		{"I!J!F = TRUE", [3]int{1, 0, 0}},
		{"J!F = [Middle] TRUE", [3]int{1, 1, 0}},
		{"F = [Support] TRUE", [3]int{1, 1, 1}},
		{"I!J!F = FALSE\nJ!F = [Middle] TRUE", [3]int{0, 1, 0}},
		{"F = [Support] TRUE\nJ!F = [Middle] FALSE", [3]int{0, 0, 1}},
		{"F = [Support] TRUE\nJ!F = [Middle] FALSE\nI!J!F = TRUE", [3]int{1, 0, 1}},
	} {
		for i, g := range []string{"I!J!F", "I!H", "I!J!Use"} {
			for _, order := range settingOrders(row.settings) {
				t.Run(g+"/"+order, func(t *testing.T) {
					probe(t, "I == INSTANCE Middle", param, "J == INSTANCE Support WITH K <- FALSE\nH == J!F", g, order, row.want[i])
				})
			}
		}
	}
	for _, inc := range []string{", Support", "INSTANCE Support"} {
		for root, val := range []string{"FALSE", "TRUE"} {
			mod := []string{"TRUE", "FALSE"}[root]
			for _, order := range settingOrders("F = " + val + "\nF = [Support] " + mod) {
				for _, g := range []string{"F", "Use", "I!F", "I!Use"} {
					code := root
					if g == "I!F" {
						code = 1 - root
					}
					t.Run(inc+"/"+g+"/"+order, func(t *testing.T) { probe(t, inc+"\nI == INSTANCE Support", support, "", g, order, code) })
				}
			}
		}
	}
	for _, mid := range []string{"INSTANCE Support WITH K <- FALSE", "INSTANCE Support", "EXTENDS Support"} {
		src := support
		if strings.Contains(mid, "WITH") {
			src = param
		}
		for _, order := range settingOrders("F = [Middle] TRUE\nF = [Support] FALSE") {
			for _, g := range []string{"I!F", "I!Use", "I!H"} {
				code := 1
				if g == "I!Use" && src == param {
					code = 0
				}
				t.Run(mid+"/"+g+"/"+order, func(t *testing.T) { probe(t, "I == INSTANCE Middle", src, mid+"\nH == F", g, order, code) })
			}
		}
	}
}

func settingOrders(settings string) []string {
	lines := strings.Split(settings, "\n")
	if len(lines) == 1 {
		return []string{settings}
	}
	slices.Reverse(lines)
	return []string{settings, strings.Join(lines, "\n")}
}

func TestOverrideFairness(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	for _, strength := range []string{"WF", "SF"} {
		for _, reverse := range []bool{false, true} {
			t.Run(fmt.Sprint(strength, reverse), func(t *testing.T) {
				c := stage(t, binary)
				c.write("Support.tla", "---- MODULE Support ----\nF == FALSE\n====")
				arms, code := "0 ELSE (x+1)%3", 1
				if reverse {
					arms, code = "(x+1)%3 ELSE 0", 0
				}
				c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Integers\nVARIABLE x\nI == INSTANCE Support\nInit == x=0\nNext == x'= IF I!F THEN "+arms+"\nCheck == <>(x=2)\nSpec == Init /\\ [][Next]_x /\\ "+strength+"_x(Next)\n====")
				c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Check\nCONSTANT I!F = TRUE")
				r := c.run(code, "check", c.path("Probe.tla"))
				if reverse {
					if !r.Exhaustive || r.Count != 3 || !slices.Contains(r.Completed, "Check") {
						t.Fatal(r)
					}
				} else if r.Kind != "temporal" || r.Property != "Check" || r.Trace == nil || r.Trace.Loop != 1 || len(r.Trace.States) != 1 || r.Trace.States[0]["x"] != "0" {
					t.Fatal(r)
				}
			})
		}
	}
}

func TestOverrideAuthoring(t *testing.T) {
	c := stage(t, testbinary.Candidate(t, "."))
	c.write("Support.tla", "---- MODULE Support ----\nCONSTANT K\nG(v) == K /\\ v\n====")
	c.write("Middle.tla", "---- MODULE Middle ----\nCONSTANT W\nJ(j)==INSTANCE Support WITH K<-W /\\ j\n====")
	const src = `---- MODULE Probe ----
EXTENDS Integers
I(k)== INSTANCE Middle WITH W<-k
Second(a,b,c)==b
VARIABLE x
Init==x=0
Next==x'= IF I(FALSE)!J(x=0)!G(TRUE) THEN 1 ELSE 0
Check==x=0
====`
	const cfg = "INIT Init\nNEXT Next\nINVARIANT Check\nCONSTANT I!J!G <- Second"
	c.write("Probe.tla", src)
	c.write("Probe.cfg", cfg)
	format, assertFile := formatHelpers(t, c)
	check := func() {
		c.run(0, "validate", c.path("Probe.tla"))
		r := c.run(1, "check", c.path("Probe.tla"))
		if r.Trace == nil || len(r.Trace.States) != 2 || r.Trace.States[1]["x"] != "1" || r.Property != "Check" {
			t.Fatal(r)
		}
	}
	check()
	formatted := format(0, "", "Probe.tla")
	assertFile("Probe.tla", src)
	c.write("Probe.tla", formatted)
	check()
	if format(0, "", "Probe.tla") != formatted {
		t.Fatal("unstable formatting")
	}
	assertFile("Probe.cfg", cfg)
}

func TestCompetingReexports(t *testing.T) {
	c := stage(t, testbinary.Candidate(t, "."))
	c.write("Support.tla", "---- MODULE Support ----\nF == TRUE\n====")
	for _, name := range []string{"Left", "Right"} {
		c.write(name+".tla", "---- MODULE "+name+" ----\nEXTENDS Support\n====")
	}
	c.write("Probe.tla", "---- MODULE Probe ----\nI == INSTANCE Left\nJ == INSTANCE Right\nVARIABLE x\nInit == x=0\nNext == x'=x\ndeadlock == I!F /\\ J!F\n====")
	for _, order := range settingOrders("F = [Left] TRUE\nF = [Right] FALSE") {
		c.write("Probe.cfg", "INIT Init\nNEXT Next\nINVARIANT deadlock\nCONSTANT "+order)
		for _, disable := range []bool{false, true} {
			args := []string{"check", c.path("Probe.tla")}
			want := []string{"deadlock", "@deadlock"}
			if disable {
				args = append(args, "--no-deadlock")
				want = want[:1]
			}
			got := c.run(2, args...)
			if got.Count != 0 || got.Exhaustive || !slices.Equal(got.Pending, want) || !strings.Contains(got.Message, "conflicting re-export") {
				t.Fatal(got)
			}
		}
	}
}

func TestOverrideTemporalDefinitions(t *testing.T) {
	c := stage(t, testbinary.Candidate(t, "."))
	c.write("Support.tla", "---- MODULE Support ----\nVARIABLE y\nGoal == <>(y=0)\n====")
	c.write("Probe.tla", `---- MODULE Probe ----
VARIABLE x
I == INSTANCE Support WITH y <- x
J == INSTANCE Support WITH y <- x
Init == x=0
Next == x'=x
Never == <>(x=1)
Check == I!Goal
====`)
	// TLC checks the wrapper but rejects a qualified PROPERTY name.
	// Direct I!Goal exercises gotla's existing directive extension only.
	for _, setting := range []string{"I!Goal <- Never", "Goal <- [Support] Never", "J!Goal <- Never"} {
		for _, property := range []string{"Check", "I!Goal"} {
			t.Run(setting+"/"+property, func(t *testing.T) {
				c.write("Probe.cfg", "INIT Init\nNEXT Next\nPROPERTY "+property+"\nCONSTANT "+setting)
				if setting == "J!Goal <- Never" {
					r := c.run(0, "check", c.path("Probe.tla"))
					if !r.Exhaustive || r.Count != 1 || !slices.Contains(r.Completed, property) {
						t.Fatal(r)
					}
					return
				}
				r := c.run(1, "check", c.path("Probe.tla"))
				if r.Kind != "temporal" || r.Property != property || r.Trace == nil || r.Trace.Loop != 1 || len(r.Trace.States) != 1 || r.Trace.States[0]["x"] != "0" {
					t.Fatal(r)
				}
			})
		}
	}
}
