package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// Check both the pinned Java modules and native CLI output without Java.
func testTranslatedModels(t *testing.T, p *projectCLI) {
	fixture := func(t *testing.T, name, kind, inv string) {
		t.Helper()
		data, err := os.ReadFile("../../testdata/pluscal/" + name + "." + kind + ".tla")
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		if inv != "" {
			src = strings.Replace(src, "====", "Observed == "+inv+"\n====", 1)
		}
		if kind == "expected" {
			p.write(name+".tla", src)
		} else {
			p.translateAndSave(t, name+".tla", src)
		}
	}
	run := func(t *testing.T, name, cfg string, code, count int) {
		t.Helper()
		p.write("Model.cfg", "SPECIFICATION Spec\n"+cfg+"\n")
		r := p.run(code, "check", p.path(name+".tla"), "--config", p.path("Model.cfg"), "--max-states", "100")
		if len(r.Translations) != 1 || r.Translations[0].Algorithm != "match" || r.Translations[0].Body != "match" {
			t.Fatalf("unexpected translation evidence: %+v", r)
		}
		switch code {
		case 0:
			if !r.Exhaustive || len(r.Pending) != 0 || count > 0 && int(r.Count) != count {
				t.Fatalf("%s %+v", name, r)
			}
		case 1:
			if r.Trace == nil || r.Trace.Loop < 1 || r.Kind != "temporal" || cfg != "PROPERTY "+r.Property {
				t.Fatalf("%s %+v", name, r)
			}
		case 3:
			if !strings.Contains(r.Message, "defaultInitValue") || r.Translations[0].Source != "not-run" {
				t.Fatal(r)
			}
		}
	}
	for _, tc := range []struct {
		name, cfg   string
		code, count int
	}{
		{"SwitchP", "PROPERTY Termination", 1, 0},
		{"SwitchC", "PROPERTY Termination", 1, 0},
		{"FairSwitch", "PROPERTY Termination", 0, 2},
		{"Swap", "", 0, 2}, {"Names", "", 0, 4}, {"Workers", "", 0, 9},
		{"Calls", "CONSTANT defaultInitValue = 0", 0, 4},
		{"Countdown", "CONSTANT defaultInitValue = 0", 0, 8},
		{"Calls", "", 3, 0},
	} {
		for _, kind := range []string{"expected", "input"} {
			t.Run(fmt.Sprintf("%s/%s/exit%d", tc.name, kind, tc.code), func(t *testing.T) {
				fixture(t, tc.name, kind, "")
				run(t, tc.name, tc.cfg, tc.code, tc.count)
			})
		}
	}
	for _, tc := range []struct {
		name, body, inv string
		count           int
	}{
		{"atomic", "variables x=0,y=0; { L: x:=1; y:=x }", "x=y", 2},
		{"parallel", "variables x=1,y=2; { L: x:=y || y:=x }", "x+y=3", 2},
		{"choices", "variables x=0,y=0; { L: either x:=1 or skip; y:=x }", "x=y", 3},
		{"loop", "variables x=0,y=0; { L: while(x<2){x:=x+1}; y:=x }", "pc # \"Done\" \\/ y=2", 4},
		{"paths", "variable f = <<0,0>>; { L: f[1]:=1 || f[2]:=2 }", "f[2]=2*f[1]", 2},
		{"binding", "variable x=0; { L: with (i \\in {1,2}, j=i+1) { x:=j } }", "x # 1", 3},
		{"goto", "variable x=0; { L: x:=1; goto Stop; Unreachable: x:=2; Stop: skip }", "x # 2", 3},
		{"nested", "variable x=0; { L: if(TRUE){ A: x:=1 }; B: await x=1 }", "pc # \"Done\" \\/ x=1", 4},
		{"locals", "variable d={}; process (p \\in {1,2}) variable v=0; { L: v:=self; d:=d \\cup {v} }", "0 \\notin d", 4},
		{"endless", "variable x=0; { L: while(TRUE){x:=1-x} }", "x \\in {0,1}", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "---- MODULE Model ----\nEXTENDS Naturals\n(* --algorithm Example { " + tc.body + " } *)\nSafe == " + tc.inv + "\n===="
			p.translateAndSave(t, "Model.tla", src)
			run(t, "Model", "INVARIANT Safe", 0, tc.count)
		})
	}

	// Check translated locals, stacks and process updates against independent
	// invariants on both the pinned reference and the CLI-produced module.
	for _, tc := range []struct {
		name, inv, constants string
		count                int
	}{
		{"Swap", `(pc="Step" /\ x=1 /\ y=2) \/ (pc="Done" /\ x=2 /\ y=1)`, "", 2},
		{"Names", `(v_ = (pc[1]="Done")) /\ (v = (pc[2]#"Done"))`, "", 4},
		{"Workers", `done = {i \in {1,2}: pc[i]="Done"}`, "", 9},
		{"Calls", `(pc="Add" => a=1 /\ Len(stack)=1) /\ (pc="Done" => x=1 /\ a=0 /\ stack = <<>>)`, "CONSTANT defaultInitValue = 0\n", 4},
		{"Countdown", `(pc="Test" => n+Len(stack)=3) /\ (pc="Done" => done /\ n=0 /\ stack = <<>>)`, "CONSTANT defaultInitValue = 0\n", 8},
	} {
		for _, kind := range []string{"expected", "input"} {
			t.Run(tc.name+"/state invariant/"+kind, func(t *testing.T) {
				fixture(t, tc.name, kind, tc.inv)
				run(t, tc.name, tc.constants+"INVARIANT Observed", 0, tc.count)
			})
		}
	}

	// With a fair clock, service can stay enabled or alternate between
	// enabled and disabled. Only strong fairness forces intermittent service.
	for _, braces := range []bool{false, true} {
		for _, guard := range []string{"TRUE", "on"} {
			for _, fair := range []string{"", "fair ", "fair+ "} {
				t.Run(fmt.Sprintf("braces=%t/%s/%s", braces, guard, fair), func(t *testing.T) {
					algorithm := "variables on=FALSE, done=FALSE; fair process clock=1 begin Tick: while TRUE do on:=~on end while end process; " + fair + "process worker=2 begin Serve: await " + guard + "; done:=TRUE end process; end algorithm;"
					if braces {
						algorithm = "{ variables on=FALSE, done=FALSE; fair process (clock=1){ Tick: while(TRUE){ on:=~on } } " + fair + "process (worker=2){ Serve: await " + guard + "; done:=TRUE } }"
					}
					src := "---- MODULE Model ----\n(* --algorithm Service " + algorithm + " *)\nServed == <>done\n===="
					code := 1
					if fair == "fair+ " || guard == "TRUE" && fair == "fair " {
						code = 0
					}
					p.translateAndSave(t, "Model.tla", src)
					run(t, "Model", "PROPERTY Served", code, 0)
				})
			}
		}
	}
}
