package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/app/check"
	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/cli"
	"github.com/korya/gotla/internal/eval"
	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/optimize"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/report"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type observation struct {
	result.Result
	Values []string `json:"values"`
}

const cycle = `VARIABLE x
Init == x = 0
Next == x' = (x+1) % 3
`

func preparedCheck(code *program.Program) check.Operations {
	return check.Operations{
		Bind: func(context.Context, project.Request) (project.Prepared, *source.Error) {
			return project.Prepared{Model: &model.Model{}}, nil
		},
		Lower: func(context.Context, *model.Model) (*program.Program, error) { return code, nil },
	}
}

// Run both workers through the application's diagnostic and event handling.
func compareWorkers(t *testing.T, code *program.Program, limit uint32, out string) {
	t.Helper()
	op := preparedCheck(code)
	for _, run := range []func(context.Context, *program.Program, uint32) (result.Result, error){
		func(ctx context.Context, p *program.Program, n uint32) (result.Result, error) {
			return execute(ctx, p, n, eval.New(p), nil)
		},
		explore, explore,
	} {
		op.Explore = run
		r := op.Run(t.Context(), check.Request{Limit: limit})
		r.Version = 1
		var buf bytes.Buffer
		if err := report.Write(&buf, r, true); err != nil || buf.String() != out {
			t.Fatalf("prepared run differs: %v %.512s %.512s", err, buf.String(), out)
		}
	}
}

// These two scalar arguments collide in the primary cache. At k=4
// the resident must survive. At k=256 the second key needs overflow.
const collisionWalk = `VARIABLE x
Init == x=0
Next == x'=(x+1)%4
RECURSIVE Cost(_), Walk(_,_)
Cost(z) == IF z=0 \/ z>10 THEN 0 ELSE 1+Cost(z-1)
Walk(k,u) == IF k=0 THEN x<2 ELSE (Cost(u)>=0 /\ Walk(k-1,IF k=256 THEN 345 ELSE 4))
Check == Walk(256,4)`

func checkCollisionCancellation(t *testing.T, code *program.Program) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	op := preparedCheck(code)
	printed := 0
	op.Explore = func(ctx context.Context, p *program.Program, _ uint32) (result.Result, error) {
		plan, err := optimize.Analyze(ctx, p)
		if err != nil {
			return result.Result{}, err
		}
		w := eval.NewPlanned(plan)
		w.Context = ctx
		w.Print = func(x value.Word) error {
			if x != value.Int(250) {
				t.Fatal("unexpected frame", x)
			}
			printed++
			cancel()
			return nil
		}
		_, err = w.Predicate(p.Invariants[0].Expr, state.View{value.Int(0)})
		return result.Result{}, err
	}
	command := cli.CLI{Check: op.Run, Write: report.Write}
	var out, diag bytes.Buffer
	exit := command.Run(ctx, []string{"check", "Probe.tla", "--json"}, &out, &diag)
	var got observation
	if printed != 1 || exit != 2 || diag.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || got.Outcome != "incomplete" || got.Cause != "cancelled" || got.Trace != nil {
		t.Fatalf("prints %d, exit %d, %s %s", printed, exit, out.String(), diag.String())
	}
}

func TestFiniteCLI(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "gotla")
	if data, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	run := func(t *testing.T, c *projectCLI, code int, args ...string) (string, string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), binary, append([]string{"check", "Probe.tla"}, args...)...)
		cmd.Dir = c.dir
		cmd.Env = []string{"PATH=/nonexistent", "HOME=" + c.root}
		var out, diag bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &diag
		err := cmd.Run()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
			t.Fatalf("%v expected %d %.512s %.512s", err, code, out.String(), diag.String())
		}
		return out.String(), diag.String()
	}
	project := func(t *testing.T, src, cfg string) *projectCLI {
		t.Helper()
		c := stage(t, binary)
		c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Integers, TLC, Sequences, FiniteSets\n"+src+"\n====\n")
		c.write("Probe.cfg", "INIT Init\nNEXT Next\n"+cfg+"\n")
		return c
	}
	check := func(t *testing.T, c *projectCLI, code int, args ...string) observation {
		t.Helper()
		for _, name := range []string{"Probe.tla", "Probe.cfg"} {
			before, err := os.ReadFile(c.path(name))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				after, err := os.ReadFile(c.path(name))
				if err != nil || !bytes.Equal(before, after) {
					t.Errorf("changed input %s: %v", name, err)
				}
			}()
		}
		out, diag := run(t, c, code, append(args, "--json")...)
		var got observation
		if json.Unmarshal([]byte(out), &got) != nil || diag != "" || got.Version != 1 || got.Exhaustive != (code == 0) {
			t.Fatalf("%.512s %.512s", out, diag)
		}
		// Temporal preflight and filesystem failures happen outside the evaluator.
		if code != 4 && !strings.Contains(got.Cause, "temporal") && !strings.Contains(got.Cause, "fairness") {
			var limit uint32
			if len(args) == 2 && args[0] == "--max-states" {
				n, err := strconv.ParseUint(args[1], 10, 32)
				if err != nil {
					t.Fatal(err)
				}
				limit = uint32(n)
			}
			compareWorkers(t, compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg")), limit, out)
		}
		return got
	}
	t.Run("scoped overrides", func(t *testing.T) {
		for _, tc := range []struct {
			name, src, setting string
			code               int
		}{
			{"return edge", "NoWrap == [][I!F \\/ x'>=x]_x", "PROPERTY NoWrap", 1},
			{"invariant", "Safe == I!F \\/ x<=1", "INVARIANT Safe", 1},
			{"always", "Safe == [](I!F \\/ x<=1)", "PROPERTY Safe", 1},
			{"constraint", "Limit == I!F \\/ x<2", "CONSTRAINT Limit\nCHECK_DEADLOCK FALSE", 0},
			{"action constraint", "Limit == I!F \\/ x'<2", "ACTION_CONSTRAINT Limit\nCHECK_DEADLOCK FALSE", 0},
			{"index", "Safe == I!Row[x] = x /\\ J!Row[x] = 0\nIdentity == [k \\in 0..2 |-> k]", "INVARIANT Safe\nCONSTANT I!Row <- Identity", 0},
			{"events", "Log(v) == PrintT(v)\nSafe == I!Emit(x)", "INVARIANT Safe\nCONSTANT I!Emit <- Log", 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := project(t, cycle+"I == INSTANCE Support\nJ == INSTANCE Support\n"+tc.src, tc.setting+"\nCONSTANT I!F = FALSE")
				c.write("Support.tla", "---- MODULE Support ----\nEXTENDS Integers\nF == TRUE\nEmit(v) == TRUE\nRow == [k \\in 0..2 |-> 0]\n====")
				got := check(t, c, tc.code)
				switch tc.name {
				case "return edge":
					if got.Kind != "action" || got.Property != "NoWrap" || got.Trace == nil || len(got.Trace.States) != 4 || got.Trace.States[2]["x"] != "2" || got.Trace.States[3]["x"] != "0" {
						t.Fatal(got)
					}
				case "invariant", "always":
					if got.Kind != "invariant" || got.Property != "Safe" || got.Trace == nil || len(got.Trace.States) != 3 || got.Trace.States[2]["x"] != "2" {
						t.Fatal(got)
					}
					out, diag := run(t, c, 1)
					if !strings.Contains(out+diag, "Safe") || !strings.Contains(out+diag, "x = 2") {
						t.Fatal(out, diag)
					}
				case "events":
					if got.Count != 3 || !slices.Equal(got.Values, []string{"0", "1", "2"}) {
						t.Fatal(got)
					}
				case "index":
					if got.Count != 3 {
						t.Fatal(got)
					}
				default:
					if got.Count != 2 {
						t.Fatal(got)
					}
				}
			})
		}
	})
	t.Run("recursive collisions", func(t *testing.T) {
		for _, tc := range []struct{ name, condition string }{
			{"preserve primary", "k=4"}, {"reuse overflow", "k=256"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := strings.Replace(collisionWalk, "k=256", tc.condition, 1)
				c := project(t, src, "INVARIANT Check")
				out, diag := run(t, c, 1, "--json")
				var got observation
				if diag != "" || json.Unmarshal([]byte(out), &got) != nil || got.Outcome != "violation" || got.Kind != "invariant" || got.Property != "Check" || got.Trace == nil || len(got.Trace.States) != 3 {
					t.Fatal(out, diag)
				}
				for i, s := range got.Trace.States {
					if s["x"] != strconv.Itoa(i) {
						t.Fatal(out)
					}
				}
			})
		}
		t.Run("cancel after repeated hits", func(t *testing.T) {
			src := strings.Replace(collisionWalk, "Cost(u)>=0", `Cost(u)>=0 /\ (k#250 \/ PrintT(k))`, 1)
			c := project(t, src, "INVARIANT Check")
			checkCollisionCancellation(t, compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg")))
		})
	})
	// Avoid compareWorkers only at the depth boundary. The plain worker
	// exhausts its frames computing Cost again, even on the passing model.
	t.Run("recursive limit", func(t *testing.T) {
		data, err := os.ReadFile("../../testdata/models/RecursiveCalls.tla")
		if err != nil {
			t.Fatal(err)
		}
		body := strings.Replace(string(data), "MODULE RecursiveCalls", "MODULE Probe", 1)
		tracked := strings.NewReplacer("EXTENDS Integers", "EXTENDS Integers, TLC", "Check == Walk", `Check == ToString({x}) # "" /\ Walk`).Replace(body)
		for _, variant := range []struct{ mode, module string }{{"ordinary", body}, {"tracked", tracked}} {
			for _, tc := range []struct {
				name, base, guard string
				code              int
				cause             string
			}{
				{"warm violation", "x < 2", "Cost(4) = 4", 1, ""},
				{"warm pass", "TRUE", "Cost(4) = 4", 0, ""},
				{"warm error", `1 \div 0 = 1`, "Cost(4) = 4", 3, ""},
				{"first use too late", "TRUE", `(k # 1 \/ Cost(4) = 4)`, 2, "unsupported:recursion depth"},
				{"state cap", "TRUE", "Cost(4) = 4", 2, "state-limit"},
				{"never returns", "TRUE", "Cost(4) = 4", 2, "unsupported:recursion depth"},
			} {
				t.Run(variant.mode+"/"+tc.name, func(t *testing.T) {
					src := strings.NewReplacer("x < 2", tc.base, "Cost(4) = 4", tc.guard).Replace(variant.module)
					if tc.name == "never returns" {
						src = strings.Replace(src, "Walk(255)", "Walk(-1)", 1)
					}
					c := stage(t, binary)
					c.write("Probe.tla", src)
					code := compileModel(t, c.path("Probe.tla"), c.path("RecursiveCalls.cfg"))
					_, plainErr := execute(t.Context(), code, 0, eval.New(code), nil)
					if plainErr == nil || !strings.Contains(plainErr.Error(), "recursion depth") {
						t.Fatalf("expected the plain evaluator to exhaust its frames, got %v", plainErr)
					}
					args := []string{"--json", "--config", "RecursiveCalls.cfg"}
					if tc.cause == "state-limit" {
						args = append(args, "--max-states", "2")
					}
					out, diag := run(t, c, tc.code, args...)
					var got observation
					if json.Unmarshal([]byte(out), &got) != nil || diag != "" || got.Cause != tc.cause || got.Exhaustive != (tc.code == 0) {
						t.Fatal(out, diag)
					}
					switch tc.code {
					case 0:
						if got.Outcome != "pass" || got.Count != 4 {
							t.Fatal(out)
						}
					case 1:
						if got.Outcome != "violation" || got.Property != "Check" || got.Trace == nil || len(got.Trace.States) != 3 {
							t.Fatal(out)
						}
						for i, s := range got.Trace.States {
							if s["x"] != strconv.Itoa(i) {
								t.Fatal(out)
							}
						}
					case 2:
						if got.Outcome != "incomplete" || got.Trace != nil {
							t.Fatal(out)
						}
					case 3:
						if got.Outcome != "input-error" || got.Kind != "evaluation" || !strings.Contains(got.Message, "positive divisor") || got.Line != 10 || got.File != "Probe.tla" {
							t.Fatal(out)
						}
					}
				})
			}
		}
	})
	for _, tc := range []struct {
		name, guard string
		values      []string
	}{
		{"changing scalar", "Cost(x) = x", nil},
		{"frame argument", "Cost(k) = k", nil},
		{"unused failure", `Skip(1 \div 0)`, nil},
		{"outer binding", `LET L(u) == {i \in 0..10 : i=k+u} IN L(1)={k+1}`, nil},
		{"state read", `LET L(u) == {i \in 0..10 : i=x+u} IN L(1)={x+1}`, nil},
		{"membership", `x \in SetOf(x)`, nil},
		{"call in domain", `Cost(x) \in 0..2`, nil},
		{"lazy event", `Skip(PrintT(k))`, nil},
		{"callback", `Fold(Cost,k)=k`, nil},
		{"two arguments", "Pair(x,2)=x+2", nil},
		{"nested", "Cost(Cost(x))=x", nil},
		{"ordered output", `Cost(x)=x /\ PrintT(k) /\ PrintT(x)`, []string{"3", "0", "2", "0", "1", "0", "3", "1", "2", "1", "1", "1", "3", "2", "2", "2", "1", "2"}},
	} {
		t.Run("recursive helper "+tc.name, func(t *testing.T) {
			src := cycle + `RECURSIVE Cost(_), Walk(_)
Cost(z) == IF z=0 THEN 0 ELSE 1+Cost(z-1)
RECURSIVE Fold(_,_)
Fold(F(_),n) == IF n=0 THEN 0 ELSE F(1)+Fold(F,n-1)
Skip(u) == \A i \in {1} : TRUE
SetOf(u) == {i \in 0..3 : i=u}
Pair(u,v) == (CHOOSE i \in {u} : TRUE) + v
Walk(k) == IF k=0 THEN TRUE ELSE (` + tc.guard + `) /\ Walk(k-1)
Check == Walk(3)`
			got := check(t, project(t, src, "INVARIANT Check"), 0)
			if got.Count != 3 || !slices.Equal(got.Values, tc.values) {
				t.Fatal(got)
			}
		})
	}
	for _, tc := range []struct {
		name, src string
		values    []string
	}{
		{"unused argument", `RECURSIVE R(_,_,_)
R(F(_),n,u)==IF n=0 THEN TRUE ELSE R(F,n-1,F(n))
OK==R(PrintT,2,TRUE)`, nil},
		{"demanded effect", `RECURSIVE R(_,_)
R(F(_),n)==IF n=0 THEN TRUE ELSE F(n) /\ R(F,n-1)
OK==R(PrintT,x)`, []string{"1", "2", "1"}},
		{"effect after return", `RECURSIVE R(_,_)
R(F(_),n)==IF n=0 THEN TRUE ELSE R(F,n-1) /\ F(n)
OK==R(PrintT,x)`, []string{"1", "1", "2"}},
		{"nested effects", `RECURSIVE R(_,_)
R(F(_),n)==IF n=0 THEN TRUE ELSE F(n) /\ R(F,n-1)
Row(i)==R(LAMBDA j:PrintT(i*10+j),2)
OK==R(Row,x)`, []string{"12", "11", "22", "21", "12", "11"}},
	} {
		t.Run("recursive "+tc.name, func(t *testing.T) {
			got := check(t, project(t, cycle+tc.src, "INVARIANT OK"), 0)
			if got.Count != 3 || !slices.Equal(got.Values, tc.values) {
				t.Fatal(got.Values)
			}
		})
	}
	t.Run("scalar dispatch preserves labels and fallbacks", func(t *testing.T) {
		const src = `VARIABLE pc
Init == pc = "start"
Begin == pc = "start" /\ pc' = "work"
Finish == pc = "work" /\ pc' = "end"
Next == Begin \/ Finish
Safe == pc # "end"`
		got := check(t, project(t, src, "INVARIANT Safe"), 1)
		if got.Kind != "invariant" || got.Property != "Safe" || got.Trace == nil || len(got.Trace.Steps) != 3 || got.Trace.Steps[1].Action != "Begin" || got.Trace.Steps[2].Action != "Finish" {
			t.Fatal(got, got.Trace)
		}
		if got := check(t, project(t, src, ""), 1); got.Kind != "deadlock" || got.Trace == nil || len(got.Trace.States) != 3 {
			t.Fatal(got)
		}
		if got := check(t, project(t, strings.Replace(src, `pc = "work"`, `pc = "start"`, 1), "INVARIANT Safe"), 1); got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.Steps[1].Action != "Finish" {
			t.Fatal(got)
		}
		if got := check(t, project(t, strings.Replace(src, `pc = "start"`, "pc = 0", 1), ""), 3); got.Kind != "evaluation" {
			t.Fatal(got)
		}
	})
	t.Run("local membership and empty set lookup", func(t *testing.T) {
		const src = `VARIABLE f
Init == f = <<{}, {1}>>
Next == f' = f
Valid == \A i \in 1..2 : IF f[i] = {} THEN i = 1 ELSE \A j \in 1..2 : (j \in f[i]) <=> j = 1`
		if got := check(t, project(t, src, "INVARIANT Valid"), 0); got.Count != 1 {
			t.Fatal(got)
		}
		for _, v := range []string{"<<0, {1}>>", "<<{}>>"} {
			got := check(t, project(t, strings.Replace(src, "<<{}, {1}>>", v, 1), "INVARIANT Valid"), 3)
			if got.Kind != "evaluation" {
				t.Fatal(got)
			}
		}
	})
	t.Run("EXCEPT updates preserve old values and lazy errors", func(t *testing.T) {
		const src = `VARIABLES f, x
 Init == f = <<0, 0>> /\ x = 0
 Next == /\ f' = [f EXCEPT ![1] = 1 - @, ![3] = 1 \div 0]
         /\ x' = (x + 1) % 6
 Valid == f[1] = x % 2 /\ f[2] = 0
 Stop == x # 5`
		if got := check(t, project(t, src, "INVARIANT Valid"), 0); got.Count != 6 {
			t.Fatal(got)
		}
		got := check(t, project(t, src, "INVARIANT Valid Stop"), 1)
		if got.Property != "Stop" || got.Trace == nil || len(got.Trace.States) != 6 || got.Trace.States[5]["f"] != "<<1, 0>>" {
			t.Fatal(got, got.Trace)
		}
		if got := check(t, project(t, strings.Replace(src, "![3]", "![2]", 1), ""), 3); got.Kind != "evaluation" {
			t.Fatal(got)
		}
	})
	t.Run("long safety witnesses", func(t *testing.T) {
		for _, tc := range []struct {
			name           string
			modulus, limit int
			wrap           bool
		}{
			{"fresh invariant failure", 4098, 0, false},
			{"state limit", 4097, 3840, false},
			{"repeated destination", 4097, 0, true},
			{"repeated destination at capacity", 4097, 4097, true},
			{"late return", 32769, 0, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := strings.Replace(cycle, "% 3", "% "+strconv.Itoa(tc.modulus), 1)
				src += "Bounded == x < " + strconv.Itoa(tc.modulus-1) + "\nNoWrap == [][x' >= x]_x"
				cfg, property, kind, length := "INVARIANT Bounded", "Bounded", "invariant", tc.modulus
				if tc.wrap {
					cfg, property, kind, length = "PROPERTY NoWrap", "NoWrap", "action", tc.modulus+1
				}
				c := project(t, src, cfg)
				var args []string
				if tc.limit != 0 {
					args = []string{"--max-states", strconv.Itoa(tc.limit)}
				}
				if tc.limit != 0 && tc.limit < tc.modulus {
					got := check(t, c, 2, args...)
					if got.Outcome != "incomplete" || got.Cause != "state-limit" || got.Trace != nil ||
						len(got.Completed) != 0 || !slices.Equal(got.Pending, []string{property, "deadlock"}) {
						t.Fatal(got)
					}
					return
				}
				got := check(t, c, 1, args...)
				if got.Outcome != "violation" || got.Property != property || got.Kind != kind ||
					!slices.Equal(got.Completed, []string{property}) || !slices.Equal(got.Pending, []string{"deadlock"}) {
					t.Fatal(got)
				}
				tr := got.Trace
				if tr == nil || tr.Loop != 0 || len(tr.States) != length || len(tr.Steps) != length {
					t.Fatalf("expected %d states and incoming steps", length)
				}
				for i, row := range tr.States {
					action, line, column := "Next", 5, 12
					if i == 0 {
						action, line, column = "Init", 4, 11
					}
					step := tr.Steps[i]
					if row["x"] != strconv.Itoa(i%tc.modulus) || step.Action != action ||
						step.File != "Probe.tla" || step.Line != line || step.Column != column {
						t.Fatalf("step %d: %v %+v", i, row, step)
					}
				}
			})
		}
	})
	t.Run("named set returned by a call", func(t *testing.T) {
		const src = cycle + `Make(n) == UNION {0..i : i \in 0..n}
Corpus == Make(2)
Valid == x \in Corpus /\ (x+3) \notin Corpus
Small == x \in Make(1)`
		c := project(t, src, "INVARIANT Valid")
		p := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
		var operands []int
		for _, ins := range p.Code {
			if ins.Op == program.Contains {
				operands = append(operands, ins.B)
			}
		}
		if len(operands) != 2 || operands[0] != operands[1] || p.Code[operands[0]].Op != program.Fixed {
			t.Fatalf("membership did not share one fixed set: %v", operands)
		}
		if got := check(t, c, 0); got.Count != 3 || !slices.Contains(got.Completed, "Valid") {
			t.Fatal(got)
		}
		if got := check(t, project(t, src, "INVARIANT Small"), 1); got.Property != "Small" || got.Trace == nil || len(got.Trace.States) != 3 || got.Trace.States[2]["x"] != "2" {
			t.Fatal(got)
		}
	})
	t.Run("membership preserves state, effects and lazy errors", func(t *testing.T) {
		const src = cycle + `Make(n) == {n}
CurrentSet == Make(x)
Printed == Make(Print(7, 0))
Bad == Make(1 \div 0)
Valid == x \in CurrentSet /\ 0 \in Printed /\ (x < 3 \/ x \in Bad)
Demand == x < 2 \/ x \in Bad`
		if got := check(t, project(t, src, "INVARIANT Valid"), 0); got.Count != 3 || !slices.Equal(got.Values, []string{"7  0", "7  0", "7  0"}) {
			t.Fatal(got)
		}
		if got := check(t, project(t, src, "INVARIANT Demand"), 3); got.Kind != "evaluation" || !strings.Contains(got.Message, "positive divisor") {
			t.Fatal(got)
		}
	})
	t.Run("disjoint process actions", func(t *testing.T) {
		const src = `VARIABLE pc
Init == pc = <<"a">>
A(i) == pc[i] = "a" /\ pc' = [pc EXCEPT ![i] = "b"]
B(i) == pc[i] = "b" /\ pc' = [pc EXCEPT ![i] = "c"]
C(i) == pc[i] = "c" /\ pc' = [pc EXCEPT ![i] = "a"]
Process(i) == A(i) \/ B(i) \/ C(i)
Next == \E i \in 1..1 : Process(i)
NoReturn == [][pc'[1] # "a"]_pc
Safe == pc[1] # "c"
Spec == Init /\ [][Next]_pc /\ WF_pc(Next)
Live == []<>(pc[1] = "c")
Impossible == <>(pc[1] = "never")`
		tables := func(c *projectCLI, want int) {
			t.Helper()
			code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
			plan, err := optimize.Analyze(t.Context(), code)
			if err != nil || len(plan.Actions) != want {
				t.Fatalf("expected %d action tables: %v, %v", want, plan, err)
			}
		}
		c := project(t, src, "")
		tables(c, 1)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
		if got := check(t, c, 2, "--max-states", "2"); got.Cause != "state-limit" {
			t.Fatal(got)
		}
		if got := check(t, project(t, src, "PROPERTY NoReturn"), 1); got.Kind != "action" || got.Property != "NoReturn" || got.Trace == nil || len(got.Trace.States) != 4 || got.Trace.States[3]["pc"] != `<<"a">>` {
			t.Fatal(got)
		}
		c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Live\n")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
		c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Impossible\n")
		if got := check(t, c, 1); got.Property != "Impossible" || got.Trace == nil || got.Trace.Loop == 0 {
			t.Fatal(got)
		}
		// Keep both participants and all choices within a selected arm.
		// Only A can reach c here, so dropping a choice loses states.
		multi := strings.Replace(src, `<<"a">>`, `<<"a", "a">>`, 1)
		multi = strings.Replace(multi, "1..1", "1..2", 1)
		multi = strings.Replace(multi, `pc' = [pc EXCEPT ![i] = "b"]`, `\E to \in {"b","c"} : pc' = [pc EXCEPT ![i] = to]`, 1)
		multi = strings.Replace(multi, `![i] = "c"`, `![i] = "a"`, 1)
		c = project(t, multi, "")
		tables(c, 1)
		if got := check(t, c, 0); got.Count != 9 {
			t.Fatal(got)
		}
		// The first matching arm only stutters. The second must still
		// reach the invariant failure when labels overlap.
		overlap := strings.Replace(src, `![i] = "b"`, `![i] = "a"`, 1)
		overlap = strings.Replace(overlap, `pc[i] = "b"`, `pc[i] = "a"`, 1)
		c = project(t, overlap, "INVARIANT Safe")
		tables(c, 0)
		if got := check(t, c, 1); got.Property != "Safe" || got.Trace == nil || len(got.Trace.States) != 2 {
			t.Fatal(got)
		}
		effects := strings.Replace(src, `C(i) == pc[i]`, `C(i) == PrintT(i) /\ pc[i]`, 1)
		c = project(t, effects, "")
		tables(c, 0)
		if got := check(t, c, 0); !slices.Equal(got.Values, []string{"1", "1", "1"}) {
			t.Fatal(got)
		}
		for _, tc := range []struct{ initial, message string }{
			{`<<"other">>`, ""}, {`<<0>>`, "incompatible equality"}, {`<<>>`, "outside function domain"},
		} {
			c = project(t, strings.Replace(src, `<<"a">>`, tc.initial, 1), "")
			tables(c, 1)
			if tc.message == "" {
				if got := check(t, c, 1); got.Kind != "deadlock" || got.Trace == nil || len(got.Trace.States) != 1 {
					t.Fatal(got)
				}
			} else if got := check(t, c, 3); got.Kind != "evaluation" || !strings.Contains(got.Message, tc.message) {
				t.Fatal(got)
			}
		}
	})
	t.Run("bounded initial records", func(t *testing.T) {
		const src = `VARIABLE x
D == [z : 0..3000, a : 0..3000]
Starts == {r \in D : r.z+r.a \in 1..25}
Init == x \in Starts
Next == UNCHANGED x
Valid == x.a+x.z \in 1..25
Safe == x.z # 2
Live == <>(x.z = 0)
Spec == Init /\ [][Next]_x /\ WF_x(Next)`
		c := project(t, src, "INVARIANT Valid")
		for _, cap := range []int{349, 350, 351} {
			status := 0
			if cap < 350 {
				status = 2
			}
			r := check(t, c, status, "--max-states", strconv.Itoa(cap))
			if status == 0 && r.Count != 350 || status == 2 && (r.Cause != "state-limit" || !slices.Contains(r.Pending, "Valid")) {
				t.Fatal(r)
			}
		}
		for _, cfg := range []string{"INVARIANT Safe", "PROPERTY Live"} {
			model := project(t, src, cfg)
			model.write("Probe.cfg", "SPECIFICATION Spec\n"+cfg+"\n")
			r := check(t, model, 1)
			if r.Trace == nil || len(r.Trace.States) == 0 {
				t.Fatal(r)
			}
			if cfg == "INVARIANT Safe" {
				if len(r.Trace.States) != 1 || r.Trace.States[0]["x"] != "[a |-> 0, z |-> 2]" {
					t.Fatal(r.Trace)
				}
			} else {
				if r.Trace.Loop < 1 || r.Trace.Loop > len(r.Trace.States) {
					t.Fatal(r.Trace)
				}
				for _, row := range r.Trace.States {
					if row["x"] != "[a |-> 0, z |-> 1]" {
						t.Fatal(r.Trace)
					}
				}
			}
		}
	})
	t.Run("filtered membership", func(t *testing.T) {
		for _, src := range []string{
			`R == 0..3000
D == [a : R, b : R]
S == {r \in D : r.a + r.b \in 1..3000}
Init == x = [a |-> 1, b |-> 0]
OK == x \in S /\ x \in {z \in D : z.b+z.a \in 1..1} /\ [a |-> 0, b |-> 0] \notin S /\ [a |-> 1] \notin S`,
			`Keys == 1..5
Vals == 1..121
D == [Keys -> Vals]
S == {f \in D : f[1] = 1}
Init == x = <<1,2,3,4,5>>
OK == x \in S /\ x \in {z \in D : z[2] = 2} /\ <<2,2,3,4,5>> \notin S /\ <<1,2,3,4,122>> \notin S`,
		} {
			c := project(t, "VARIABLE x\n"+src+"\nNext == UNCHANGED x", "INVARIANT OK")
			if r := check(t, c, 0); r.Count != 1 || len(r.Pending) != 0 {
				t.Fatal(r)
			}
		}
	})
	t.Run("record bounds and action fallback", func(t *testing.T) {
		for _, tc := range []struct {
			domain, sum string
			count       int
		}{
			{`[a : 0..1000000000000,b : 0..0]`, `1000000000000..1000000000000`, 1},
			{`[a : 0..0,b : 0..0,c : 0..1]`, `0..0`, 2},
			{`[a : (-2)..1,b : 0..1]`, `(-1)..0`, 4},
		} {
			c := project(t, `VARIABLE x
Init == x \in {r \in `+tc.domain+` : r.a+r.b \in `+tc.sum+`}
Next == UNCHANGED x`, "")
			if r := check(t, c, 0); int(r.Count) != tc.count {
				t.Fatal(tc, r)
			}
		}
		for _, init := range []string{
			`Init == x = [a |-> 0,b |-> 1] /\ x \in S
Next == UNCHANGED x`,
			`Init == x = [a |-> 0,b |-> 1]
Next == x'=x /\ x' \in S`,
		} {
			c := project(t, `VARIABLE x
S == {r \in [a:0..3000,b:0..3000] : r.a+r.b \in 1..2}
`+init, "")
			if r := check(t, c, 2); r.Cause != "unsupported:function space size" {
				t.Fatal(r)
			}
		}
	})
	t.Run("membership preserves eager failures and ordered effects", func(t *testing.T) {
		const src = `VARIABLE x
Init == x = <<1>>
Next == UNCHANGED x
OK == x \in {f \in [1..1 -> 1..2] : `
		c := project(t, src+`PrintT(f[1]) /\ PrintT(f[1]) /\ f[1]=1}`, "INVARIANT OK")
		if r := check(t, c, 0); strings.Join(r.Values, ",") != "1,1,2,2" {
			t.Fatal(r)
		}
		c = project(t, src+`f[1]=1 \/ 1 \div (2-f[1]) = 0}`, "INVARIANT OK")
		if r := check(t, c, 3); r.Kind != "evaluation" || r.Line != 6 || !strings.Contains(r.Message, "positive divisor") {
			t.Fatal(r)
		}
		c = project(t, src+`f[1]=1} \/ 1 \div 0 = 1`, "INVARIANT OK")
		if r := check(t, c, 0); r.Count != 1 {
			t.Fatal(r)
		}
		c = project(t, strings.Replace(src, "1..1 ->", "1..1000000000000 ->", 1)+`f[1]=1}`, "INVARIANT OK")
		if r := check(t, c, 2); r.Cause != "unsupported:collection size" {
			t.Fatal(r)
		}
	})
	const partitions = `RECURSIVE Total(_,_)
Total(v,S) == IF S={} THEN 0 ELSE LET k == CHOOSE i \in S : TRUE IN v[k]+Total(v,S \ {k})
Parts == {v \in [1..4 -> 1..40] : Total(v,1..4)=40 /\ \A i \in 1..4 : \A j \in (i+1)..4 : v[i] <= v[j]}`
	t.Run("unproven ordered filters", func(t *testing.T) {
		for _, tc := range []struct{ old, new string }{
			{"THEN 0", "THEN 1"},
			{"CHOOSE i \\in S : TRUE", "CHOOSE i \\in S : i = 1"},
			{`S \ {k}`, `S \ {1}`},
			{`Total(v,S \`, `Total(<<1,2,3,4>>,S \`},
			{`Total(v,1..4)`, `Total(v,1..3)`},
			{`i \in 1..4`, `i \in 2..4`},
			{`(i+1)..4`, `(i+2)..4`},
			{`v[i] <= v[j]`, `v[i] <= v[i]`},
			{`v[i] <= v[j]`, `v[i] <= v[j] /\ v[1]=1`},
			{`v[i] <= v[j]`, `PrintT(i) /\ v[i] <= v[j]`},
		} {
			src := strings.Replace(partitions, tc.old, tc.new, 1)
			if src == partitions {
				t.Fatal(tc)
			}
			c := project(t, src+"\nASSUME PrintT(Parts)", "")
			c.write("Probe.cfg", "\n")
			if r := check(t, c, 2); r.Cause != "unsupported:function space size" || r.Line != 5 || len(r.Values) != 0 {
				t.Fatal(tc, r)
			}
		}
	})
	t.Run("ordered partitions and model output", func(t *testing.T) {
		c := project(t, partitions+`
Covers(v) == \A w \in 1..40 : \E a,b \in SUBSET (1..4) : a \cap b={} /\ w+Total(v,a)=Total(v,b)
ASSUME Cardinality(Parts)=478
ASSUME PrintT(<<"$!@$!@$!@$!@$!", {v \in Parts : Covers(v)}>>)`, "")
		c.write("Probe.cfg", "\n")
		r := check(t, c, 0)
		if r.Count != 0 || !slices.Equal(r.Values, []string{`<<"$!@$!@$!@$!@$!", {<<1, 3, 9, 27>>}>>`}) {
			t.Fatal(r)
		}
	})
	t.Run("retained composites across growth and rollback", func(t *testing.T) {
		const src = `VARIABLE x
Root == <<0, {0}>>
Init == x = Root
Next == IF x = Root
        THEN \E i \in 1..1024 : x' = <<i, {i, 0}>>
        ELSE x' = <<0, {0}>>
Valid == x[2] = {0, x[1]}
NoReturn == [][x[1] # 1024 \/ x' # Root]_x`
		c := project(t, src, "INVARIANT Valid")
		checks := []string{"Valid", "deadlock"}
		if got := check(t, c, 0); got.Outcome != "pass" || got.Count != 1025 || !slices.Equal(got.Completed, checks) || len(got.Pending) != 0 {
			t.Fatal(got)
		}
		// Two retained composites per state. Reject the next admission
		// just as the value index starts growing, and again much later.
		for _, limit := range []string{"12", "13", "1000"} {
			limited := check(t, c, 2, "--max-states", limit)
			if limited.Outcome != "incomplete" || limited.Cause != "state-limit" || len(limited.Completed) != 0 || !slices.Equal(limited.Pending, checks) {
				t.Fatal(limit, limited)
			}
		}
		got := check(t, project(t, src, "INVARIANT Valid\nPROPERTY NoReturn"), 1)
		if got.Outcome != "violation" || got.Kind != "action" || got.Property != "NoReturn" || got.Trace == nil ||
			len(got.Trace.States) != 3 || len(got.Trace.Steps) != 3 {
			t.Fatal(got)
		}
		actions := []string{"Init", "Next", "Next"}
		for i, x := range []string{"<<0, {0}>>", "<<1024, {0, 1024}>>", "<<0, {0}>>"} {
			if got.Trace.States[i]["x"] != x || got.Trace.Steps[i].Action != actions[i] {
				t.Fatal("wrong counterexample", i, got.Trace)
			}
		}

		// The last vertex is the first in a new block. A stutter there
		// satisfies Live but is the only loop that can violate Below.
		const temporal = src + `
Live == []<>(x[1] <= 1024)
Below == []<>(x[1] < 1024)`
		live := project(t, temporal, "INVARIANT Valid\nPROPERTY Live")
		complete := []string{"Valid", "Live", "deadlock"}
		if pass := check(t, live, 0); pass.Outcome != "pass" || pass.Count != 1025 ||
			!slices.Equal(pass.Completed, complete) || len(pass.Pending) != 0 {
			t.Fatal(pass)
		}
		if limited := check(t, live, 2, "--max-states", "1024"); limited.Outcome != "incomplete" ||
			limited.Cause != "state-limit" || len(limited.Completed) != 0 || !slices.Equal(limited.Pending, complete) {
			t.Fatal(limited)
		}
		below := check(t, project(t, temporal, "INVARIANT Valid\nPROPERTY Below"), 1)
		if below.Outcome != "violation" || below.Kind != "temporal" || below.Property != "Below" ||
			!slices.Equal(below.Completed, []string{"Valid", "Below", "deadlock"}) || len(below.Pending) != 0 {
			t.Fatal(below)
		}
		tr := below.Trace
		if tr == nil || tr.Loop != 2 || len(tr.States) != 2 || len(tr.Steps) != 2 ||
			tr.States[0]["x"] != "<<0, {0}>>" || tr.States[1]["x"] != "<<1024, {0, 1024}>>" ||
			tr.Steps[0].Action != "Init" || tr.Steps[1].Action != "Next" {
			t.Fatal("wrong recurrence witness", tr)
		}
	})
	t.Run("scratch reuse after a rejected subset or function forces an argument", func(t *testing.T) {
		const src = cycle + `KeepSubset(a) ==
    /\ {s \in SUBSET {1,2,3} : a[1] = x /\ Cardinality(s) = 2} = {{1,2},{1,3},{2,3}}
    /\ a = <<x>>
KeepTable(a) ==
    /\ Cardinality({f \in [1..2 -> {0,1}] : a[1] = x /\ f[1] = 1}) = 2
    /\ a = <<x>>
OK == Cardinality(1..9000) = 9000 /\ KeepSubset(<<x>>) /\ KeepTable(<<x>>)`
		if got := check(t, project(t, src, "INVARIANT OK"), 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("scratch reuse after an enabled probe forces an outer argument", func(t *testing.T) {
		c := project(t, cycle+`Use(a) ==
    /\ Cardinality(1..9000) = 9000
    /\ \A i \in {1,2,3} :
          /\ ENABLED (x' = a[1])
          /\ <<i+10>> # a
          /\ a[1] = x
    /\ a = <<x>>
OK == Use(<<x>>)`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("scratch reuse with nested successor argument and backtracking", func(t *testing.T) {
		const src = `VARIABLE x
Init == x = 0
Step(a) ==
    /\ Cardinality(1..9000) = 9000
    /\ \E k \in {1,2,3} :
        /\ x' = k
        /\ \A i \in {1,2} :
            \A j \in {3,4} :
                /\ << <<i+j+10>> >> # a'
                /\ a'[1][1] = k
        /\ a' = << <<k>> >>
Next == Step(<< <<x>> >>)
BelowThree == x < 3`
		if got := check(t, project(t, src, ""), 0); got.Count != 4 {
			t.Fatal(got)
		}
		got := check(t, project(t, src, "INVARIANT BelowThree"), 1)
		if got.Property != "BelowThree" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[0]["x"] != "0" || got.Trace.States[1]["x"] != "3" {
			t.Fatal(got)
		}
	})
	t.Run("relation filters and counterexample order", func(t *testing.T) {
		const src = `VARIABLE e
Root == {<<i % 2, i>> : i \in 1..12}
Candidates == {1,2,3,4,5,6,7,8,9,10,11,12,13}
Init == e = Root
Next == IF <<1, 13>> \in e THEN e' = Root ELSE e' = e \cup {<<1, 13>>}
Valid == /\ \A x \in 0..1 :
              {y \in Candidates : <<x,y>> \in e} =
                {y \in 1..Cardinality(e) : y % 2 = x}
         /\ {<<0,2>>, <<1,1>>} \subseteq e
         /\ (e \cap Root) = Root
         /\ <<0,1>> \notin e
Small == <<1,13>> \notin e`
		if got := check(t, project(t, src, "INVARIANT Valid"), 0); got.Count != 2 {
			t.Fatal(got)
		}
		got := check(t, project(t, src, "INVARIANT Valid Small"), 1)
		if got.Property != "Small" || got.Trace == nil || len(got.Trace.States) != 2 {
			t.Fatal(got)
		}
		first, last := got.Trace.States[0]["e"], got.Trace.States[1]["e"]
		if !strings.HasPrefix(first, "{<<0, 2>>, <<0, 4>>") || last != strings.TrimSuffix(first, "}")+", <<1, 13>>}" {
			t.Fatal(first, last)
		}
	})
	t.Run("relation filter with a different relation per endpoint", func(t *testing.T) {
		c := project(t, `VARIABLE sets
Init == sets = <<{<<1,i>> : i \in 1..8}, {<<1,i>> : i \in 3..10}>>
Next == UNCHANGED sets
Valid == \A x \in {1} : {y \in {1,2} : <<x,y>> \in sets[y]} = {1}`, "INVARIANT Valid")
		if got := check(t, c, 0); got.Count != 1 {
			t.Fatal(got)
		}
	})
	t.Run("relation grows past the dictionary and shrinks", func(t *testing.T) {
		c := project(t, `VARIABLE e
Root == {<<1,i>> : i \in 1..128}
Init == e = Root
Next == IF <<1,129>> \in e THEN e' = e \ {<<1,129>>} ELSE e' = e \cup {<<1,129>>}
Valid == /\ Root \subseteq e
         /\ \A x \in {1} : {y \in {1,128,129} : <<x,y>> \in e} =
             IF Cardinality(e) = 128 THEN {1,128} ELSE {1,128,129}`, "INVARIANT Valid")
		if got := check(t, c, 0); got.Count != 2 {
			t.Fatal(got)
		}
	})
	t.Run("relation filter delays bad lookups", func(t *testing.T) {
		const src = `VARIABLE e
Init == e = {<<1,i>> : i \in 1..8}
Next == UNCHANGED e
Empty == \A x \in {1} : {y \in {} : <<x,y>> \in <<e>>[2]} = {}
Bad == \A x \in {1} : {y \in {1} : <<x,y>> \in <<e>>[2]} = {}`
		if got := check(t, project(t, src, "INVARIANT Empty"), 0); got.Count != 1 {
			t.Fatal(got)
		}
		if got := check(t, project(t, src, "INVARIANT Bad"), 3); got.Kind != "evaluation" || !strings.Contains(got.Message, "outside function domain") {
			t.Fatal(got)
		}
	})
	t.Run("subset guard preserves outer bindings and sibling choice", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x = {1,3}
Next == \/ \E k \in {4,5} : \E r \in SUBSET (1..5) :
                /\ r \subseteq (x \cup {k})
                /\ PrintT(r)
                /\ x' = x
        \/ /\ PrintT("done")
           /\ UNCHANGED x`, "")
		got := check(t, c, 0)
		want := []string{"{}", "{1}", "{3}", "{4}", "{1, 3}", "{1, 4}", "{3, 4}", "{1, 3, 4}",
			"{}", "{1}", "{3}", "{5}", "{1, 3}", "{1, 5}", "{3, 5}", "{1, 3, 5}", `"done"`}
		if got.Count != 1 || !slices.Equal(got.Values, want) {
			t.Fatal(got)
		}
	})
	t.Run("subset guard over message images", func(t *testing.T) {
		c := project(t, `VARIABLE sent
Init == sent = {<<1,0>>}
Next == \E r \in SUBSET ((1..3) \X {0,1}) :
           /\ r \subseteq (sent \cup {<<i,0>> : i \in {3}} \cup {<<i,1>> : i \in {3}})
           /\ sent' = r
OK == Cardinality(sent) <= 3`, "INVARIANT OK")
		plan, err := optimize.Analyze(t.Context(), compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg")))
		if err != nil || len(plan.SubsetGuards) != 1 {
			t.Fatal(err, plan)
		}
		if got := check(t, c, 0); got.Count != 8 {
			t.Fatal(got)
		}
	})
	t.Run("subset guard defers a lazy error past the empty choice", func(t *testing.T) {
		const src = `VARIABLE x
Init == x = 0
Next == \E r \in SUBSET {1,2,3} :
           /\ r \subseteq (x \cup x)
           /\ PrintT(r)
           /\ x' = x+1
Zero == x = 0`
		c := project(t, src, "")
		if got := check(t, c, 2, "--max-states", "1"); got.Cause != "state-limit" || !slices.Equal(got.Values, []string{"{}"}) {
			t.Fatal(got)
		}
		if got := check(t, c, 3); got.Kind != "evaluation" || got.Line != 6 || !slices.Equal(got.Values, []string{"{}"}) {
			t.Fatal(got)
		}
		got := check(t, project(t, src, "INVARIANT Zero"), 1)
		if got.Property != "Zero" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != "1" || !slices.Equal(got.Values, []string{"{}"}) {
			t.Fatal(got)
		}
	})
	t.Run("subset guard preserves the prefix before a later singleton fails", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x = {1}
Next == \E r \in SUBSET {1,2} :
           /\ r \subseteq (x \cup 42)
           /\ PrintT(r)
           /\ UNCHANGED x`, "")
		if got := check(t, c, 3); got.Kind != "evaluation" || got.Line != 6 || !slices.Equal(got.Values, []string{"{}", "{1}"}) {
			t.Fatal(got)
		}
	})
	t.Run("subset guard checks action returning to a known state", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x = {1,2}
Next == \E r \in SUBSET (1..4) : /\ r \subseteq (x \cup {1,2})
                                  /\ x' = r
NoReturn == [][x # {} \/ x' # {1,2}]_x`, "PROPERTY NoReturn")
		got := check(t, c, 1)
		if got.Property != "NoReturn" || got.Trace == nil || len(got.Trace.States) != 3 || got.Trace.States[0]["x"] != "{1, 2}" || got.Trace.States[1]["x"] != "{}" || got.Trace.States[2]["x"] != "{1, 2}" {
			t.Fatal(got)
		}
	})
	t.Run("subset guard validates the original domain", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x = {}
Next == \E r \in SUBSET (1..19) : /\ r \subseteq x
                                   /\ x' = r`, "")
		if got := check(t, c, 2); got.Cause != "unsupported:powerset size" || got.Line != 5 {
			t.Fatal(got)
		}
		c = project(t, `VARIABLE x
Init == x = 0
Next == \E r \in SUBSET {} : /\ r \subseteq x
                              /\ x' = r`, "")
		if got := check(t, c, 3); got.Kind != "evaluation" || got.Line != 5 {
			t.Fatal(got)
		}
	})
	t.Run("subset guard preserves candidate dependence and output", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x = {}
Next == \E r \in SUBSET {1,2} :
          /\ r \subseteq (x \cup (IF Cardinality(r) = 2 THEN r ELSE {}))
          /\ x' = r`, "")
		if got := check(t, c, 0); got.Count != 4 {
			t.Fatal(got)
		}
		c = project(t, `VARIABLE x
Init == x = {1,2}
Next == \E r \in SUBSET {1,2} :
          /\ r \subseteq (IF PrintT(r) THEN x ELSE {})
          /\ UNCHANGED x`, "")
		if got := check(t, c, 0); !slices.Equal(got.Values, []string{"{}", "{1}", "{2}", "{1, 2}"}) {
			t.Fatal(got)
		}
	})
	t.Run("powerset filter across candidate assignments", func(t *testing.T) {
		const src = `VARIABLES x, y
Init == x = {1} /\ y = {}
Next == /\ \E n \in 1..3 : x' = {n, n+1}
        /\ y' \in SUBSET x'
        /\ \E S \in {a \in SUBSET x' : Cardinality(a) = 1 /\ a \subseteq x'} : S = y'
OK == y \subseteq x /\ Cardinality(y) <= 1
NoFour == 4 \notin y`
		if got := check(t, project(t, src, "INVARIANT OK"), 0); got.Count != 7 {
			t.Fatal(got)
		}
		got := check(t, project(t, src, "INVARIANT OK NoFour"), 1)
		if got.Property != "NoFour" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["y"] != "{4}" {
			t.Fatal(got)
		}
	})
	t.Run("powerset filter error after a cached candidate", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x = 0
Next == /\ x' \in 1..2
        /\ \E k \in 1..2 :
             \E S \in {s \in SUBSET {x'} : Cardinality(s) \div (2-x') = 0} : S = {}`, "")
		if got := check(t, c, 3); got.Kind != "evaluation" || !strings.Contains(got.Message, "positive divisor") {
			t.Fatal(got)
		}
	})
	t.Run("powerset filter preserves effects", func(t *testing.T) {
		c := project(t, cycle+`F == {a \in SUBSET {x} : PrintT(Cardinality(a)) /\ a \subseteq {x}}
OK == Cardinality(F)=2 /\ Cardinality(F)=2`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 || strings.Join(got.Values, ",") != "0,1,0,1,0,1,0,1,0,1,0,1" {
			t.Fatal(got)
		}
	})
	t.Run("choices on every transition", func(t *testing.T) {
		const choices = `VARIABLE x
Init == x = 0
Next == x' \in 0..2
Pick == CHOOSE i \in 0..2: i + 0 = x + 0
Step == [][Pick=x /\ Pick'=x' /\ Pick=Pick /\ Pick'=Pick']_x
NoReturn == [][Pick # 2 \/ Pick' # 0]_x
`
		if got := check(t, project(t, choices, "PROPERTY Step"), 0); got.Count != 3 {
			t.Fatal(got)
		}
		got := check(t, project(t, choices, "PROPERTY Step NoReturn"), 1)
		if got.Kind != "action" || got.Property != "NoReturn" || got.Trace == nil || len(got.Trace.States) != 3 || got.Trace.States[1]["x"] != "2" || got.Trace.States[2]["x"] != "0" {
			t.Fatal(got)
		}
	})
	t.Run("choice substitutions in distinct instances", func(t *testing.T) {
		c := project(t, cycle+`A == INSTANCE Lookup WITH y <- x
B == INSTANCE Lookup WITH y <- (x+1) % 3
Step == [][A!Pick'=B!Pick /\ A!Pick#B!Pick /\ B!Pick'#A!Pick']_x`, "PROPERTY Step")
		c.write("Lookup.tla", `---- MODULE Lookup ----
EXTENDS Integers
VARIABLE y
Pick == CHOOSE i \in 0..2: i + 0 = y + 0
====
`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("filtered function captures state and binder", func(t *testing.T) {
		c := project(t, cycle+`Counts == [i \in 0..2 |-> Len(SelectSeq(<<0,1,2>>,LAMBDA n: n=i /\ n=x))]
OK == \A i \in 0..2 : Counts[i] = (IF i=x THEN 1 ELSE 0)`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("choice fails after earlier successes", func(t *testing.T) {
		c := project(t, cycle+`Pick == CHOOSE i \in 0..1: i + 0 = x + 0
OK == Pick=x`, "INVARIANT OK")
		if got := check(t, c, 3); got.Kind != "evaluation" || !strings.Contains(got.Message, "CHOOSE has no witness") || got.Line != 6 {
			t.Fatal(got)
		}
	})
	t.Run("repeated choices preserve observable calls", func(t *testing.T) {
		c := project(t, cycle+`Pick == CHOOSE i \in 0..2: i + 0 = x + 0 /\ PrintT(i)
OK == Pick=x /\ Pick=x`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 || strings.Join(got.Values, ",") != "0,0,1,1,2,2" {
			t.Fatal(got)
		}
	})
	t.Run("directed walks over a filtered sequence space", func(t *testing.T) {
		c := project(t, cycle+`Path(g)=={p \in Seq(g.node): /\ p # <<>>
                            /\ \A i \in 1..(Len(p)-1): <<p[i],p[i+1]>> \in g.edge}
Walk(m,n,g)==\E q \in Path(g): q[1]=m /\ q[Len(q)]=n
G==[node |-> 0..2, edge |-> {<<0,1>>,<<1,2>>,<<2,3>>,<<3,0>>}]
OK == Walk(x,2,G) /\ Walk(x,x,G) /\ ~Walk(2,0,G) /\ ~Walk(x,3,G)`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("undirected walk checks each edge", func(t *testing.T) {
		c := project(t, cycle+`Edges == IF x<2 THEN {{0,1},{2,1}} ELSE {{0,1}}
Walk(m,n) == \E p \in Seq(0..2):
             /\ p # <<>>
             /\ p[1]=m /\ p[Len(p)]=n
             /\ \A i \in 1..Len(p)-1: {p[i],p[i+1]} \in Edges
OK == Walk(2,0)`, "INVARIANT OK")
		if got := check(t, c, 1); got.Property != "OK" || len(got.Trace.States) != 3 {
			t.Fatal(got)
		}
	})
	for _, edge := range []string{`{p[i],p[i]} \in E`, `{p[i],p[i+2]} \in E`, `{p[i],p[i+1]} \in E /\ FALSE`, `{p[i],p[i+1]} \in p`} {
		t.Run("reject nonlocal walk "+edge, func(t *testing.T) {
			c := project(t, cycle+`E == {{0,1}}
OK == \E p \in Seq(0..2):
             /\ p # <<>>
             /\ p[1]=x /\ p[Len(p)]=x
             /\ \A i \in 1..Len(p)-1: `+edge, "INVARIANT OK")
			out, _ := run(t, c, 2, "--json")
			if !strings.Contains(out, "unsupported:Seq") {
				t.Fatal(out)
			}
		})
	}
	t.Run("generated strings survive state storage", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=ToString(0)
Next == x'= IF x="0" THEN ToString(1) ELSE ToString(0)
OK == x # "1"
Display == [s |-> ToString(x)]`, "INVARIANT OK\nALIAS Display")
		got := check(t, c, 1)
		if got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != `"1"` || got.Trace.Aliases[1]["s"] != `"\"1\""` {
			t.Fatal(got)
		}
	})
	t.Run("TLC text in expressions", func(t *testing.T) {
		c := project(t, cycle+`OK == /\ ToString(x) \in {"0","1","2"}
      /\ ToString(<<x,TRUE>>) \in Seq(STRING)
      /\ ToString("hello") = "\"hello\""
      /\ ToString({2,1}) = "{1, 2}"
      /\ ToString(1..5) = "1..5"
      /\ ToString([val |-> TRUE]) = "[val |-> TRUE]"
      /\ ToString(<<1,2>>) = "<<1, 2>>"`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("postconditions run once after exhaustive search", func(t *testing.T) {
		c := project(t, cycle+`Seen == PrintT(x)
Total == PrintT(TLCGet("distinct")) /\ TLCGet("distinct")=3
Depth == TLCGet("stats").diameter=3`, "INVARIANT Seen\nPOSTCONDITION Total Depth")
		got := check(t, c, 0)
		if !slices.Equal(got.Values, []string{"0", "1", "2", "3"}) || !slices.Contains(got.Completed, "Depth") {
			t.Fatal(got)
		}
		got = check(t, c, 2, "--max-states", "1")
		if got.Cause != "state-limit" || !slices.Contains(got.Pending, "Total") || slices.Contains(got.Values, "3") {
			t.Fatal(got)
		}
	})
	t.Run("postcondition depth counts layers", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x \in {1,2}
Next == x' \in 1..5
Depth == TLCGet("stats").diameter=2
Bad == PrintT(TLCGet("distinct")) /\ TLCGet("distinct") < 5`, "POSTCONDITION Depth\nPOSTCONDITION Bad")
		got := check(t, c, 3)
		if got.Kind != "postcondition" || got.Property != "Bad" || !slices.Equal(got.Values, []string{"5"}) {
			t.Fatal(got)
		}
	})
	t.Run("postcondition pending on temporal failure", func(t *testing.T) {
		c := project(t, cycle+`P == <>(x=1)
Done == PrintT(TLCGet("distinct"))`, "PROPERTY P\nPOSTCONDITION Done")
		got := check(t, c, 1)
		if got.Property != "P" || !slices.Contains(got.Pending, "Done") || len(got.Values) != 0 {
			t.Fatal(got)
		}
	})
	t.Run("reject a postcondition over a state", func(t *testing.T) {
		c := project(t, cycle+"Bad == x=0", "POSTCONDITION Bad")
		out, _ := run(t, c, 3, "--json")
		if !strings.Contains(out, "postcondition cannot reference") {
			t.Fatal(out)
		}
	})
	t.Run("composition hides intermediate states", func(t *testing.T) {
		c := project(t, `ASSUME TLCGet("-Dtlc2.tool.impl.Tool.cdot") = "true"
VARIABLE x
Init == x=0
Left == x' \in {x+10,x+11}
Right == x'=(x-10)%3
Next == Left \cdot Right
OK == x < 3`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("composition shares outer bindings and respects conjuncts", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=0
Add(n) == x'=x+n
Next == \E i \in {1,2}: (x'=x+4) /\ (Add(i) \cdot Add(i)) /\ (x'=x+4)
OK == x=0`, "INVARIANT OK")
		got := check(t, c, 1)
		if tr := got.Trace; got.Property != "OK" || tr == nil || len(tr.States) != 2 || tr.States[1]["x"] != "4" {
			t.Fatal(got)
		}
	})
	t.Run("nested composition and disabled alternatives", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=0
Add == x'=x+1
Blocked == x=0 /\ x'=5
Next == (Add \cdot Blocked) \/ (x=0 /\ ((Add \cdot Add) \cdot Add)) \/ UNCHANGED x
OK == x \in {0,3}`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 2 {
			t.Fatal(got)
		}
	})
	t.Run("composition requires complete intermediate states", func(t *testing.T) {
		c := project(t, `VARIABLES x,y
Init == x=0 /\ y=0
Next == (x'=1) \cdot UNCHANGED <<x,y>>`, "")
		if got := check(t, c, 3); got.Kind != "incomplete-assignment" || got.Property != "y" {
			t.Fatal(got)
		}
	})
	t.Run("composition cannot supply a partial enabled witness", func(t *testing.T) {
		c := project(t, cycle+`OK == ENABLED (Next \cdot Next)`, "INVARIANT OK")
		out, _ := run(t, c, 2, "--json")
		if !strings.Contains(out, "action composition context") {
			t.Fatal(out)
		}
	})
	t.Run("composition binds lazy arguments to each input", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=0
Twice(v) == (x'=v+1) \cdot (x'=v+1)
Next == Twice(x)
OK == x=0`, "INVARIANT OK")
		got := check(t, c, 1)
		if tr := got.Trace; tr == nil || len(tr.States) != 2 || tr.States[1]["x"] != "2" {
			t.Fatal(got)
		}
	})
	t.Run("compact state counterexamples", func(t *testing.T) {
		// A wide initial frontier crosses the packing threshold while
		// keeping the failing path short enough to inspect in full.
		const src = `VARIABLES x, y
Init == /\ x \in 0..65536
        /\ y = <<1>>
Next == /\ x' = (IF x = 65538 THEN 65536 ELSE IF x >= 65536 THEN x+1 ELSE x)
        /\ UNCHANGED y
OK == x < 65538
Display == [now |-> x, later |-> x']
Spec == Init /\ [][Next]_<<x,y>> /\ WF_<<x,y>>(Next)
Bad == <>[](x<=65536)`
		for _, tc := range []struct {
			cfg, goal, last string
			loop            int
		}{
			{"INIT Init\nNEXT Next\nINVARIANT OK", "OK", "65538", 0},
			{"SPECIFICATION Spec\nPROPERTY Bad", "Bad", "65536", 1},
		} {
			c := project(t, src, "")
			c.write("Probe.cfg", tc.cfg+"\nALIAS Display\n")
			got := check(t, c, 1)
			tr := got.Trace
			if got.Outcome != "violation" || got.Property != tc.goal || tr == nil || tr.Loop != tc.loop || len(tr.States) != 3 || len(tr.Aliases) != 3 {
				t.Fatal(got)
			}
			for i, next := range []string{"65537", "65538", tc.last} {
				x := strconv.Itoa(65536 + i)
				if tr.States[i]["x"] != x || tr.States[i]["y"] != "<<1>>" || tr.Aliases[i]["now"] != x || tr.Aliases[i]["later"] != next {
					t.Fatal(i, tr)
				}
			}
		}
	})
	t.Run("compact state mixed traces", func(t *testing.T) {
		// The prefix ends at x=65536. The negative outlier and the next
		// positive value go into the suffix. The return must reuse a prefix ID.
		const src = `VARIABLES x, y
Init == /\ x \in 0..65536
        /\ y = <<1>>
Next == /\ x' = (IF x = 65536 THEN -1 ELSE IF x = -1 THEN 65537 ELSE IF x = 65537 THEN 65536 ELSE x)
        /\ UNCHANGED y
Spec == Init /\ [][Next]_<<x,y>> /\ WF_<<x,y>>(Next)
Safe == x # 65537
NoReturn == [][~(x=65537 /\ x'=65536)]_<<x,y>>
Bad == <>[](x # -1)
Display == [now |-> x, later |-> x']`
		for _, tc := range []struct {
			kind, property, config string
			x                      []string
			loop                   int
		}{
			{"invariant", "Safe", "INVARIANT Safe", []string{"65536", "-1", "65537"}, 0},
			{"action", "NoReturn", "PROPERTY NoReturn", []string{"65536", "-1", "65537", "65536"}, 0},
			{"deadlock", "deadlock", "", []string{"65536", "-1", "65537"}, 0},
			{"temporal", "Bad", "PROPERTY Bad", []string{"65536", "-1", "65537"}, 1},
		} {
			t.Run(tc.kind, func(t *testing.T) {
				body := src
				if tc.kind == "deadlock" {
					body = strings.Replace(body, "Next == ", "Next == /\\ x # 65537\n        ", 1)
				}
				cfg := tc.config + "\nALIAS Display"
				c := project(t, body, cfg)
				if tc.loop != 0 {
					c.write("Probe.cfg", "SPECIFICATION Spec\n"+cfg+"\n")
				}
				got := check(t, c, 1, "--max-states", "65539")
				if got.Outcome != "violation" || got.Kind != tc.kind || got.Property != tc.property {
					t.Fatalf("unexpected verdict: %+v", got)
				}
				tr, n := got.Trace, len(tc.x)
				if tr == nil || tr.Loop != tc.loop || tr.ViewLoop != 0 || len(tr.States) != n || len(tr.Steps) != n || len(tr.Aliases) != n {
					t.Fatalf("unexpected trace: %+v", tr)
				}
				for i, x := range tc.x {
					action := "Next"
					if i == 0 {
						action = "Init"
					}
					later := x
					if i+1 < n {
						later = tc.x[i+1]
					} else if tc.loop != 0 {
						later = tc.x[tc.loop-1]
					}
					row, alias, step := tr.States[i], tr.Aliases[i], tr.Steps[i]
					if len(row) != 2 || row["x"] != x || row["y"] != "<<1>>" || step.Action != action || step.File != "Probe.tla" || step.Line <= 0 || step.Column <= 0 {
						t.Fatalf("state %d: %v via %+v, want x=%s via %s", i, row, step, x, action)
					}
					if len(alias) != 2 || alias["now"] != x || alias["later"] != later {
						t.Fatalf("alias %d: %v, want %s -> %s", i, alias, x, later)
					}
				}
			})
		}
	})
	t.Run("compact state fallback", func(t *testing.T) {
		c := project(t, `VARIABLES x, y
Init == /\ x \in 0..65536
        /\ y = <<1>>
Next == /\ x' = (IF x = 65536 THEN -1 ELSE IF x = -1 THEN 65537 ELSE 65536)
        /\ UNCHANGED y`, "")
		if got := check(t, c, 0); got.Count != 65539 || got.Outcome != "pass" {
			t.Fatal(got)
		}
		if got := check(t, c, 0, "--max-states", "65539"); got.Count != 65539 || got.Outcome != "pass" {
			t.Fatal(got)
		}
		if got := check(t, c, 2, "--max-states", "65538"); got.Cause != "state-limit" || got.Outcome != "incomplete" || got.Trace != nil {
			t.Fatal(got)
		}
	})
	t.Run("alias preserves replay and reads successor", func(t *testing.T) {
		c := project(t, cycle+`OK == x < 2
Display == [now |-> x, later |-> x', label |-> "counter"]`, "INVARIANT OK\nALIAS Display")
		got := check(t, c, 1)
		tr := got.Trace
		if got.Property != "OK" || tr == nil || len(tr.States) != 3 || len(tr.Aliases) != 3 || len(tr.Steps) != 3 {
			t.Fatal(got)
		}
		for i, next := range []string{"1", "2", "2"} {
			a := tr.Aliases[i]
			if len(tr.States[i]) != 1 || tr.States[i]["x"] != strconv.Itoa(i) || a["now"] != tr.States[i]["x"] || a["later"] != next || a["label"] != `"counter"` {
				t.Fatal(tr)
			}
		}
		out, _ := run(t, c, 1)
		if !strings.Contains(out, `Alias: label = "counter", later = 2, now = 1`) {
			t.Fatal(out)
		}
	})
	t.Run("alias on temporal back edge", func(t *testing.T) {
		c := project(t, cycle+`Spec == Init /\ [][Next]_x /\ WF_x(Next)
Bad == <>[](x=0)
Display == [pair |-> <<x,x'>>]`, "")
		c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Bad\nALIAS Display\n")
		tr := check(t, c, 1).Trace
		if tr == nil || tr.Loop == 0 || len(tr.Aliases) != len(tr.States) || len(tr.States) < 3 {
			t.Fatal(tr)
		}
		for i, a := range tr.Aliases {
			next := i + 1
			if next == len(tr.States) {
				next = tr.Loop - 1
			}
			if a["pair"] != "<<"+tr.States[i]["x"]+", "+tr.States[next]["x"]+">>" {
				t.Fatal(tr)
			}
		}
	})
	t.Run("alias evaluation recovers per state", func(t *testing.T) {
		tr := check(t, project(t, cycle+`OK == x<2
Display == [q |-> 1 \div (IF x=1 THEN 0 ELSE 1)]`, "ALIAS Display\nINVARIANT OK"), 1).Trace
		if tr == nil || len(tr.Aliases) != 3 || tr.Aliases[0]["q"] != "1" || tr.Aliases[1]["x"] != "1" || tr.Aliases[1]["_ALIASEvalError"] == "" || len(tr.States[1]) != 1 || tr.Aliases[2]["q"] != "1" {
			t.Fatal(tr)
		}
	})
	for _, tc := range []struct {
		name, expr string
		diagnostic bool
	}{
		{"scalar", "x", false}, {"unavailable", "[s |-> STRING]", true}, {"effects", "[s |-> PrintT(x)]", true},
	} {
		t.Run("alias fallback "+tc.name, func(t *testing.T) {
			got := check(t, project(t, cycle+"OK == x=0\nDisplay == "+tc.expr, "ALIAS Display\nINVARIANT OK"), 1)
			if got.Property != "OK" || len(got.Values) != 0 || got.Trace == nil || len(got.Trace.Aliases) != 2 {
				t.Fatal(got)
			}
			for j, row := range got.Trace.Aliases {
				if row["x"] != strconv.Itoa(j) || (row["_ALIASEvalError"] != "") != tc.diagnostic {
					t.Fatal(row)
				}
			}
		})
	}
	for _, tc := range []struct{ name, src, cfg string }{
		{"unknown", "", "ALIAS Missing"}, {"arity", "A(n) == n", "ALIAS A"}, {"duplicate", "A == x", "ALIAS A\nALIAS A"}, {"temporal", "A == <>(x=1)", "ALIAS A"},
	} {
		t.Run("invalid alias "+tc.name, func(t *testing.T) {
			out, _ := run(t, project(t, cycle+tc.src, tc.cfg), 3, "--json")
			if !strings.Contains(out, `"kind":"config-error"`) {
				t.Fatal(out)
			}
		})
	}
	for _, tc := range []struct {
		name, src, cfg string
		count          int
		values         string
	}{
		{"declared infix and proof names", cycle + `a \prec b == a < b
a ++ b == a+b
a ^^ b == a*b
a & b == a-b
a | b == a+b
OK == (x \prec 3) /\ (1 | 2 & 1 = 2) /\ (1 ++ 2 ^^ x = 1+2*x)
THEOREM TRUE BY DEF \prec, ++, ^^, &, |`, "INVARIANT OK", 3, ""},
		{"set operators as arguments", cycle + `Call(F(_,_)) == F({x,4},{4})
OK == Call(\cap) = {4} /\ Call(\intersect) = {4} /\ Call(\cup) = {x,4} /\ Call(\union) = {x,4}`, "INVARIANT OK", 3, ""},
		{"nested recursive fold captures", cycle + `Fold(op(_,_), seq, base) ==
  LET iter[i \in 0..Len(seq)] == IF i=0 THEN base ELSE op(seq[i], iter[i-1])
  IN iter[Len(seq)]
OK == Fold(LAMBDA t,acc: Fold(LAMBDA a,b:a+b,t,acc), <<<<1,2>>,<<3>>>>,x)=x+6`, "INVARIANT OK", 3, ""},
		{"filtered powerset candidate", cycle + `Parts == {s \in SUBSET SUBSET (0..(6+x)): {x} \in s}
OK == {{x}} \in Parts /\ {{4}} \notin Parts /\ {{x},{9}} \notin Parts`, "INVARIANT OK", 3, ""},
		{"computed safety view", cycle + `V == [seen |-> x=0]`, "VIEW V", 2, ""},
		{"unused alias", cycle + `Display == [ignored |-> 1 \div 0]`, "ALIAS Display", 3, ""},
		{"boxed actions assign both branches", `VARIABLES x,y
Init == x=0 /\ y=0
Next == [x'=1-x]_x /\ [y'=1-y]_y`, "", 4, ""},
		{"boxed stutter enables later guard", `VARIABLES x,y
Init == x=0 /\ y=0
Next == [x'=1-x]_x /\ x'=x /\ y'=1-y`, "", 2, ""},
		{"action override output parameter", `CONSTANT Move(_)
VARIABLES x,y
Init == x=0 /\ y=0
Advance(out) == out=1-x /\ y'=1-y
Next == Move(x')
OK == x=y`, "CONSTANT Move <- Advance\nINVARIANT OK", 2, ""},
		{"view collapses hidden counter", `VARIABLES x,y
Init == x=0 /\ y=0
Next == x'=1-x /\ y'=y+1
V == <<x>>
OK == x=y%2`, "VIEW V\nINVARIANT OK", 2, ""},
		{"filtered overlapping spaces", cycle + `S == {f \in UNION {[1..n -> 0..m] : <<n,m>> \in {<<1,1>>,<<1,2>>,<<0,1>>}} : Len(f)=0 \/ f[1]<2}
OK == S={<<>>,<<0>>,<<1>>}`, "INVARIANT OK", 3, ""},
		{"empty function domain", cycle + `OK == {f \in [{} -> {}] : TRUE}={<<>>} /\ {f \in [{1} -> {}] : TRUE}={}`, "INVARIANT OK", 3, ""},
		{"large filtered function spaces", `VARIABLE x
Limited(S) == UNION {[1..n -> S] : n \in 16..17}
Small == {f \in Seq({0,1}) : \A i \in 1..Len(f): f[i]=0}
Init == x \in Small
Next == UNCHANGED x
OK == x \in Small /\ Len(x) \in 16..17`, "CONSTANT Seq <- Limited\nINVARIANT OK", 2, ""},
		{"nested actions capture caller", `VARIABLES x,y
Init == x=0 /\ y=0
Keep(A) == A /\ UNCHANGED y
Apply(A) == A
Forward(A) == Apply(A)
Move(i) == Forward(Keep(x'=i))
Next == \E i \in 0..2: Move(i)
OK == y=0 /\ ENABLED Move(1)`, "INVARIANT OK", 3, ""},
		{"same wrapper nested", `VARIABLES x,y
Init == x=0 /\ y=0
Wrap(A, v) == A /\ UNCHANGED v
Next == Wrap(Wrap(x'=1-x, y), y)`, "", 2, ""},
		{"unchanged computed guard", `VARIABLES x,y
Init == x=0 /\ y=1
Next == x' \in 0..3 /\ UNCHANGED <<y, (x+y)%2>>
OK == x \in {0,2} /\ y=1`, "INVARIANT OK", 2, ""},
		{"unchanged boolean in action", `VARIABLES x,y
Init == x=0 /\ y=0
Next == x' \in 0..1 /\ y'=IF UNCHANGED x THEN y ELSE 1-y
OK == x=y`, "INVARIANT OK", 2, ""},
		{"unchanged action as predicate", `VARIABLES x,y
Init == x=0 /\ y=0
Update(A) == x' \in 0..1 /\ y'=IF A THEN y ELSE 1-y
Next == Update(UNCHANGED x)
OK == x=y`, "INVARIANT OK", 2, ""},
		{"assert evaluates message", cycle + `OK == Assert(x<=2, PrintT(x))`, "INVARIANT OK", 3, "0;1;2"},
		{"empty lists and surplus assignment", cycle, "CONSTANTS unused = unused\nINVARIANTS\nPROPERTIES\nCONSTANTS", 3, ""},
		{"recursive let and infix operators", cycle + `a ** b == a + b
a \preceq b == a <= b
OK == LET RECURSIVE F(_)
          F(k) == IF k = 0 THEN 0 ELSE 1 ** F(k-1)
      IN F(x) = x /\ x \preceq 2`, "INVARIANT OK", 3, ""},
		{"enabled stuttering and change", cycle + `Hold == UNCHANGED x
OK == /\ ENABLED Hold
      /\ ~ENABLED <<Hold>>_x
      /\ ENABLED <<Next>>_x
      /\ ENABLED [FALSE]_x
      /\ (ENABLED (x=1) <=> x=1)`, "INVARIANT OK", 3, ""},
		{"enabled rollback and alternatives", cycle + `OK == /\ ENABLED ((x'=0 \/ x'=1) /\ x'#0)
      /\ ~ENABLED (x'=1 /\ x'=2)
      /\ ENABLED (x'=x /\ x' \in Nat)
      /\ ENABLED (x' \in {0,1,2} /\ x'#x)
      /\ ~ENABLED (x' \in {})
      /\ ENABLED (x'=x \/ x'=1 \div 0)
      /\ ~ENABLED (FALSE /\ x'=1 \div 0)`, "INVARIANT OK", 3, ""},
		{"enabled substitutions", cycle + `Rise(z) == ENABLED (z'=z+1 /\ z'>z)
Plus(z) == ENABLED (x'=1 /\ z'=2)
Other(k) == x'=k /\ x'>x
OK == /\ Rise(x)
      /\ Plus(x+1)
      /\ \A i \in 0..3: (ENABLED Other(i)) <=> i>x
      /\ LET a == x+1 IN ENABLED Other(a) /\ a>x`, "INVARIANT OK", 3, ""},
		{"enabled partial witness and implication", `VARIABLES x,y
Init == x=0 /\ y=0
Next == x'=1-x /\ y'=1-y
OK == /\ ENABLED (x'=1)
      /\ ENABLED (x'=1 /\ (x'=1 => y'=0))
      /\ ENABLED (x'=0 /\ (x'=1 => y'=0) /\ y'=1)
      /\ ENABLED (x'=1 /\ y'=x')
      /\ ~ENABLED (x'=1 /\ y'=x' /\ y'#1)`, "INVARIANT OK", 2, ""},
		{"enabled first witness", cycle + `OK == ENABLED (\E k \in 0..10000000: x'=k /\ x'=1 /\ PrintT(x'))`, "INVARIANT OK", 3, "1;1;1"},
		{"enabled in successor search", `VARIABLE x
Init == x=0
Can(k) == x<2 /\ x'=k
Next == \/ \E k \in 1..2: x'=k /\ ENABLED Can(3-k) /\ x'=k
        \/ ~ENABLED Can(0) /\ UNCHANGED x
OK == /\ (ENABLED Can(7) <=> x<2)
      /\ ENABLED (x'=1 /\ ENABLED (x'=2) /\ x'=1)
      /\ ~ENABLED (x'=1 /\ ~ENABLED (x'=2))`, "INVARIANT OK", 3, ""},
		{"enabled ignores state constraints", cycle + `Limit == x=0
OK == ENABLED Next /\ ENABLED (x'=100)`, "CONSTRAINT Limit\nINVARIANT OK", 1, ""},
		{"enabled initial and candidate rows", `VARIABLE x
Init == x=0 /\ ENABLED (x'=x+1)
A == x=0 /\ x'=1
Next == x'=1-x /\ (ENABLED A)' = (x=1)`, "", 2, ""},
		{"lazy partial constant", cycle + `F == [n \in {0,1,2,3} |-> 6 \div n]
OK == F[1]=6 /\ F[x+1]=6 \div (x+1)`, "INVARIANT OK", 3, ""},
		{"lazy partial case", cycle + `Keys == {0,1} \cup {2,3}
F == [n \in Keys |-> CASE n=0 -> 2 [] n=1 -> 1 [] n=2 -> 0]
OK == F[x]=2-x /\ F[F[x]]=x`, "INVARIANT OK", 3, ""},
		{"lazy complete constant", cycle + `Keys == {0,1} \cup {2}
F == [n \in Keys |-> CASE n=0 -> 2 [] n=1 -> 1 [] n=2 -> 0]
OK == F[x]=2-x /\ \A k \in Keys: F[F[k]]=k`, "INVARIANT OK", 3, ""},
		{"lazy skip expensive branch", cycle + `F == [n \in {0,1} |-> IF n=0 THEN \A k \in 1..1000000000 : k>0 ELSE TRUE]
OK == F[1]`, "INVARIANT OK", 3, ""},
		{"nested signed tuple keys", cycle + `Keys == {<<x,1>>,<<x,-1>>,<<x,0>>,<<x,-1>>}
OK == LET f == [k \in Keys |-> {k,<<x,0>>}]
      IN Cardinality(Keys)=3 /\ DOMAIN f=Keys
         /\ f[<<x,-1>>]={<<x,0>>,<<x,-1>>} /\ f[<<x,1>>] # f[<<x,-1>>]`, "INVARIANT OK", 3, ""},
		{"quantified paths", cycle + `Paths(S) == UNION {[1..i -> S] : i \in 0..3}
ASSUME \A R \in SUBSET ({1,2} \X {1,2}) :
    \A a,b \in {1,2} :
        (<<a,b>> \in R) <=> (\E q \in Paths({1,2}) :
            Len(q)=2 /\ q[1]=a /\ q[2]=b /\ <<q[1],q[2]>> \in R)`, "", 3, ""},
		// A large range forces scratch reuse before the argument is read again.
		{"quantified lazy argument", cycle + `Use(s) == Cardinality(1..9000)=9000 /\ (\A i \in {1,2,3}: << <<i+4>> >> # s /\ s[1][1]=x) /\ s= << <<x>> >>
OK == Use(Print(10,<< <<x>> >>))`, "INVARIANT OK", 3, "10  <<<<0>>>>;10  <<<<1>>>>;10  <<<<2>>>>"},
		{"quantified primed argument", `VARIABLE x
Init == x=0
Step(v) == Cardinality(1..9000)=9000 /\ x'=(x+1)%3 /\ (\A j \in 1..4: <<j+4>> # v' /\ v'[1]=x') /\ v'[1]=x'
Next == Step(<<x>>)`, "", 3, ""},
		{"quantified retained results", cycle + `ASSUME Cardinality(1..9000)=9000
OK == LET s == {<<x,j>> : j \in 1..4}
          t == {q \in s : <<q[2]>> # <<1>>}
          a == CHOOSE q \in t: q[2]=4
          f == [i,j \in 1..2 |-> <<x,i,j>>]
      IN t={<<x,2>>,<<x,3>>,<<x,4>>} /\ a= <<x,4>> /\ f[2,1]= <<x,2,1>> /\ Cardinality(DOMAIN f)=4`, "INVARIANT OK", 3, ""},
		{"sequence of symbolic record unions", cycle + `Message == [type: {"tok"}, q: Int] \cup [type: {"pl"}]
Token == [type |-> "tok", q |-> x-1]
Inbox == <<Token, [type |-> "pl"]>>
OK == /\ <<Inbox>> \in Seq(Seq(Message))
      /\ [i \in {x} |-> Inbox] \in [{x} -> Seq(Message)]
      /\ <<Token, [type |-> "bad"]>> \notin Seq(Message)
      /\ {<<>>,Inbox} \subseteq Seq(Message)
      /\ <<[q |-> -1]>> \notin Seq([q: Nat])`, "INVARIANT OK", 3, ""},
		{"filtered graph powerset", cycle + `Graphs == {E \in SUBSET (SUBSET (1..5)) : \A e \in E : Cardinality(e)=2}
OK == Cardinality(Graphs)=1024 /\ {} \in Graphs /\ {{1,2},{2,5}} \in Graphs
      /\ {{1}} \notin Graphs /\ {{1,2,3}} \notin Graphs`, "INVARIANT OK", 3, ""},
		{"filter depends on whole graph", cycle + `Graphs == {E \in SUBSET (SUBSET (1..2)) : \A e \in E : Cardinality(E)=1}
OK == Cardinality(Graphs)=5`, "INVARIANT OK", 3, ""},
		{"parameterized symbolic record", cycle + `Array(T) == [elems: Seq(T)]
OK == /\ [elems |-> <<x>>] \in Array({x})
      /\ [elems |-> <<x>>] \notin Array({x+1})
      /\ {[elems |-> <<>>]} \subseteq Array({x})`, "INVARIANT OK", 3, ""},
		{"forwarded binary builtins", cycle + `Apply(Op(_,_),a,b) == Op(a,b)
Forward(Op(_,_),a,b) == Apply(Op,a,b)
OK == /\ Forward(+,x,3) = x+3
      /\ Forward(<,x,x+1)
      /\ ~Forward(<,x+1,x)
      /\ Apply(\div,7,3) = 2`, "INVARIANT OK", 3, ""},
		{"lambda standard signatures", cycle + `Keep(s) == SelectSeq(s,LAMBDA v:v>0)
Order(s) == SortSeq(s,LAMBDA u,v:u<v)
OK == TRUE`, "INVARIANT OK", 3, ""},
		{"lambda choice captures local", cycle + `Unique(S,P(_)) == CHOOSE k \in S : P(k) /\ \A j \in S : P(j) => k=j
OK == LET n==x+1
          item==Unique({{1},{2},{3}},LAMBDA item : n \in item)
      IN item={n}`, "INVARIANT OK", 3, ""},
		{"lambda multiple arguments", cycle + `Apply(P(_,_),a,b)==P(a,b)
OK == Apply(LAMBDA u,v : u-v,x+1,x)=1`, "INVARIANT OK", 3, ""},
		{"lambda forwarded", cycle + `Apply(P(_),a)==P(a)
Pass(Q(_),b)==Apply(Q,b)
OK == \A i \in 0..2 : Pass(LAMBDA u : u+i,x)=x+i`, "INVARIANT OK", 3, ""},
		{"lambda nested same operator", cycle + `Apply(P(_),a)==P(a)
OK == Apply(LAMBDA u: Apply(LAMBDA v: u+v,u),x)=x*2`, "INVARIANT OK", 3, ""},
		{"lambda distinct captured predicates", cycle + `Check(P(_)) == LET Fits(a) == \A i \in 0..2 : P(i)<=a IN Fits(2)
OK == Check(LAMBDA v:v) /\ ~Check(LAMBDA v:v+1)`, "INVARIANT OK", 3, ""},
		{"lambda distinct call sites", cycle + `All(P(_)) == \A i \in 0..2: P(i)
OK == All(LAMBDA n:n<=2) /\ ~All(LAMBDA n:n<=1)`, "INVARIANT OK", 3, ""},
		{"lambda named and standard arguments", cycle + `Apply(P(_),a)==P(a)
OK == LET Add(v)==v+x IN Apply(Add,1)=x+1 /\ Apply(Cardinality,{x})=1`, "INVARIANT OK", 3, ""},
		{"lambda ignores unused inputs", cycle + `Ignore(P(_))==TRUE
Use(P(_))==P(1 \div 0)
OK == Ignore(LAMBDA v: 1 \div 0) /\ Use(LAMBDA v: TRUE)`, "INVARIANT OK", 3, ""},
		{"lambda repeated output", cycle + `Twice(P(_),a)==P(a)+P(a)
OK == Twice(LAMBDA v: Print(v,v),Print(10,x))=x*2`, "INVARIANT OK", 3, "10  0;0  0;0  0;10  1;1  1;1  1;10  2;2  2;2  2"},
		{"lambda delayed capture", cycle + `Use(P(_),a)==P([k \in Nat |-> a+k])
OK == Use(LAMBDA v:v[1],x)=x+1`, "INVARIANT OK", 3, ""},
		{"lambda function argument", cycle + `Apply(P(_),a)==P(a)
OK == Apply(LAMBDA v: v[1],[n \in Nat |-> n+x])=x+1`, "INVARIANT OK", 3, ""},
		{"lambda action", `VARIABLE x
Init == x=0
Use(P(_)) == P(x)
Next == Use(LAMBDA v: v'=(v+1)%3)
OK == ENABLED Use(LAMBDA v: v'=x+1)`, "INVARIANT OK", 3, ""},
		{"lambda action property", cycle + `Use(P(_))==P(x)
OK == [][Use(LAMBDA v: v'=(v+1)%3)]_x`, "PROPERTY OK", 3, ""},
		{"lambda nested powerset", cycle + `Piece == SUBSET (0..20)
OK == {{x},{1,2}} \in SUBSET Piece /\ {{21}} \notin SUBSET Piece /\ {} \in SUBSET Piece`, "INVARIANT OK", 3, ""},
		{"repeated filtered lookups", cycle + `F[n \in 0..3] == {i \in 0..x : i <= 6 \div n}
OK == \A repeat \in 1..3 : \A k \in 1..3 : F[k] = 0..x`, "INVARIANT OK", 3, ""},
		{"lookup in action property", `VARIABLE x
Init == x=0
Next == x' \in 0..2
F[n \in Nat] == {i \in 0..2 : i=x \/ i=n}
OK == [][\A k \in 0..2 : F[k]={x,k} /\ (F[k])'={x',k}]_x`, "PROPERTY OK", 3, ""},
		{"repeated effectful lookup", cycle + `F[n \in Nat] == {Print(n,x+n), x, x+2}
OK == \A k \in 1..2 : F[1]=x..(x+2)`, "INVARIANT OK", 3, "1  1;1  1;1  2;1  2;1  3;1  3"},
		{"lazy unused division", cycle + `F[n \in 0..3] == (6+x) \div n
OK == F[2]=(6+x) \div 2 /\ [i \in 0..3 |-> 6 \div i][2]=3`, "INVARIANT OK", 3, ""},
		{"lazy infinite keys", cycle + `F[n \in Nat] == n+x
OK == LET T == F IN T[x]=2*x /\ [i \in Int |-> x-i][-1]=x+1
      /\ [s \in STRING |-> s]["abc"]="abc"`, "INVARIANT OK", 3, ""},
		{"lazy large finite domain", cycle + `F[n \in 0..1000000000] == n+x
OK == F[999999999]=999999999+x`, "INVARIANT OK", 3, ""},
		{"lazy tuple argument", cycle + `F[<<i,j>> \in {<<1,2>>,<<2,1>>}] == (x+i) \div (j-1)
OK == F[<<1,2>>]=x+1`, "INVARIANT OK", 3, ""},
		{"lazy multiple bounds", cycle + `F[i,j \in Nat, k \in Int] == (i+j) \div k
OK == F[x,1,1]=x+1 /\ F[<<x,1,1>>]=x+1`, "INVARIANT OK", 3, ""},
		{"lazy passed and returned", cycle + `F[n \in Nat] == n+x
Get(A,i) == A[i]
Make(a) == [n \in Nat |-> a+n]
OK == Get(F,1)=x+1 /\ Make(x)[1]=x+1 /\ Get([j \in 0..3 |-> 6 \div j],2)=3`, "INVARIANT OK", 3, ""},
		{"lazy repeated state output", cycle + `F[n \in 0..2] == Print(n,n+x)
OK == F[1]=x+1 /\ F[1]=x+1`, "INVARIANT OK", 3, "1  1;1  1;1  2;1  2;1  3;1  3"},
		{"lazy local domain", cycle + `OK == LET F[n \in 0..Print(x,2)] == Print(n,n+x)
      IN F[1]=x+1 /\ DOMAIN F=0..2`, "INVARIANT OK", 3, "0  2;1  1;1  2;1  2;2  2;1  3"},
		{"lazy local whole first", cycle + `OK == LET F[n \in 0..1] == Print(n,n+x)
      IN F=F /\ F[1]=x+1`, "INVARIANT OK", 3, "0  0;1  1;0  1;1  2;0  2;1  3"},
		{"lazy domain before key", cycle + `OK == LET F == [n \in 0..Print(9,2) |-> Print(n,n)]
      IN F[Print(7,2)]=2 /\ F[Print(8,2)]=2`, "INVARIANT OK", 3, "9  2;7  2;2  2;8  2;2  2"},
		{"lazy finite constants", cycle + `F[n \in 0..1] == Print(n,n)
G == [n \in 0..1 |-> Print(n+10,n)]
OK == G[1]=1 /\ F[0]=0 /\ DOMAIN F=0..1`, "INVARIANT OK", 3, "0  0;1  1;10  0;11  1"},
		{"lazy partial table fallback", cycle + `F[n \in 0..3] == Print(n,6 \div (2-n))
OK == F[1]=6`, "INVARIANT OK", 3, "0  3;1  6;1  6"},
		{"lazy unused function", cycle + `F[n \in 0..2] == PrintT(n)
G[n \in Nat] == PrintT(n)
OK == TRUE`, "INVARIANT OK", 3, "0;1;2"},
		{"lazy infinite repeats", cycle + `F[n \in Nat] == Print(n,n)
OK == F[2]=2 /\ F[2]=2`, "INVARIANT OK", 3, "2  2;2  2"},
		{"lazy state change", `VARIABLE x
F[n \in Nat] == (x+n)%3
Init == x=0
Next == x'=F[1]
OK == F[0]=x`, "INVARIANT OK", 3, ""},
		{"lazy recursive operator value", cycle + `RECURSIVE Get(_,_)
Get(A,n) == IF n=0 THEN A[1] ELSE Get(A,n-1)
F[n \in 0..2] == n+x
OK == Get(F,2)=x+1`, "INVARIANT OK", 3, ""},
		{"recursive set keys", cycle + `OK == LET Sum[S \in SUBSET (1..21)] ==
                IF S = {} THEN 0 ELSE LET k == CHOOSE i \in S: TRUE
                                      IN k + Sum[S \ {k}]
      IN Sum[{1,2,3}] = 6`, "INVARIANT OK", 3, ""},
		{"recursive memo captures and states", cycle + `Twice(v) == LET F[n \in Nat] == IF n=0 THEN x+v ELSE F[n-1]+F[n-1]
            IN F[5]
OK == \A i \in 1..4: Twice(i)=32*(x+i)`, "INVARIANT OK", 3, ""},
		{"recursive memo mapping", cycle + `F[n \in Nat] == [i \in 1..2 |-> IF n=0 THEN x+i ELSE F[n-1][i]+F[n-1][i]]
OK == F[3][2]=8*(x+2)`, "INVARIANT OK", 3, ""},
		{"recursive memo collision", cycle + `F[n \in Int] == IF n=0 THEN F[-1]+F[31]+F[-1] ELSE n+x
OK == F[0]=29+3*x`, "INVARIANT OK", 3, ""},
		{"recursive memo nested calls", cycle + `F[n \in Nat] == IF n=0 THEN x ELSE F[n-1]+F[n-1]
G[n \in Nat] == IF n=0 THEN F[2] ELSE G[n-1]+G[n-1]+F[n]
OK == G[2]=24*x`, "INVARIANT OK", 3, ""},
		{"recursive memo preserves output", cycle + `F[n \in Nat] == IF n=0 THEN Print(x,1) ELSE F[n-1]+F[n-1]
OK == F[1]=2`, "INVARIANT OK", 3, "0  1;0  1;1  1;1  1;2  1;2  1"},
		{"recursive memo preserves lazy output", cycle + `Twice(a) == LET F[n \in Nat] == IF n=0 THEN a ELSE F[n-1]+F[n-1]
            IN F[2]
OK == Twice(Print(x,1))=4`, "INVARIANT OK", 3, "0  1;1  1;2  1"},
		{"recursive natural alias", cycle + `Fib[n \in Nat] == IF n<2 THEN 1 ELSE Fib[n-1]+Fib[n-2]
OK == LET T == Fib IN T[8]=34`, "INVARIANT OK", 3, ""},
		{"recursive captured state", cycle + `Sum(a) == LET F[k \in 0..x] == IF k=0 THEN a ELSE LET j == k-1 IN F[j]+k
          IN F[x]
OK == \A n \in 1..2: Sum(n) = n + ((x*(x+1)) \div 2)`, "INVARIANT OK", 3, ""},
		{"recursive grouped arguments", cycle + `F[i,j \in 0..2,k \in Int] == IF i=0 THEN j+k ELSE F[i-1,j,k]
OK == F[<<x,1,-2>>] = -1`, "INVARIANT OK", 3, ""},
		{"recursive tuple pattern", cycle + `F[<<i,j>> \in (0..2) \X (0..2)] == IF i=0 THEN j ELSE F[<<i-1,j>>]+1
OK == F[<<x,1>>] = x+1`, "INVARIANT OK", 3, ""},
		{"recursive finite value", cycle + `F[n \in 0..3] == IF n=0 THEN x ELSE n*F[n-1]
OK == F[3]=6*x /\ DOMAIN F = 0..3`, "INVARIANT OK", 3, ""},
		{"recursive repeated output", cycle + `OK == LET F[n \in 0..Print(x,3)] == IF n=0 THEN 0 ELSE Print(n,F[n-1]+1)
      IN F[2]=2 /\ F[1]=1`, "INVARIANT OK", 3, "0  3;1  1;2  2;1  1;1  3;1  1;2  2;1  1;2  3;1  1;2  2;1  1"},
		{"recursive unused key", cycle + `F[n \in 1..3] == IF n=2 THEN x ELSE F[n-1]
OK == F[3]=x`, "INVARIANT OK", 3, ""},
		{"infinite function ranges", cycle + `Numbers == Int
OK == /\ <<x, -1>> \in [1..2 -> Numbers]
      /\ <<x, -1>> \notin [1..2 -> Nat]
      /\ <<>> \in [{} -> Nat]
      /\ <<TRUE,1>> \notin [{1,3} -> Nat]
      /\ <<x>> \notin [1..2 -> Nat]
      /\ {<<x>>, <<2>>} \subseteq [1..1 -> Nat]
      /\ LET N == Nat IN <<x>> \in [1..1 -> N]`, "INVARIANT OK", 3, ""},
		{"nested record and sentinel", cycle + `CONSTANT Null
OK == /\ [slots |-> <<x,Null>>, active |-> {x}] \in
          [slots: UNION {[1..2 -> Int \union {Null}]}, active: SUBSET Nat]
      /\ [bad |-> TRUE] \notin [good: Nat]
      /\ <<Null>> \notin [1..1 -> Int]
      /\ <<TRUE>> \in [1..1 -> Int \cup {TRUE}]
      /\ <<x>> \in [1..1 -> (Nat \ {x+1})]`, "CONSTANT Null = Null\nINVARIANT OK", 3, ""},
		{"filtered range binds candidate", cycle + `Positive == {n \in Nat : n > 0}
OK == /\ (<<x>> \in [1..1 -> Positive] <=> x > 0)
      /\ <<x>> \in [1..1 -> {i \in Int : i = x}]
      /\ <<-1>> \notin [1..1 -> {i \in Nat : 1 \div 0 = i}]
      /\ <<>> \in [{} -> {i \in Nat : 1 \div 0 = i}]
      /\ {x, x+1} \subseteq {n \in Nat : n >= x}`, "INVARIANT OK", 3, ""},
		{"finite range override", cycle + `Limit == 0..1
OK == (<<x>> \in [1..1 -> Nat]) <=> x < 2`, "CONSTANT Nat <- Limit\nINVARIANT OK", 3, ""},
		{"ordered domain effects", cycle + `OK == /\ <<x,x+1>> \in [1..2 -> Nat \cup {Print(x,5)}]
         /\ <<x,x+1>> \in [1..2 -> {n \in Nat : PrintT(n)}]`, "INVARIANT OK", 3, "0  5;0;1;1  5;1;2;2  5;2;3"},
		{"shared local type", cycle + `OK == LET T == [1..1 -> Nat \cup {Print(x,5)}]
          N == {v \in Int : v = x}
      IN <<x>> \in T /\ <<5>> \in T /\ <<x>> \in [1..1 -> N]`, "INVARIANT OK", 3, "0  5;1  5;2  5"},
		{"record filter order", cycle + `OK == [first |-> x, second |-> x+1] \in
        [second: {v \in Nat : PrintT(v)}, first: {w \in Nat : PrintT(w)}]`, "INVARIANT OK", 3, "0;1;1;2;2;3"},
		{"integer domains", cycle + `OK == {x,-1} \subseteq Int /\ ~({-1} \subseteq Nat)
        /\ {x} \subseteq Nat /\ {} \subseteq Int
        /\ ({x} \subseteq (Nat \ {0}) <=> x # 0)`, "INVARIANT OK", 3, ""},
		{"bounded Nat", cycle + `Limit == 0..2
OK == (\A i \in Nat : i <= 2) /\ ~({3} \subseteq (Nat \ {0}))`, "CONSTANT Nat <- Limit\nINVARIANT OK", 3, ""},
		{"print every state", cycle + `OK == Print(x, x^2) = x*x`, "INVARIANT OK", 3, "0  0;1  1;2  4"},
		{"primed output argument", `CONSTANT Send(_,_)
VARIABLE x
Init == x = 0
Put(old,new) == new = 1-old
Next == Send(x,x')`, "CONSTANT Send <- Put", 2, ""},
		{"forwarded primed choice", `VARIABLE x
Init == x = 0
Pick(output) == output \in {0,1}
Forward(arg) == Pick(arg)
Next == Forward(x')`, "", 2, ""},
		{"current argument is guard", `VARIABLE x
Init == x = 0
Guard(v) == v = 0
Next == (Guard(x) /\ x'=1) \/ (x=1 /\ x'=0)`, "", 2, ""},
		{"primed split", "VARIABLE x\nInit == x=0\n" + `A(v) == (x'=0 \/ x'=1) /\ v'=1
Next == A(x+0)`, "", 2, ""},
		{"primed split reversed", "VARIABLE x\nInit == x=0\n" + `A(v) == (x'=1 \/ x'=0) /\ v'=1
Next == A(x+0)`, "", 2, ""},
		{"primed slot", "VARIABLE x\nInit == x=0\n" + `A(v) == (x'=0 \/ x'=1) /\ v'=1
Next == A(x)`, "", 2, ""},
		{"primed choice", "VARIABLE x\nInit == x=0\n" + `A(v) == x' \in {0,1} /\ v'=1
Next == A(x+0)`, "", 2, ""},
		{"record filter", cycle + `R == {[a |-> 1,b |-> 0],[b |-> 1,a |-> 1],[a |-> 0,b |-> 0]}
OK == \A k \in {0,1} : Cardinality({r \in R : r.a=1 /\ r.b=k})=1 /\ x>=0`, "INVARIANT OK", 3, ""},
		{"short-circuit missing field", cycle + `OK == Cardinality({r \in {[a |-> x]} : r.a=3 /\ r.b=1})=0`, "INVARIANT OK", 3, ""},
		{"changing record input", cycle + `F(i) == [a |-> i+x, b |-> {x,i}, c |-> [j \in {0,1} |-> i+j+x]]
OK == \A i \in {0,1,2} : F(i).c[0]=i+x /\ F(i).b={x,i}`, "INVARIANT OK", 3, ""},
		{"cached successor", cycle + `F(i) == [a |-> i+x, b |-> {x,i}, c |-> [j \in {0,1} |-> i+j+x]]
P == [][F(x').c[1] = x'+1+x]_x`, "PROPERTY P", 3, ""},
		{"guarded alternatives", cycle + `OK == \E i \in {0,1,2}, j \in {0,1} : (x=i /\ j=1) \/ (x=3 /\ 1 \div j=1)`, "INVARIANT OK", 3, ""},
		{"record effect order", cycle + `OK == [z |-> PrintT(x), a |-> PrintT(x+1)].a`, "INVARIANT OK", 3, "0;1;1;2;2;3"},
		{"ordered witnesses", cycle + `OK == \E a \in {2,1}, b \in {2,1} : PrintT(<<x,a,b>>) /\ (a+b=3 \/ 1 \div (2-a)=0)`, "INVARIANT OK", 3, "<<0, 1, 1>>;<<0, 1, 2>>;<<1, 1, 1>>;<<1, 1, 2>>;<<2, 1, 1>>;<<2, 1, 2>>"},
		{"vacuous bounds", cycle + `OK == /\ (\A a \in {1}, b \in {} : 1 \div x=0)
      /\ ~(\E a \in {}, b \in {1 \div x} : TRUE)`, "INVARIANT OK", 3, ""},
		{"set scans", cycle + `S == {0,1,2,3,4,5,6,7,8,9,10,11,12,13}
OK == /\ {i \in S : i>=x} = x..13
      /\ {i % 2 : i \in S} = {0,1}
      /\ (CHOOSE i \in S : i>=x) = x`, "INVARIANT OK", 3, ""},
		{"mixed bounds", cycle + `OK == /\ (\E i \in {x}, j \in 1..1000000000 : i=x /\ j=1)
      /\ (\A i,j \in {x} : i=j)
      /\ (\A <<a,b>> \in {<<x,x>>} : a=b)`, "INVARIANT OK", 3, ""},
		{"nested binding", cycle + `OK == \A i \in {x,x+1} : \E j \in {i} : i=j`, "INVARIANT OK", 3, ""},
		{"quantified edge", cycle + `P == [][\E i \in {x,x'} : i=x' /\ i#x]_x`, "PROPERTY P", 3, ""},
		{"unused cache argument", cycle + `F(a,b) == \A j \in {1} : IF a THEN TRUE ELSE b = j
OK == F(TRUE, 1 \div x)`, "INVARIANT OK", 3, ""},
		{"membership preserves effects", cycle + `Log == TRUE \in {TRUE,PrintT(x),PrintT(x)}`, "INVARIANT Log", 3, "0;0;1;1;2;2"},
		{"nested membership", cycle + `OK == {x,1} \in {{1,x},{x,1}}`, "INVARIANT OK", 3, ""},
		{"effects in functions", cycle + `F == [i \in {1,2} |-> PrintT(x)]
OK == F=F`, "INVARIANT OK", 3, "0;0;0;0;1;1;1;1;2;2;2;2"},
		{"outer binding", cycle + `F(v) == [i \in {1} |-> v+x]
OK == \A j \in 1..3 : F(j)[1]=j+x`, "INVARIANT OK", 3, ""},
		{"constant argument changes", cycle + `F(a) == \E i \in 1..3 : i=a
OK == \A j \in 0..3 : F(j)=(j>0)`, "INVARIANT OK", 3, ""},
		{"repeated field", cycle + `OK == \A r \in {[a |-> x,b |-> 1],[b |-> 1]} : r.b=1`, "INVARIANT OK", 3, ""},
		{"spill", cycle + `OK == Cardinality({i+x : i \in 1..40})=40`, "INVARIANT OK", 3, ""},
		{"known and duplicate edges", `VARIABLE x
Init == x=0 \/ x=0
Next == x'=1 \/ x'=1
Step == [][PrintT(<<x,x'>>)]_x
Log == PrintT(x)`, "INVARIANT Log\nPROPERTY Step", 2, "0;1;<<0, 1>>;<<0, 1>>;<<1, 1>>;<<1, 1>>"},
		{"unchanged projection", `VARIABLES x,y
Init == x=0 /\ y=0
Next == x'=x /\ y'=1
Ref == [][y'=0]_x`, "PROPERTY Ref", 2, ""},
		{"lazy projection", cycle + `Ref == [][TRUE]_(1 \div 0)`, "PROPERTY Ref", 3, ""},
		{"excluded seed", cycle + `Keep == x>0
Log == PrintT(x)`, "CONSTRAINT Keep\nINVARIANT Log", 0, "0"},
		{"action constraint", cycle + `Keep == PrintT(<<x,x'>>) /\ x'=1`, "ACTION_CONSTRAINT Keep", 2, "<<0, 1>>;<<1, 2>>"},
		{"action predicate", cycle + `A == \E y \in 0..2 : y = x' /\ UNCHANGED (x % 1)
P == Init /\ [][A]_x`, "PROPERTY P", 3, ""},
		{"root substitution", cycle + `A == [][x'>=x]_x
B == [][x'<=2]_x
P == Init /\ A`, "CONSTANT A <- B\nPROPERTY P", 3, ""},
		{"formals in both states", cycle + `Step(v) == v' = (v+1)%3
P == [][Step(x)]_x`, "PROPERTY P", 3, ""},
		{"atoms", `CONSTANTS A,B
VARIABLE x
Init == x \in {A,B,"Blue"}
Next == UNCHANGED x
Log == PrintT(x) /\ A # B /\ B # "Blue"`, "CONSTANTS A = Red B = Blue\nINVARIANT Log", 3, `"Blue";Blue;Red`},
		{"canonical keys", `VARIABLE x
Init == x \in {<<1,2>>, [i \in 1..2 |-> i]}
Next == UNCHANGED x
Log == PrintT(x) /\ [a |-> 1] = [i \in {"a"} |-> 1] /\ (<<>> = [i \in {} |-> 1])`, "INVARIANT Log", 1, "<<1, 2>>"},
		{"finite spaces", cycle + `S == {i+1 : i \in {0,1,2}}
Log == /\ {y \in S : y < 3} = {1,2}
       /\ UNION (SUBSET S) = S
       /\ Cardinality(S \X S) = 9
       /\ Cardinality([S -> {0,1}]) = 8
       /\ Cardinality([a : S, b : S]) = 9
       /\ DOMAIN [i \in S |-> x] = S
       /\ PrintT(CHOOSE y \in S : y=x+1)`, "INVARIANT Log", 3, "1;2;3"},
		{"cartesian tuple sums", cycle + `RECURSIVE Sum(_)
Sum(s) == IF s = <<>> THEN 0 ELSE Head(s)+Sum(Tail(s))
Triples == (0..1) \X (1..2) \times {x}
OK == /\ Cardinality(Triples) = 4
      /\ \A t \in Triples : Len(t) = 3 /\ Sum(t) = t[1]+t[2]+x
      /\ <<0,2,x>> \in (0..1) \times (1..2) \X {x}
      /\ <<0,2>> \notin {0} \X {2} \X {x}
      /\ <<0,2,1>> \notin {0} \X {2} \X {0}
      /\ ({} \X {x} \X {1}) = {}`, "INVARIANT OK", 3, ""},
		{"cartesian grouping", cycle + `Pair == {x} \X {1}
OK == /\ (({x} \X {1}) \X {2}) = {<<<<x,1>>,2>>}
      /\ ({x} \X ({1} \X {2})) = {<<x,<<1,2>>>>}
      /\ (Pair \X {2}) = {<<<<x,1>>,2>>}
      /\ ({x} \X {1} \X {2} \X {3}) = {<<x,1,2,3>>}`, "INVARIANT OK", 3, ""},
		{"cartesian structural membership", cycle + `OK == /\ <<x,1,2>> \in (0..1000000000) \X {1} \X {2}
      /\ {<<x,1,2>>} \subseteq (0..1000000000) \X {1} \X {2}
      /\ <<<<x,1,2>>>> \in Seq((0..1000000000) \X {1} \X {2})
      /\ IsFiniteSet((0..1000000000) \X {1} \X {2})`, "INVARIANT OK", 3, ""},
		{"cartesian choices", `VARIABLE q
Init == q \in {1,2} \X {3,4} \X {5,6}
Next == UNCHANGED q
OK == Len(q)=3 /\ q[3] > q[2] /\ q[2] > q[1]`, "INVARIANT OK", 8, ""},
		{"function overrides", cycle + `OK == /\ (2 :> x+1 @@ 1 :> x @@ 2 :> 9) = <<x,x+1>>
      /\ (<<>> @@ x :> 2)[x] = 2
      /\ ((x :> 3) @@ <<>>)[x] = 3
      /\ ([a |-> x] @@ [a |-> 5,b |-> 2]) = [a |-> x,b |-> 2]
      /\ ({x} :> 7 @@ {x} :> 4)[{x}] = 7`, "INVARIANT OK", 3, ""},
		{"sequence aliases and slices", cycle + `S == <<2,0,1,2>>
Drop(s,i) == SubSeq(s,1,i-1) \circ SubSeq(s,i+1,Len(s))
OK == /\ <<2>> \o <<0>> \circ <<1,2>> = S
      /\ <<>> \circ S \o <<>> = S
      /\ Drop(S,1) = <<0,1,2>> /\ Drop(S,4) = <<2,0,1>>
      /\ Drop(S,2) = <<2,1,2>>
      /\ SubSeq(S,x+1,x+1)[1] = S[x+1]
      /\ SubSeq(S,1,4) = S /\ SubSeq(S,9,8) = <<>>
      /\ SubSeq(<<>>,1,0) = <<>>
      /\ SubSeq([j \in 1..3 |-> j+x],2,3) = <<2+x,3+x>>`, "INVARIANT OK", 3, ""},
		{"sequence ordered selection", cycle + `Keep(s,P(_)) == SelectSeq(s,P)
Read(pair) == pair[1] = "read"
OK == /\ Keep(<<2,1,2,0>>, LAMBDA i: i /= 1) = <<2,2,0>>
      /\ SelectSeq(<<<<"read",x>>,<<"write",1>>>>,Read) = <<<<"read",x>>>>
      /\ SelectSeq(<<>>,PrintT) = <<>>
      /\ SelectSeq(<<>>,LAMBDA v: 1 \div v = 0) = <<>>
      /\ SelectSeq(<<1,2>>,LAMBDA v:FALSE) = <<>>
      /\ SelectSeq(<<x,x>>,LAMBDA v:TRUE) = <<x,x>>
      /\ SelectSeq(<<{1},{}>>,LAMBDA s: IsFiniteSet(s)) = <<{1},{}>>`, "INVARIANT OK", 3, ""},
		{"sequence captured locals", cycle + `Keep(s,P(_)) == SelectSeq(s,P)
OK == LET z == x+1 IN
      /\ \A j \in 1..3 : Keep(<<1,2,3>>,LAMBDA v: v=j) = <<j>>
      /\ Keep(<<1,2,3>>,LAMBDA v: Keep(<<z>>,LAMBDA u: u=v) /= <<>>) = <<z>>`, "INVARIANT OK", 3, ""},
		{"sequence predicate order", cycle + `OK == SelectSeq(<<x,4,x>>, LAMBDA v: PrintT(v)) = <<x,4,x>>`, "INVARIANT OK", 3, "0;4;0;1;4;1;2;4;2"},
		{"sequence action case", `VARIABLES q, y
Init == q = <<1,2>> /\ y=0
Next == CASE q /= <<>> -> /\ q' = SelectSeq(q,LAMBDA v:v /= Head(q))
                           /\ UNCHANGED y
          [] OTHER -> /\ UNCHANGED q /\ y' \in {0,1}
OK == y=0 \/ q = <<>>`, "INVARIANT OK", 4, ""},
		{"sequence action case disabled", `VARIABLE x
Init == x = 0
Next == CASE TRUE -> FALSE [] OTHER -> x'=1
OK == x = 0`, "INVARIANT OK\nCHECK_DEADLOCK FALSE", 1, ""},
		{"sequence membership", cycle + `OK == /\ <<>> \in Seq({})
      /\ <<x,x>> \in Seq(0..1000000000)
      /\ <<-1,x>> \in Seq(Int)
      /\ <<-1,x>> \notin Seq(Nat)
      /\ <<x>> \in Seq(Nat)
      /\ <<1,x,3>> \notin Seq(0..2)
      /\ <<TRUE,FALSE>> \in Seq(BOOLEAN)
      /\ <<TRUE>> \notin Seq(1..0)
      /\ <<1>> \in Seq({1,TRUE})
      /\ <<3,TRUE>> \notin Seq({1})
      /\ <<x>> \in Seq(IF x=0 THEN {0} ELSE {1,2})
      /\ [i \in 1..2 |-> x] \in Seq({x})`, "INVARIANT OK", 3, ""},
		{"sequence in nested functions", cycle + `OK == /\ <<<<<<x>>>>>> \in [1..1 -> [1..1 -> Seq(0..2)]]
      /\ <<<<<<x>>>>>> \notin [1..1 -> [1..2 -> Seq(0..2)]]
      /\ <<<<<<x>>>>>> \notin [1..1 -> [1..1 -> Seq({4})]]`, "INVARIANT OK", 3, ""},
		{"sequence in record", cycle + `Log == Seq(0..2)
OK == /\ [log |-> <<x>>, n |-> x] \in [n:0..2, log:Log]
      /\ [log |-> <<>>, n |-> x] \in [log:Log, n:Nat]
      /\ [log |-> "abc"] \in [log:Seq(STRING)]
      /\ [log |-> <<<<x>>>>] \in [log:Seq(Seq(Nat))]
      /\ [log |-> <<4>>] \notin [log:Log]`, "INVARIANT OK", 3, ""},
		{"nested sequence operands once", cycle + `OK == <<[q |-> <<TRUE>>],[q |-> <<>>]>> \in [1..2 -> [q:Seq({PrintT(x)})]]`, "INVARIANT OK", 3, "0;1;2"},
		{"nested sequence override", cycle + `Limited(S) == {<<>>}
OK == [q |-> <<x>>] \notin [q:Seq({x})]`, "CONSTANT Seq <- Limited\nINVARIANT OK", 3, ""},
		{"nested sequence fields share let domain", cycle + `OK == LET S == [a:Seq({PrintT(x)}), b:Seq({x})] IN
             /\ [a |-> <<TRUE>>, b |-> <<x>>] \in S
             /\ [a |-> <<>>, b |-> <<4>>] \notin S`, "INVARIANT OK", 3, "0;1;2"},
		{"sequence containers", cycle + `Queues == Seq(0..2)
OK == /\ {<<>>,<<x>>} \subseteq Queues
      /\ {<<>>,<<x>>} \in SUBSET Queues
      /\ {<<3>>} \notin SUBSET Queues
      /\ <<<<>>,<<x>>>> \in Seq(Queues)
      /\ [i \in {1,2} |-> <<i,x>>] \in [{1,2} -> Queues]
      /\ [i \in {1} |-> <<x>>] \notin [{1,2} -> Queues]
      /\ [i \in 1..2 |-> 1] \notin [{1,3} -> Queues]
      /\ [i \in {1,2} |-> <<3>>] \notin [{1,2} -> Queues]`, "INVARIANT OK", 3, ""},
		{"sequence of composites", cycle + `OK == /\ <<[a |-> x]>> \in Seq([a:0..2])
      /\ <<{1,2}>> \in Seq(SUBSET (1..32))
      /\ <<<<1,x>>>> \in Seq({0,1} \X {0,1,2})
      /\ <<<<1,3>>>> \notin Seq({0,1} \X {0,1,2})`, "INVARIANT OK", 3, ""},
		{"sequence strings", cycle + `OK == /\ "abc" \in Seq(STRING)
      /\ "aba" \in Seq({"a","b"})
      /\ "é" \in Seq(Seq({"é"}))
      /\ "abc" \notin Seq({"a","b"})
      /\ <<"abc","def">> \in Seq(STRING)
      /\ "" \in Seq({})`, "INVARIANT OK", 3, ""},
		{"sequence operator override", cycle + `Limited(S) == {<<>>}
OK == /\ <<x>> \notin Seq({x})
      /\ IsFiniteSet(Seq({x}))
      /\ \A q \in Seq({x}) : q = <<>>`, "CONSTANT Seq <- Limited\nINVARIANT OK", 3, ""},
		{"sequence domain override", cycle + `Limited == 0..1
OK == (<<x>> \in Seq(Nat)) <=> (x < 2)`, "CONSTANT Nat <- Limited\nINVARIANT OK", 3, ""},
		{"sequence guard", `VARIABLE q
Init == q = <<0>>
Next == /\ q \in Seq(Nat)
        /\ q' = <<1-Head(q)>>`, "", 2, ""},
		{"sequence model value", `CONSTANT c
` + cycle + `OK == /\ <<c>> \in Seq({c})
      /\ c \notin Seq(Nat)
      /\ <<c>> \notin Seq(Nat)`, "CONSTANT c = c\nINVARIANT OK", 3, ""},
		{"sequence domain evaluated once", cycle + `OK == /\ <<TRUE,TRUE>> \in Seq({PrintT(x)})
      /\ <<>> \in Seq({PrintT(x+10)})
      /\ {<<TRUE>>,<<>>} \in SUBSET Seq({PrintT(x+20)})`, "INVARIANT OK", 3, "0;10;20;1;11;21;2;12;22"},
		{"finite configuration", `CONSTANT Resources
ASSUME IsFiniteSet(Resources)
VARIABLE chosen
Init == chosen = {}
Next == \E r \in Resources : chosen' = chosen \cup {r}
OK == IsFiniteSet(chosen) /\ IsFiniteSet({s \in chosen : TRUE})`, "CONSTANT Resources = {r1,r2,r3}\nINVARIANT OK", 8, ""},
		{"finite constructors", cycle + `Huge == 1..1000000000
OK == /\ IsFiniteSet(Huge)
       /\ IsFiniteSet([a: 1..10000000, b: BOOLEAN])
       /\ IsFiniteSet((1..1000000) \X (1..1000000))
       /\ IsFiniteSet(SUBSET (1..40))
       /\ IsFiniteSet([1..20 -> BOOLEAN])
       /\ IsFiniteSet([a |-> x])
       /\ IsFiniteSet(<<x>>)
       /\ IsFiniteSet([i \in {x} |-> i])`, "INVARIANT OK", 3, ""},
		{"infinite domains", cycle + `All == Nat
OK == /\ ~IsFiniteSet(All)
      /\ ~IsFiniteSet(Int)
      /\ ~IsFiniteSet(STRING)
      /\ ~IsFiniteSet(SUBSET Nat)
      /\ ~IsFiniteSet(Seq({x}))
      /\ ~IsFiniteSet(Seq(Nat))
      /\ ~IsFiniteSet(Seq({}))
      /\ IsFiniteSet(BOOLEAN)`, "INVARIANT OK", 3, ""},
		{"finite sequence argument effects", cycle + `OK == ~IsFiniteSet(Seq({PrintT(x)}))`, "INVARIANT OK", 3, "0;1;2"},
		{"finite demand", cycle + `OK == /\ (TRUE \/ IsFiniteSet(1))
      /\ IsFiniteSet(IF x=0 THEN {PrintT(x)} ELSE {x})`, "INVARIANT OK", 3, "0"},
		{"union membership and duplicates", cycle + `OK == /\ x \in {} \union {0,1} \union {1,2}
      /\ {x} \union {1,x} = {1} \cup {x}
      /\ PrintT({x} \union {1} \union {})`, "INVARIANT OK", 3, "{0, 1};{1};{1, 2}"},
		{"mixed union spellings", `VARIABLE x
Init == x \in {1} \cup {1,2} \union {3}
Next == UNCHANGED x
OK == x \in {} \union {1,2} \cup {3}`, "INVARIANT OK", 3, ""},
		{"large structural membership", cycle + `Log == (1..100 \in SUBSET (1..100)) /\ ([i \in 1..50 |-> x] \in [1..50 -> 0..2])`, "INVARIANT Log", 3, ""},
		{"sharing", cycle + `Use(p) == p /\ p
Ignore(p) == TRUE
F(i) == PrintT(i)
Log == Use(PrintT(x)) /\ Ignore(PrintT(9)) /\ F(x+10) /\ F(x+10) /\ (LET Y == PrintT(x+20) IN Y /\ Y)`, "INVARIANT Log", 3, "0;10;10;20;1;11;11;21;2;12;12;22"},
		{"demand order", cycle + `Use(a,b) == b /\ a
Log == IF TRUE THEN Use(PrintT(x),PrintT(x+10)) ELSE PrintT(100)`, "INVARIANT Log", 3, "10;0;11;1;12;2"},
		{"recursive operator", cycle + `RECURSIVE Sum(_)
Sum(i) == IF i=0 THEN 0 ELSE i+Sum(i-1)
Log == PrintT(Sum(x+1))`, "INVARIANT Log", 3, "1;3;6"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := check(t, project(t, tc.src, tc.cfg), 0)
			if got.Count != tc.count || strings.Join(got.Values, ";") != tc.values || len(got.Pending) != 0 {
				t.Fatal(got)
			}
		})
	}
	t.Run("view replays hidden values after crossing row blocks", func(t *testing.T) {
		const src = `VARIABLES x, hidden
Init == x=0 /\ hidden= <<0>>
Next == IF x=0
        THEN \E i \in 1..8200 : x'=i /\ hidden'= <<i>>
        ELSE x'=0 /\ hidden'= <<x+1>>
V == <<x>>
Safe == [][hidden'[1] # 8201]_<<x,hidden>>`
		c := project(t, src, "VIEW V\nPROPERTY Safe")
		got := check(t, c, 1, "--max-states", "8201")
		if got.Kind != "action" || got.Property != "Safe" || got.Trace == nil || len(got.Trace.States) != 3 {
			t.Fatal(got)
		}
		for i, want := range [][2]string{{"0", "<<0>>"}, {"8200", "<<8200>>"}, {"0", "<<8201>>"}} {
			row := got.Trace.States[i]
			if row["x"] != want[0] || row["hidden"] != want[1] {
				t.Fatal(i, row)
			}
		}
	})
	t.Run("view preserves concrete trace and checks duplicate edges", func(t *testing.T) {
		c := project(t, `VARIABLES x,y
Init == x=0 /\ y=0
Next == x'=1-x /\ y'=y+1
V == x
Safe == [][y' < 2]_<<x,y>>`, "VIEW V\nPROPERTY Safe")
		got := check(t, c, 1)
		if got.Property != "Safe" || got.Kind != "action" || got.Trace == nil || len(got.Trace.States) != 3 {
			t.Fatal(got)
		}
		for j, row := range got.Trace.States {
			if row["x"] != strconv.Itoa(j%2) || row["y"] != strconv.Itoa(j) {
				t.Fatal(row)
			}
		}
	})
	t.Run("standard imports keep demanded operators explicit", func(t *testing.T) {
		c := project(t, "", "INVARIANT OK")
		for _, tc := range []struct {
			expr string
			exit int
		}{{"TRUE", 0}, {`SetToBag({})=EmptyBag /\ DOMAIN EmptyBag={}`, 0},
			{`SetToBag({x,x,x+1})=[i \in x..x+1 |-> 1]`, 0},
			{`SetToBag({[msg |-> x]})[[msg |-> x]]=1`, 0},
			{"BagToSet(SetToBag({x}))={x}", 2}, {"RandomSubset(1,{x})={x}", 2}} {
			c.write("Probe.tla", "---- MODULE Probe ----\nEXTENDS Integers, Bags, Randomization\n"+cycle+"F(a) == a\nUnused == BagOfAll(F,SetToBag({x})) (-) SetToBag({x})\nOK == "+tc.expr+"\n====\n")
			out, _ := run(t, c, tc.exit, "--json")
			var got observation
			if json.Unmarshal([]byte(out), &got) != nil || tc.exit == 0 && got.Count != 3 || tc.exit == 2 && (got.Kind != "unsupported" || got.Exhaustive || !slices.Contains(got.Pending, "OK")) {
				t.Fatal(out)
			}
		}
	})
	t.Run("initial conjuncts", func(t *testing.T) {
		const src = `VARIABLES x,y
Start == x \in 0..2
Next == UNCHANGED <<x,y>>
Base == Start /\ [][Next]_<<x,y>>
Spec == PrintT(7) /\ Base /\ y = x+1 /\ x # 1 /\ PrintT(y)
Impossible == Spec /\ x = 1
OK == y=x+1 /\ x#1
Bad == y<3`
		c := project(t, src, "")
		c.write("Probe.cfg", "SPECIFICATION Spec\nINVARIANT OK\n")
		got := check(t, c, 0)
		if got.Count != 2 || !slices.Equal(got.Values, []string{"7", "1", "3"}) || !slices.Contains(got.Completed, "OK") {
			t.Fatal(got)
		}
		c.write("Probe.cfg", "SPECIFICATION Impossible\n")
		if got := check(t, c, 0); got.Count != 0 {
			t.Fatal(got)
		}
		c.write("Probe.cfg", "SPECIFICATION Spec\nINVARIANT Bad\n")
		bad := check(t, c, 1)
		if bad.Property != "Bad" || bad.Trace == nil || len(bad.Trace.States) != 1 || bad.Trace.States[0]["y"] != "3" || bad.Trace.Steps[0].Action != "Start" {
			t.Fatal(bad)
		}
	})
	t.Run("assert stops a branch", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=0
Next == (Assert(x=0, <<"bad",x>>) /\ x'=1) \/ UNCHANGED x`, "")
		got := check(t, c, 3)
		if got.Kind != "evaluation" || got.Line != 5 || !strings.Contains(got.Message, `Assert failed: <<"bad", 1>>`) {
			t.Fatal(got)
		}
	})
	t.Run("action argument trace", func(t *testing.T) {
		c := project(t, `VARIABLES x,y
Init == x=0 /\ y=1
Keep(A) == A /\ UNCHANGED y
Wrap(A) == x=0 /\ A
Next == Wrap(Keep(x' \in 1..2)) \/ UNCHANGED <<x,y>>
Bad == x#2`, "INVARIANT Bad")
		got := check(t, c, 1)
		if got.Property != "Bad" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != "2" || got.Trace.States[1]["y"] != "1" {
			t.Fatal(got)
		}
	})
	t.Run("enabled errors", func(t *testing.T) {
		for _, tc := range []struct {
			name, expr, why string
			code            int
		}{
			{"unbound read", `ENABLED (x'>x)`, "ENABLED assignment", 2},
			{"infinite search", `ENABLED (x' \in Nat)`, "ENABLED assignment", 2},
			{"first branch fails", `ENABLED (x'=1 \div 0 \/ x'=x)`, "positive divisor", 3},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := check(t, project(t, cycle+"OK == "+tc.expr, "INVARIANT OK"), tc.code)
				if !strings.Contains(got.Message, tc.why) || got.Trace != nil || got.Line == 0 {
					t.Fatal(got)
				}
			})
		}
	})
	t.Run("lambda errors", func(t *testing.T) {
		for _, tc := range []struct{ name, body, message string }{
			{"wrong set arity", `OK == Use(\intersect,x)=x`, "expected operator of arity 1"},
			{"undeclared infix", `OK == x \prec 2`, "unknown operator"},
			{"wrong filter arity", `OK == SelectSeq(<<x>>,LAMBDA a,b:a=b) = <<x>>`, "expected operator of arity 1"},
			{"wrong comparator arity", `OK == SortSeq(<<x>>,LAMBDA a:TRUE) = <<x>>`, "expected operator of arity 2"},
			{"missing argument", `OK == Use(LAMBDA a,b:a,x)=x`, "expected operator of arity 1"},
			{"not an operator", `OK == Use(x,x)=x`, "expected operator of arity 1"},
			{"unbound name", `OK == Use(LAMBDA a:unknown,x)=x`, "unknown operator unknown"},
			{"duplicate name", `Use2(Q(_,_))==Q(1,2)
OK == Use2(LAMBDA a,a:a)=1`, "conflicting declaration"},
			{"value position", `OK == (LAMBDA a:a)=x`, "operator argument position"},
			{"tuple parameter", `OK == Use(LAMBDA <<a,b>>:a,x)=x`, "expected identifier"},
			{"bounded parameter", `OK == Use(LAMBDA a \in Nat:a,x)=x`, "expected :"},
			{"double prime", `OK == [][Use(LAMBDA a:a'=x',x')]_x`, "exceeds its allowed level"},
			{"forwarded double prime", `Forward(Q(_),b)==Use(Q,b)
OK == [][Forward(LAMBDA a:a'=x',x')]_x`, "exceeds its allowed level"},
			{"primed input", `Post(Q(_))==Q(x')
OK == [][Post(LAMBDA a:a'=x')]_x`, "exceeds its allowed level"},
			{"body error", `OK == Use(LAMBDA v: v \div 0,x)=x`, "positive divisor"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cfg := "INVARIANT OK"
				if strings.Contains(tc.body, "[][") {
					cfg = "PROPERTY OK"
				}
				out, _ := run(t, project(t, cycle+"Use(P(_),a)==P(a)\n"+tc.body, cfg), 3, "--json")
				var got observation
				if json.Unmarshal([]byte(out), &got) != nil || got.Exhaustive || got.Line < 7 || !strings.Contains(got.Message, tc.message) {
					t.Fatalf("%.512s", out)
				}
			})
		}
	})
	t.Run("multiple top-level modules in one source file", func(t *testing.T) {
		c := project(t, "", "INVARIANT OK")
		c.write("Probe.tla", `---- MODULE Probe ----
EXTENDS Middle, Common
VARIABLE x
Init == x=Start
Next == x'=Step(x)
OK == x \in 0..2
====
---- MODULE Middle ----
EXTENDS Common
Step(v) == (v+1)%3
====
---- MODULE Common ----
EXTENDS Naturals
Start == 0
====
trailing " prose`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("unnamed instance retains inner substitutions and standard operators", func(t *testing.T) {
		c := project(t, "", "")
		c.write("Probe.tla", `---- MODULE Probe ----
INSTANCE Middle WITH SeqValue <- <<7,8>>
ASSUME Len(FromBase) = 2 /\ FromBase[2] = 8
====`)
		c.write("Middle.tla", `---- MODULE Middle ----
CONSTANT SeqValue
INSTANCE Base WITH Input <- SeqValue
====`)
		c.write("Base.tla", `---- MODULE Base ----
EXTENDS Sequences
CONSTANT Input
FromBase == Input
====`)
		c.write("Probe.cfg", "")
		check(t, c, 0)
	})
	t.Run("repeated local instance via extends", func(t *testing.T) {
		c := project(t, cycle+`LOCAL INSTANCE Wrapper
LOCAL INSTANCE Shared
OK == Identity(x)=x`, "INVARIANT OK")
		c.write("Wrapper.tla", "---- MODULE Wrapper ----\nEXTENDS Shared\n====")
		c.write("Shared.tla", "---- MODULE Shared ----\nIdentity(a) == a\n====")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	for _, tc := range []struct{ name, src, inner string }{
		{"different modules", "LOCAL INSTANCE First\nLOCAL INSTANCE Second", "F == 1"},
		{"different substitutions", "LOCAL INSTANCE First WITH k <- 1\nLOCAL INSTANCE First WITH k <- 2", "CONSTANT k\nF == k"},
	} {
		t.Run("conflicting imports "+tc.name, func(t *testing.T) {
			c := project(t, cycle+tc.src, "")
			c.write("First.tla", "---- MODULE First ----\n"+tc.inner+"\n====")
			c.write("Second.tla", "---- MODULE Second ----\nF == 2\n====")
			out, _ := run(t, c, 3, "--json")
			var got observation
			if json.Unmarshal([]byte(out), &got) != nil || !strings.Contains(got.Message, "conflicting declaration of F") {
				t.Fatal(out)
			}
		})
	}
	for _, tc := range []struct{ name, cfg, want string }{
		{"root override", "F <- Replacement\nPlain <- Alt", "1"},
		{"module override", "F <- [Inner]Replacement\nPlain <- [Inner]Alt", "2"},
	} {
		t.Run(tc.name+" through instance", func(t *testing.T) {
			c := stage(t, binary)
			c.write("Inner.tla", `---- MODULE Inner ----
VARIABLE x
F(a) == a
Other(a) == F(a)
Plain == 1
====`)
			c.write("Probe.tla", `---- MODULE Probe ----
EXTENDS Inner
Init == x=0
Next == UNCHANGED x
R == INSTANCE Inner
Replacement(a) == 2
Alt == 2
OK == LET L == INSTANCE Inner IN
      /\ F(1)=2 /\ Plain=2 /\ R!Other(1)=2
      /\ R!Plain=`+tc.want+` /\ L!F(1)=`+tc.want+`
====`)
			c.write("Probe.cfg", "INIT Init\nNEXT Next\nINVARIANT OK\nCONSTANT "+tc.cfg+"\n")
			if got := check(t, c, 0); got.Count != 1 {
				t.Fatal(got)
			}
		})
	}
	t.Run("override calls original operator", func(t *testing.T) {
		c := stage(t, binary)
		c.write("Inner.tla", "---- MODULE Inner ----\nVARIABLE x\nF(a) == a=x\n====")
		c.write("Probe.tla", `---- MODULE Probe ----
EXTENDS Inner
Init == x=0
Next == x'=1
Replacement(a) == LET R == INSTANCE Inner IN R!F(a) \/ a=2
OK == F(2) /\ F(0)
====`)
		c.write("Probe.cfg", "INIT Init\nNEXT Next\nINVARIANT OK\nCONSTANT F <- Replacement\n")
		if got := check(t, c, 1); got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != "1" {
			t.Fatal(got)
		}
	})
	t.Run("instance parameter scope", func(t *testing.T) {
		c := project(t, cycle+`P(c) == INSTANCE Inner
Q(k) == INSTANCE Inner WITH c <- k+1
OK == /\ P(x)!F = x /\ Q(x)!F = x+1
      /\ \A i \in 0..2 : P(i)!Add(x)=i+x /\ Q(i)!Add(x)=i+x+1
      /\ P(4)!F=4 /\ P(5)!F=5`, "INVARIANT OK")
		c.write("Inner.tla", `---- MODULE Inner ----
EXTENDS Naturals
CONSTANT c
ASSUME c=1
F == c
Add(a) == c+a
====`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("instance state violation", func(t *testing.T) {
		c := project(t, cycle+`P(c) == INSTANCE Inner
OK == P(x)!Zero`, "INVARIANT OK")
		c.write("Inner.tla", `---- MODULE Inner ----
CONSTANT c
Zero == c=0
====`)
		if got := check(t, c, 1); got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != "1" {
			t.Fatal(got)
		}
	})
	t.Run("instance parameter theorem", func(t *testing.T) {
		c := project(t, `P(c) == INSTANCE Inner
ASSUME \A f \in [{1,2} -> SUBSET {1,2}] : P(f)!NoEdges`, "")
		c.write("Probe.cfg", "\n")
		c.write("Inner.tla", `---- MODULE Inner ----
CONSTANT c
THEOREM NoEdges == c[1]={} OBVIOUS
====`)
		if got := check(t, c, 3); got.Kind != "assumption" {
			t.Fatal(got)
		}
	})
	t.Run("instance operator formal", func(t *testing.T) {
		c := project(t, cycle+`P(Op(_)) == INSTANCE Inner
OK == P(LAMBDA a: a+x)!Apply(1)=1+x`, "INVARIANT OK")
		c.write("Inner.tla", `---- MODULE Inner ----
CONSTANT Op(_)
Apply(a) == Op(a)
====`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	for _, expr := range []string{
		`<<>> \notin {1} \X {2} \X {1 \div 0}`,
		`<<1,2,3>> \notin {2} \X {2} \X {1 \div 0}`,
		`{} \subseteq {1} \X {2} \X {1 \div 0}`,
		`<<1,2,3>> \notin {1} \X {2} \X {"x"}`,
		`1 \notin {1} \X {2}`,
		`[a |-> 1] \notin {1} \X {2} \X {3}`,
	} {
		t.Run("cartesian error "+expr, func(t *testing.T) {
			got := check(t, project(t, cycle+"OK == "+expr, "INVARIANT OK"), 3)
			if got.Kind != "evaluation" || got.Line != 6 {
				t.Fatal(got)
			}
		})
	}
	t.Run("random graph constants", func(t *testing.T) {
		c := project(t, `Nodes == {1,2,3}
Draw(i) ==
    LET RECURSIVE Fill(_,_)
        Fill(f,d) == IF d={} THEN f
                     ELSE LET n == CHOOSE j \in d : TRUE
                              s == RandomElement(SUBSET Nodes)
                          IN Fill(f @@ (n :> s),d \ {n})
    IN Fill(<<>>,Nodes)
Graphs == {Draw(i) : i \in 1..5}
ASSUME Graphs /= {} /\ Graphs \subseteq [Nodes -> SUBSET Nodes]`, "")
		c.write("Probe.cfg", "\n")
		if got := check(t, c, 0); got.Count != 0 || !strings.Contains(got.Message, "sampled inputs") {
			t.Fatal(got)
		}
		if out, _ := run(t, c, 0); !strings.Contains(out, "sampled inputs") {
			t.Fatal(out)
		}
	})
	t.Run("random stateful incomplete", func(t *testing.T) {
		c := project(t, cycle+`OK == RandomElement({x})=x`, "INVARIANT OK")
		if got := check(t, c, 2); got.Cause != "unsupported:RandomElement in stateful model" || len(got.Pending) == 0 {
			t.Fatal(got)
		}
	})
	t.Run("random unreachable", func(t *testing.T) {
		c := project(t, `ASSUME TRUE \/ RandomElement({})=1`, "")
		c.write("Probe.cfg", "\n")
		if got := check(t, c, 0); got.Message != "" {
			t.Fatal(got)
		}
	})
	t.Run("lambda instance substitution", func(t *testing.T) {
		c := project(t, cycle+`A == INSTANCE Inner WITH Op <- LAMBDA n: n+1
B == INSTANCE Inner WITH Op <- LAMBDA n: n+2
OK == A!Apply(x)=x+1 /\ B!Apply(x)=x+2`, "INVARIANT OK")
		c.write("Inner.tla", `---- MODULE Inner ----
CONSTANT Op(_)
Apply(k)==Op(k)
====`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("lambda violations", func(t *testing.T) {
		for _, tc := range []struct {
			cfg, formula, kind string
			states             int
		}{
			{"INVARIANT OK", `Use(LAMBDA v:v<2)`, "invariant", 3},
			{"PROPERTY OK", `[][Use(LAMBDA v:v'=v)]_x`, "action", 2},
			{"PROPERTY OK", `[]<>Use(LAMBDA v:v=2)`, "temporal", 0},
		} {
			t.Run(tc.kind, func(t *testing.T) {
				got := check(t, project(t, cycle+"Use(P(_))==P(x)\nOK == "+tc.formula, tc.cfg), 1)
				if got.Kind != tc.kind || got.Property != "OK" || got.Trace == nil || (tc.states > 0 && len(got.Trace.States) != tc.states) || (tc.states == 0 && got.Trace.Loop == 0) {
					t.Fatal(got)
				}
			})
		}
	})
	t.Run("lazy lookup errors", func(t *testing.T) {
		for _, tc := range []struct{ name, src, message string }{
			{"partial constant miss", `F == [n \in {0,1} |-> 6 \div n]
OK == F[1]=6 /\ F[2]=1`, "outside function domain"},
			{"partial constant failure", `F == [n \in {0,1} |-> 6 \div n]
OK == F[1]=6 /\ F[0]=1`, "positive divisor"},
			{"requested division", `F[n \in 0..2] == 6 \div n
OK == F[0]=0`, "positive divisor"},
			{"whole value", `F[n \in 0..2] == 6 \div n
OK == DOMAIN F=0..2`, "positive divisor"},
			{"invalid key", `F[n \in Nat] == 1 \div 0
OK == F[-1]=0`, "outside function domain"},
			{"invalid cached key", `F[n \in 0..1] == Print(n,n)
OK == F[2]=2`, "outside function domain"},
			{"key before body", `OK == [n \in 0..3 |-> 0^0][1 \div 0]=1`, "positive divisor"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := check(t, project(t, cycle+tc.src, "INVARIANT OK"), 3)
				if got.Kind != "evaluation" || !strings.Contains(got.Message, tc.message) || got.Line == 0 {
					t.Fatal(got)
				}
			})
		}
	})
	t.Run("lazy violation trace", func(t *testing.T) {
		got := check(t, project(t, cycle+`F[n \in Nat] == x+n
OK == F[1]<3`, "INVARIANT OK"), 1)
		if got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 3 || got.Trace.States[2]["x"] != "2" {
			t.Fatal(got)
		}
	})
	t.Run("recursive errors", func(t *testing.T) {
		for _, tc := range []struct {
			name, src, why string
			code           int
		}{
			{"initial key", `F[n \in Nat] == IF n=0 THEN 0 ELSE F[n-1]
OK == F[-1]=0`, "outside function domain", 3},
			{"inner key", `F[n \in 1..2] == F[n-1]
OK == F[2]=0`, "outside function domain", 3},
			{"wrong arity", `F[n \in Nat] == F[n]
OK == F[1,1]=0`, "requires 1", 3},
			{"sibling bound", `F[i \in 0..2, j \in 0..i] == IF i=0 THEN j ELSE F[i-1,0]
OK == F[x,0]=0`, "unknown operator i", 3},
			{"infinite value", `F[n \in Nat] == IF n=0 THEN 0 ELSE F[n-1]
OK == DOMAIN F = {}`, "Nat", 2},
			{"recursive memo depth", `F[n \in Nat] == IF n=0 THEN 0 ELSE IF n=256 THEN F[0]+F[255] ELSE F[n-1]
OK == F[256]=0`, "recursion depth", 2},
			{"recursive memo domain", `F[n \in Nat] == IF n=0 THEN 0 ELSE F[0]+F[-1]
OK == F[1]=0`, "outside function domain", 3},
			{"recursive memo later failure", `F[n \in Nat] == IF n=0 THEN 0 ELSE F[0]+F[0]+(1 \div x)
OK == F[1]=0`, "positive divisor", 3},
			{"runaway recursion", `F[n \in Nat] == F[n]
OK == F[x]=0`, "recursion depth", 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out, _ := run(t, project(t, cycle+tc.src, "INVARIANT OK"), tc.code, "--json")
				var got observation
				if json.Unmarshal([]byte(out), &got) != nil || got.Exhaustive || got.Line == 0 || !strings.Contains(got.Message, tc.why) {
					t.Fatalf("%.512s", out)
				}
			})
		}
	})
	t.Run("integer range through instance", func(t *testing.T) {
		c := project(t, cycle+`CONSTANT Null
Buffer == INSTANCE Ring WITH Values <- Int, Missing <- Null
OK == Buffer!Fits(<<x,Null>>)`, "CONSTANT Null = Null\nINVARIANT OK")
		c.write("Ring.tla", `---- MODULE Ring ----
EXTENDS Naturals
CONSTANTS Values, Missing
ASSUME Missing \notin Values
Fits(q) == q \in [1..2 -> Values \union {Missing}]
====`)
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("invalid symbolic domains and enumeration", func(t *testing.T) {
		for _, tc := range []struct {
			name, expr, why string
			code            int
		}{
			{"invalid element", `<<TRUE>> \notin [1..1 -> Nat]`, "expected integer", 3},
			{"numeric keys in record", `<<1>> \notin [item: Nat]`, "expected record", 3},
			{"local type enumeration", `LET T == [1..1 -> Int] IN Cardinality(T) = 0`, "unsupported:symbolic domain enumeration", 2},
			{"invalid key", `<<1>> \notin [{"key"} -> Int]`, "incompatible function domain keys", 3},
			{"scalar instead of function", `1 \notin [{} -> Nat]`, "invalid collection operand", 3},
			{"invalid direct membership", `TRUE \notin Int`, "expected integer", 3},
			{"finite operand required for empty function", `<<>> \in [{} -> Nat \union {1 \div 0}]`, "positive divisor", 3},
			{"cannot enumerate keys", `<<>> \notin [Nat -> Int]`, "unsupported:Nat", 2},
			{"cannot construct function space", `Cardinality([1..2 -> Nat]) = 0`, "unsupported:Nat", 2},
			{"cannot enumerate filtered set", `Cardinality({n \in Nat : n > 0}) > 0`, "unsupported:Nat enumeration", 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := project(t, cycle+"OK == "+tc.expr, "INVARIANT OK")
				out, _ := run(t, c, tc.code, "--json")
				var got observation
				if json.Unmarshal([]byte(out), &got) != nil || got.Exhaustive || !strings.Contains(got.Message, tc.why) {
					t.Fatal(out)
				}
			})
		}
	})
	t.Run("runtime configuration", func(t *testing.T) {
		const src = cycle + `Config == TLCGet("config")
ASSUME /\ Config.mode = "bfs" /\ TLCGet("config").worker = 1
       /\ Config["worker"] = 1 /\ Config.deadlock
OK == x < 2
Show == [mode |-> Config.mode, checked |-> Config.deadlock]`
		c := project(t, src, "INVARIANT OK\nALIAS Show")
		got := check(t, c, 1)
		if got.Property != "OK" || got.Trace == nil || len(got.Trace.Aliases) != 3 || got.Trace.Aliases[2]["checked"] != "TRUE" || got.Trace.Aliases[0]["mode"] != `"bfs"` {
			t.Fatal(got)
		}
		out, _ := run(t, c, 3, "--json", "--no-deadlock")
		if !strings.Contains(out, `"kind":"assumption"`) {
			t.Fatal(out)
		}
	})
	t.Run("runtime deadlock override", func(t *testing.T) {
		const src = cycle + `OK == ~TLCGet("config").deadlock`
		c := project(t, src, "INVARIANT OK")
		out, _ := run(t, c, 0, "--json", "--no-deadlock")
		if !strings.Contains(out, `"count":3`) || strings.Contains(out, `"deadlock"`) {
			t.Fatal(out)
		}
		got := check(t, project(t, src, "CHECK_DEADLOCK FALSE\nINVARIANT OK"), 0)
		if got.Count != 3 || !slices.Equal(got.Completed, []string{"OK"}) {
			t.Fatal(got)
		}
	})
	t.Run("setup registers", func(t *testing.T) {
		c := project(t, cycle+`Read == TLCGet(0)
ASSUME TLCSet(0, [a |-> <<2,3>>]) /\ TLCSet(3, 999)
ASSUME Read.a[1]=2 /\ TLCGet(3)=999
ASSUME TLCSet(0, 0) /\ Read = 0 /\ TLCGet(3)=999
ASSUME (FALSE /\ TLCSet(0, 8)) \/ Read = 0
OK == x<3`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 || len(got.Values) > 0 {
			t.Fatal(got)
		}
	})
	for _, tc := range []struct {
		name, body, reason string
		exit               int
	}{
		{"unknown configuration field", `ASSUME TLCGet("config").install = ""`, "TLCGet config field install", 2},
		{"whole configuration", `ASSUME DOMAIN TLCGet("config") = {}`, "TLCGet", 2},
		{"unknown runtime query", `ASSUME TLCGet("level")=0`, "TLCGet", 2},
		{"runtime control", `ASSUME TLCSet("exit", TRUE)`, "TLCSet", 2},
		{"uninitialized register", `ASSUME TLCGet(4)=0`, "undefined TLCGet register", 3},
		{"negative register", `ASSUME TLCSet(-1,0)`, "nonnegative register", 3},
		{"invalid worker assumption", `ASSUME TLCGet("config").worker = 2`, "false assumption", 3},
		{"search write", `Unsafe == TLCSet(0,x)`, "TLCSet", 2},
		{"search read", `Unsafe == TLCGet(2)=1`, "TLCGet", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := "INVARIANT OK"
			if strings.HasPrefix(tc.body, "Unsafe") {
				cfg = "INVARIANT Unsafe"
			}
			out, _ := run(t, project(t, cycle+"OK == TRUE\n"+tc.body, cfg), tc.exit, "--json")
			var got observation
			if json.Unmarshal([]byte(out), &got) != nil || got.Exhaustive || got.Trace != nil || !strings.Contains(got.Message, tc.reason) || tc.exit == 2 && (got.Outcome != "incomplete" || len(got.Pending) == 0) {
				t.Fatal(out)
			}
		})
	}
	t.Run("symmetry", func(t *testing.T) {
		const model = `CONSTANTS A, B
VARIABLES x,y
Init == x \in A /\ y \in B
Next == x' \in A /\ y' \in B
OK == x \in A /\ y \in B
Live == <>OK
Respond == OK ~> OK
Bad == []<>(x = y)
Conditional(S) == IF Cardinality(S)>1 THEN Permutations(S) ELSE {}
Pick(S,T) == IF Cardinality(S)>Cardinality(T) THEN Conditional(S) ELSE Conditional(T)
Both == Permutations(A) \union Permutations(B)
`
		const cfg = "CONSTANTS A = {a,b,c} B = {d,e}\nSYMMETRY Sym\nINVARIANT OK\n"
		for _, tc := range []struct {
			name, expression, extra string
			count                   int
		}{
			{"conditional union", `Conditional(A) \cup Conditional(B) \cup Conditional({}) \cup Conditional({1})`, "", 1},
			{"empty branch", "Conditional({1})", "", 6},
			{"nested helper", "Pick(B,A)", "", 2},
			{"false selects second group", "IF A={} THEN Permutations(A) ELSE Permutations(B)", "", 3},
			{"unselected invalid domain", `IF TRUE THEN Permutations(A) ELSE Permutations({1 \div 0})`, "", 2},
			{"back edge between orbits", "Conditional(A)", "PROPERTY Live", 6},
			{"single group", "Permutations(A)", "", 2},
			{"two independent groups", `Permutations(A) \cup Permutations(B)`, "", 1},
			{"alias and union", "Both", "", 1},
			{"empty", "Permutations({})", "", 6},
			{"singleton", "Permutations({CHOOSE a \\in A : TRUE})", "", 6},
			{"all images satisfy target", "Both", "PROPERTY Live", 1},
			{"full temporal graph", "Both", "PROPERTY Respond", 6},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := project(t, model+"Sym == "+tc.expression, cfg+tc.extra)
				if got := check(t, c, 0, "--max-states", strconv.Itoa(tc.count)); got.Count != tc.count || !slices.Contains(got.Completed, "OK") {
					t.Fatal(got)
				}
			})
		}
		t.Run("temporal orbit limit", func(t *testing.T) {
			c := project(t, model+"Sym == Permutations(A)", cfg+"PROPERTY Live")
			if got := check(t, c, 2, "--max-states", "1"); got.Cause != "state-limit" || got.Exhaustive || len(got.Completed) != 0 {
				t.Fatal(got)
			}
		})
		t.Run("temporal violation", func(t *testing.T) {
			c := project(t, model+"Sym == Both", cfg+"PROPERTY Bad")
			if got := check(t, c, 1); got.Property != "Bad" || got.Trace == nil {
				t.Fatal(got)
			}
		})
		t.Run("limit counts orbits", func(t *testing.T) {
			c := project(t, model+"Sym == Permutations(A)", cfg)
			if got := check(t, c, 2, "--max-states", "1"); got.Cause != "state-limit" {
				t.Fatal(got)
			}
		})
		t.Run("symmetric subset and total function", func(t *testing.T) {
			const src = `CONSTANT A
VARIABLES pending, done
Init == pending = A /\ done = [i \in A |-> 0]
Next == IF pending = {} THEN UNCHANGED <<pending, done>>
        ELSE \E i \in pending:
             /\ pending' = pending \ {i}
             /\ done' = [done EXCEPT ![i] = 1]
Consistent == \A i \in A: done[i] = (IF i \in pending THEN 0 ELSE 1)
Early == Cardinality(pending) # 1
Sym == Permutations(A)`
			const config = "CONSTANT A = {a,b,c}\nSYMMETRY Sym\nINVARIANT Consistent\n"
			c := project(t, src, config)
			if got := check(t, c, 0, "--max-states", "4"); got.Count != 4 || !slices.Contains(got.Completed, "Consistent") {
				t.Fatal(got)
			}
			if got := check(t, c, 2, "--max-states", "3"); got.Cause != "state-limit" || len(got.Completed) != 0 {
				t.Fatal(got)
			}
			// The reduced keys put pending IDs first. The trace must
			// still remove a, then b, and update those same IDs.
			got := check(t, project(t, src, config+"INVARIANT Early"), 1)
			if got.Property != "Early" || got.Trace == nil || len(got.Trace.States) != 3 {
				t.Fatal(got)
			}
			for i, want := range []struct{ pending, done string }{
				{"{a, b, c}", "(a :> 0 @@ b :> 0 @@ c :> 0)"},
				{"{b, c}", "(a :> 1 @@ b :> 0 @@ c :> 0)"},
				{"{c}", "(a :> 1 @@ b :> 1 @@ c :> 0)"},
			} {
				v := got.Trace.States[i]
				if v["pending"] != want.pending || v["done"] != want.done {
					t.Fatal(got.Trace)
				}
			}
		})
		t.Run("concrete parent path", func(t *testing.T) {
			// The second state's most frequent atom is the other client.
			// Returning a canonical row here would change the owner mid-trace.
			c := project(t, `CONSTANT A
VARIABLES owner, copies, phase
Init == owner \in A /\ copies = <<>> /\ phase = 0
Next == /\ phase' = phase + 1
        /\ UNCHANGED owner
        /\ \E other \in A \ {owner} : copies' = <<other, other>>
OK == phase < 50
Sym == Permutations(A)`, "CONSTANT A = {a,b}\nSYMMETRY Sym\nINVARIANT OK")
			got := check(t, c, 1)
			if got.Outcome != "violation" || got.Kind != "invariant" || got.Property != "OK" ||
				got.Trace == nil || len(got.Trace.States) != 51 || len(got.Trace.Steps) != 51 {
				t.Fatal(got)
			}
			for i, v := range got.Trace.States {
				action, copies := "Next", "<<b, b>>"
				if i == 0 {
					action, copies = "Init", "<<>>"
				}
				if v["owner"] != "a" || v["phase"] != strconv.Itoa(i) || v["copies"] != copies || got.Trace.Steps[i].Action != action {
					t.Fatal(got.Trace)
				}
			}
			limited := check(t, c, 2, "--max-states", "49")
			if limited.Outcome != "incomplete" || limited.Cause != "state-limit" || limited.Trace != nil ||
				len(limited.Completed) != 0 || !slices.Equal(limited.Pending, []string{"OK", "deadlock"}) {
				t.Fatal(limited)
			}
		})
		t.Run("action on symmetric destination", func(t *testing.T) {
			c := project(t, model+`Sym == Both
Stable == [][x' = x]_<<x,y>>`, cfg+"PROPERTY Stable")
			got := check(t, c, 1)
			if got.Kind != "action" || got.Property != "Stable" || got.Trace.States[0]["x"] == got.Trace.States[1]["x"] {
				t.Fatal(got)
			}
		})
		for _, tc := range []struct {
			name, expr, extra, diagnostic string
			exit                          int
		}{
			{"conditional overlap", `Conditional(A) \cup Conditional(A)`, "", "overlapping symmetry sets", 2},
			{"conditional effect", "IF PrintT(1) THEN Permutations(A) ELSE {}", "", "symmetry domain", 2},
			{"conditional invalid values", "Conditional({1,2})", "", "model values", 3},
			{"stateful selector", "IF x=y THEN Permutations(A) ELSE {}", "", "must be constant", 3},
			{"conditional unsupported", "IF TRUE THEN A ELSE {}", "", "symmetry expression", 2},
			{"non-model values", "Permutations({1,2})", "", "model values", 3},
			{"state-dependent", "Permutations({x})", "", "must be constant", 3},
			{"duplicate", "Both", "SYMMETRY Both", "duplicate SYMMETRY", 3},
			{"overlap", `Permutations(A) \cup Permutations(A \cup B)`, "", "overlapping symmetry sets", 2},
			{"permutation budget", "Permutations(Huge)", "CONSTANT Huge = {a,b,c,d,e,f,g,h}", "symmetry permutation limit", 2},
			{"unsupported generator", `{[i \in A |-> i]}`, "", "symmetry expression", 2},
			{"effectful domain", "Permutations(Print(A,A))", "", "symmetry domain", 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := model
				if strings.Contains(tc.expr, "Huge") {
					src += "CONSTANT Huge\n"
				}
				c := project(t, src+"Sym == "+tc.expr, cfg+tc.extra)
				out, _ := run(t, c, tc.exit, "--json")
				var got observation
				if json.Unmarshal([]byte(out), &got) != nil || !strings.Contains(got.Message, tc.diagnostic) || got.Exhaustive || len(got.Values) != 0 {
					t.Fatal(out)
				}
			})
		}
	})
	t.Run("selector conjunction and theorem statement", func(t *testing.T) {
		c := project(t, cycle+`THEOREM T == {1} \intersect {2} = {}
ASSUME T!:
Conditions == /\ FALSE
              /\ x < 3
OK == Conditions!2`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 3 {
			t.Fatal(got)
		}
	})
	t.Run("constant checks without behavior", func(t *testing.T) {
		c := project(t, `CONSTANT C
ASSUME Print(PrintT(1), PrintT(2))
T == C = 3
ASSUME Print(1, Print(2, C)) = 3
OK == (-2)^C = -8 /\ (-2)^31 < 0 /\ 1^999999 = 1 /\ 2^0 = 1`, "")
		c.write("Probe.cfg", "CONSTANT C = 3\nINVARIANT OK\nPROPERTY T\n")
		got := check(t, c, 0)
		if got.Count != 0 || strings.Join(got.Values, ";") != "1;2;TRUE  TRUE;2  3;1  3" || !slices.Contains(got.Completed, "OK") || !slices.Contains(got.Completed, "T") {
			t.Fatal(got)
		}
	})
	t.Run("local standard replacement and operator substitution", func(t *testing.T) {
		c := project(t, `Limit == 1..2
Double(x) == x + x
INSTANCE Inner WITH Op <- Double
ASSUME Test /\ {0,3} \subseteq Nat`, "")
		c.write("Inner.tla", `---- MODULE Inner ----
LOCAL INSTANCE Naturals
CONSTANT Op(_)
Test == (\A x \in Nat : Op(x) = 2*x) /\ Nat = {1,2}
====`)
		c.write("Probe.cfg", "CONSTANT Nat <- [Inner]Limit\n")
		check(t, c, 0)
	})
	t.Run("override standard used only inside an instance", func(t *testing.T) {
		c := project(t, "", "")
		c.write("Probe.tla", `---- MODULE Probe ----
Limited(S) == {<<>>}
INSTANCE Inner
ASSUME Test
====`)
		c.write("Inner.tla", `---- MODULE Inner ----
EXTENDS Sequences
Test == Seq({TRUE}) = {<<>>}
====`)
		c.write("Probe.cfg", "CONSTANT Seq <- Limited\n")
		check(t, c, 0)
	})
	t.Run("non-list selector is incomplete", func(t *testing.T) {
		c := project(t, cycle+`K == TRUE /\ FALSE
OK == K!1`, "INVARIANT OK")
		out, _ := run(t, c, 2, "--json")
		if !strings.Contains(out, "unsupported:subexpression selector") {
			t.Fatal(out)
		}
	})
	t.Run("proof scopes and named theorem statement", func(t *testing.T) {
		c := project(t, `THEOREM T == \A k \in {1} : k = 1
<1> TAKE k \in {1}
<1>1. PICK y \in {k} : y = k
     PROOF BY T!(k)
<1> DEFINE Id(a) == a
     One == Id(y)
<1>2. One = y BY DEFS Id, One
<1>3. @ = k BY <1>1
<1>4. One = k <=> <1>3 BY <1>2
<1> QED BY <1>4
THEOREM ASSUME NEW q \in {1} PROVE \E z \in {q} : z = q
<1> WITNESS q
<1> QED OBVIOUS
ASSUME T`, "")
		c.write("Probe.cfg", "\n")
		check(t, c, 0)
	})
	for _, tc := range []struct{ name, src, cfg, message string }{
		{"unconfigured variable", "VARIABLE x", "", "expected SPECIFICATION"},
		{"partial behavior", "Init == TRUE", "INIT Init", "expected SPECIFICATION"},
		{"missing constant", "CONSTANT C", "", "missing assignment"},
		{"unknown override", "K == TRUE", "CONSTANT Unknown <- K", "unknown operator"},
		{"false assumption", "ASSUME FALSE", "", "false assumption"},
		{"false property", "K == FALSE", "PROPERTY K", "constant invariant is false"},
		{"false theorem used in assumption", "THEOREM T == FALSE OBVIOUS\nASSUME T", "", "false assumption"},
		{"random empty set", "ASSUME RandomElement({})=1", "", "nonempty set"},
		{"invalid function override", "ASSUME (2 @@ (1 :> 2)) = <<>>", "", "invalid collection operand"},
		{"undefined power", "ASSUME 0^0 = 1", "", "0^0 is undefined"},
		{"negative power", "ASSUME 2^(-1) = 0", "", "nonnegative exponent"},
		{"overflow", "ASSUME 2^31 > 0", "", "exponentiation overflow"},
		{"noninteger subset", `ASSUME ~({TRUE} \subseteq Nat)`, "", "expected integer"},
		{"missing recursion", "ASSUME LET RECURSIVE F(_) G == TRUE IN G", "", "missing definition"},
		{"proof scope leak", "THEOREM TRUE\n<1>1. TRUE\n<2> DEFINE Y == TRUE\n<2> QED BY Y\n<1> QED BY Y", "", "unknown operator Y"},
		{"unknown infix", "ASSUME 1 ** 2 = 3", "", "unknown operator **"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := project(t, tc.src, "")
			c.write("Probe.cfg", tc.cfg+"\n")
			out, _ := run(t, c, 3, "--json")
			var got observation
			if json.Unmarshal([]byte(out), &got) != nil || got.Exhaustive || !strings.Contains(got.Message, tc.message) {
				t.Fatal(out)
			}
		})
	}
	t.Run("record filter fault", func(t *testing.T) {
		got := check(t, project(t, cycle+`OK == Cardinality({r \in {[a |-> x]} :
    r.a=1 /\ r.b=0})=0`, "INVARIANT OK"), 3)
		if got.Kind != "evaluation" || got.Line != 7 {
			t.Fatal(got)
		}
	})
	t.Run("quantifier fault", func(t *testing.T) {
		got := check(t, project(t, cycle+`OK == \A i \in {0,1} :
    PrintT(i) /\ 1 \div (1-i) = 1`, "INVARIANT OK"), 3)
		if got.Kind != "evaluation" || got.Line != 7 || !slices.Equal(got.Values, []string{"0", "1"}) {
			t.Fatal(got)
		}
	})
	t.Run("error after match", func(t *testing.T) {
		got := check(t, project(t, cycle+`OK == TRUE \in {TRUE,PrintT(x),1 \div x=1}`, "INVARIANT OK"), 3)
		if got.Kind != "evaluation" || got.Line != 6 || !slices.Equal(got.Values, []string{"0"}) {
			t.Fatal(got)
		}
	})
	t.Run("function directions", func(t *testing.T) {
		got := check(t, project(t, cycle+`F == [i \in {1} |-> x]
Check == [][F'=F]_x`, "PROPERTY Check"), 1)
		if got.Property != "Check" || got.Trace == nil || got.Trace.States[1]["x"] != "1" {
			t.Fatal(got)
		}
	})
	t.Run("failing site", func(t *testing.T) {
		for _, c := range []struct {
			guard string
			line  int
		}{{"TRUE", 7}, {"FALSE", 8}} {
			got := check(t, project(t, cycle+`OK == IF `+c.guard+`
      THEN [i \in {1} |-> 1 \div x][1]=1
      ELSE [j \in {1} |-> 1 \div x][1]=1`, "INVARIANT OK"), 3)
			if got.Kind != "evaluation" || got.Line != c.line {
				t.Fatal(got)
			}
		}
	})
	t.Run("refinement", func(t *testing.T) {
		for _, change := range []bool{false, true} {
			c := project(t, `VARIABLE x
Init == x=0
Next == x'=1
Votes == [i \in {1} |-> `+map[bool]string{false: "0", true: "x"}[change]+`]
R == INSTANCE View WITH v <- Votes
Ref == Init /\ R!OK`, "PROPERTY Ref")
			c.write("View.tla", `---- MODULE View ----
VARIABLE v
OK == [][UNCHANGED v]_v
====`)
			if change {
				got := check(t, c, 1)
				if got.Property != "Ref" || got.Trace.States[1]["x"] != "1" {
					t.Fatal(got)
				}
			} else if got := check(t, c, 0); got.Count != 2 {
				t.Fatal(got)
			}
		}
	})
	t.Run("successive updates", func(t *testing.T) {
		got := check(t, project(t, `VARIABLE x
Init == x = [items |-> <<0, 2>>]
Next == x' = [x EXCEPT !.items[1] = @ + 1, !.items[1] = @ + 1]
Safe == [][x'.items[1] < 2]_x`, "PROPERTY Safe"), 1)
		tr := got.Trace
		if got.Property != "Safe" || tr == nil || len(tr.States) != 2 || tr.States[0]["x"] != "[items |-> <<0, 2>>]" || tr.States[1]["x"] != "[items |-> <<2, 2>>]" || tr.Steps[1].Line != 5 {
			t.Fatal(got, tr)
		}
	})
	for _, tc := range []struct {
		name, body string
		at         int
		events     string
	}{
		{"first", `A /\ B`, 6, "0"},
		{"second", `B /\ A`, 6, "10;0"},
		{"seed", `(x=1) /\ A`, 8, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := check(t, project(t, cycle+`A == [][PrintT(x) /\ x'=0]_x
B == [][PrintT(x+10)]_x
P == `+tc.body, "PROPERTY P"), 1)
			if got.Property != "P" || got.Line != tc.at || got.Column < 1 || !slices.Equal(got.Completed, []string{"P"}) || strings.Join(got.Values, ";") != tc.events {
				t.Fatal(got)
			}
		})
	}
	t.Run("output delivery", func(t *testing.T) {
		c := project(t, cycle+`Log == PrintT(x)`, "INVARIANT Log")
		prefix := check(t, c, 2, "--max-states", "2")
		if prefix.Cause != "state-limit" || !slices.Equal(prefix.Values, []string{"0", "1"}) {
			t.Fatal(prefix)
		}
		out, diag := run(t, c, 0)
		if !strings.Contains(out, "Model output:\n0\n1\n2\n") || diag != "" {
			t.Fatal(out, diag)
		}
		file := filepath.Join(c.root, "events.json")
		out, diag = run(t, c, 0, "--json", "--output", file)
		raw, err := os.ReadFile(file)
		if err != nil || out+diag != "" || !bytes.Contains(raw, []byte(`"values":["0","1","2"]`)) {
			t.Fatal(out, diag, string(raw), err)
		}
		failure := check(t, c, 4, "--output", file)
		if failure.Cause != "write" || failure.Values != nil {
			t.Fatal(failure)
		}
		c = project(t, `ASSUME PrintT(41) /\ (1=2)
`+cycle+`Log == PrintT(x)`, "INVARIANT Log")
		out, diag = run(t, c, 3)
		if out != "Model output:\n41\n" || !strings.Contains(diag, "false assumption") {
			t.Fatal(out, diag)
		}
		got := check(t, c, 3)
		if got.Kind != "assumption" || !slices.Equal(got.Values, []string{"41"}) {
			t.Fatal(got)
		}
	})
	t.Run("preflight", func(t *testing.T) {
		r := check(t, project(t, `ASSUME PrintT(9)
`+cycle+`Log == PrintT(x)
Live == <>[]<>(x=1)`, "INVARIANT Log\nPROPERTY Live"), 2)
		if r.Values != nil || len(r.Pending) != 3 || len(r.Completed) != 0 {
			t.Fatal(r)
		}
	})
	t.Run("encoded limit", func(t *testing.T) {
		message := strings.Repeat("a", 2048)
		got := check(t, project(t, `VARIABLE x
Init == x=0
Next == x'=x+1
Log == PrintT(IF x>=0 THEN "`+message+`" ELSE "")`, "INVARIANT Log"), 2)
		raw, err := json.Marshal(got.Values)
		if err != nil || got.Cause != "output-limit" || len(raw) > 8<<20 || len(raw)+len(message)+7 <= 8<<20 || len(got.Pending) == 0 || got.Trace != nil {
			t.Fatal(got.Result, len(raw), err)
		}
	})
	t.Run("state and action failure", func(t *testing.T) {
		r := check(t, project(t, cycle+`Stay == [][x'=x]_x
Small == x<1`, "CONSTRAINT Small\nINVARIANT Small\nPROPERTY Stay"), 1)
		if r.Kind != "invariant" || r.Property != "Small" || r.Trace.States[1]["x"] != "1" {
			t.Fatal(r)
		}
	})
	t.Run("post state expression", func(t *testing.T) {
		r := check(t, project(t, cycle+`A(v) == v'=v
P == [][A(x % 2)]_x`, "PROPERTY P"), 1)
		if r.Property != "P" || r.Trace.States[1]["x"] != "1" {
			t.Fatal(r)
		}
	})
	t.Run("large domain", func(t *testing.T) {
		r := check(t, project(t, `VARIABLE x
Init == x \in 1..1000000000
Next == UNCHANGED x
Log == PrintT(x) /\ (1..30 \in SUBSET (1..30))`, "INVARIANT Log"), 2, "--max-states", "2")
		if r.Cause != "state-limit" || !slices.Equal(r.Values, []string{"1", "2"}) {
			t.Fatal(r)
		}
	})
	t.Run("large predicate", func(t *testing.T) {
		r := check(t, project(t, cycle+`Log == (\E y \in 1..1000000000 : y=x+1) /\ PrintT(x)`, "INVARIANT Log"), 0)
		if r.Count != 3 || !slices.Equal(r.Values, []string{"0", "1", "2"}) {
			t.Fatal(r)
		}
	})
	t.Run("nested configuration", func(t *testing.T) {
		r := check(t, project(t, `CONSTANT S
VARIABLE x
Init == x \in S
Next == UNCHANGED x
Log == PrintT(x)`, `CONSTANT S = {{1,2},{3},{2,1}}
INVARIANT Log`), 0)
		if r.Count != 2 || !slices.Equal(r.Values, []string{"{3}", "{1, 2}"}) {
			t.Fatal(r)
		}
	})
	t.Run("override after request", func(t *testing.T) {
		r := check(t, project(t, cycle+`A == x<1
B == x<3`, "INVARIANT A\nCONSTANT A <- B"), 0)
		if r.Count != 3 || !slices.Contains(r.Completed, "A") {
			t.Fatal(r)
		}
	})
	t.Run("sequence selection counterexample", func(t *testing.T) {
		got := check(t, project(t, `VARIABLE q
Init == q = <<1,2,3>>
Next == q' = SelectSeq(q, LAMBDA v: v /= 2)
OK == Len(q) = 3`, "INVARIANT OK"), 1)
		if got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["q"] != "<<1, 3>>" {
			t.Fatal(got)
		}
	})
	t.Run("sequence unmatched action case", func(t *testing.T) {
		got := check(t, project(t, `VARIABLE x
Init == x=0
Next == CASE x=1 -> UNCHANGED x`, ""), 3)
		if got.Kind != "evaluation" || !strings.Contains(got.Message, "no matching CASE arm") || got.Line != 5 {
			t.Fatal(got)
		}
	})
	testStringSequences(t, project, run, check)
	testConstantCalls(t, project, run, check)
	testFilterOutput(t, project, check)
	testSortSeqChecks(t, project, check)
	t.Run("sequence field violation", func(t *testing.T) {
		got := check(t, project(t, cycle+`OK == [log |-> <<x>>] \in [log:Seq({0,1})]`, "INVARIANT OK"), 1)
		if got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 3 || got.Trace.States[2]["x"] != "2" {
			t.Fatal(got)
		}
	})
	t.Run("sequence violation on append", func(t *testing.T) {
		r := check(t, project(t, `VARIABLE q
Init == q = <<>>
Next == q' = Append(q,Len(q))
OK == q \in Seq({0})`, "INVARIANT OK"), 1)
		if r.Property != "OK" || r.Trace == nil || len(r.Trace.States) != 3 || r.Trace.States[2]["q"] != "<<0, 1>>" {
			t.Fatal(r)
		}
	})
	t.Run("sequence enumeration stays incomplete", func(t *testing.T) {
		out, _ := run(t, project(t, `VARIABLE q
Init == q \in Seq({1})
Next == UNCHANGED q`, ""), 2, "--json")
		var r observation
		if json.Unmarshal([]byte(out), &r) != nil || r.Outcome != "incomplete" || r.Cause != "unsupported:Seq" || r.Exhaustive {
			t.Fatal(out)
		}
	})
	for _, expr := range []string{
		`SelectSeq(<<1>>,PrintT) = <<>>`, `SelectSeq(<<{1}>>,IsFiniteSet) = <<>>`,
		`SubSeq(<<1>>,0,1) = <<>>`, `SubSeq(<<1>>,1,2) = <<>>`, `SubSeq(1,2,1) = <<>>`,
		`SubSeq(<<>>,TRUE,0) = <<>>`, `SelectSeq(<<1>>,LAMBDA a: a) = <<>>`,
		`SelectSeq([i \in {1,3} |-> i],LAMBDA a: TRUE) = <<>>`,
		`1 \in Seq(Nat)`, `[i \in {1,3} |-> i] \in Seq(Nat)`, `[a |-> x] \in Seq({x})`,
		`<<TRUE>> \in Seq({1})`, `<<TRUE>> \in Seq(Nat)`, `<<>> \in Seq({1 \div 0})`,
		`<<1>> \in Seq({TRUE,1})`, `<<{1}>> \in Seq({<<1>>})`, `"a" \in Seq(Nat)`,
		`<<>> \in Seq({1 \div 0} \X {2})`, `<<1>> \in Seq(STRING)`, `1 \in [1..2 -> Seq(Nat)]`,
	} {
		t.Run("sequence error "+expr, func(t *testing.T) {
			r := check(t, project(t, cycle+"OK == "+expr, "INVARIANT OK"), 3)
			if r.Kind != "evaluation" || r.Line != 6 {
				t.Fatal(r)
			}
		})
	}
	t.Run("infinite on successor", func(t *testing.T) {
		r := check(t, project(t, cycle+`OK == IsFiniteSet(IF x=0 THEN {} ELSE Nat)`, "INVARIANT OK"), 1)
		if r.Property != "OK" || r.Trace == nil || len(r.Trace.States) != 2 || r.Trace.States[1]["x"] != "1" {
			t.Fatal(r)
		}
	})
	for _, arg := range []string{`x`, `TRUE`, `"string"`, `{1 \div 0}`, `TRUE..1`, `Seq({1 \div 0})`} {
		t.Run("invalid finiteness "+arg, func(t *testing.T) {
			r := check(t, project(t, cycle+"OK == IsFiniteSet("+arg+")", "INVARIANT OK"), 3)
			if r.Kind != "evaluation" || r.Line != 6 || r.File != "Probe.tla" {
				t.Fatal(r)
			}
		})
	}
	t.Run("union in successor", func(t *testing.T) {
		got := check(t, project(t, `VARIABLE seen
Init == seen = {}
Next == seen' = seen \union {1}
Empty == seen = {}`, "INVARIANT Empty"), 1)
		if got.Property != "Empty" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[0]["seen"] != "{}" || got.Trace.States[1]["seen"] != "{1}" {
			t.Fatal(got)
		}
	})
	t.Run("finite expressions", func(t *testing.T) {
		r := check(t, project(t, cycle+`Log == /\ (\A <<i,j>> \in {<<1,2>>,<<2,3>>} : i+1=j)
       /\ x \in Nat
       /\ (CASE x=0 -> TRUE [] OTHER -> x>0)
       /\ (x>0 => (x=1 <=> x#2))
       /\ ({1,2} \cap {2,3}) \cup ({1,2} \ {2}) = {1,2}
       /\ Len(Append(<<1,2>>,x))=3
       /\ Head(Tail(<<1,2>> \o <<x>>))=2
       /\ ((-5) \div 2 = -3)
       /\ PrintT({x,1,x})`, "INVARIANT Log"), 0)
		if !slices.Equal(r.Values, []string{"{0, 1}", "{1}", "{1, 2}"}) {
			t.Fatal(r)
		}
	})
	t.Run("bounded recursion", func(t *testing.T) {
		r := check(t, project(t, cycle+`RECURSIVE Loop(_)
Loop(i) == Loop(i+1)
Log == Loop(x)`, "INVARIANT Log"), 2)
		if r.Cause != "unsupported:recursion depth" || r.Line == 0 {
			t.Fatal(r)
		}
	})
	t.Run("event prefix before overflow", func(t *testing.T) {
		r := check(t, project(t, cycle+`Log == PrintT(x) /\ (2305843009213693951+x > 0)`, "INVARIANT Log"), 2)
		if r.Cause != "unsupported:integer range" || r.Trace != nil || len(r.Completed) > 0 || len(r.Pending) != 2 || !slices.Equal(r.Values, []string{"0", "1"}) {
			t.Fatal(r)
		}
	})
	t.Run("effect before violation", func(t *testing.T) {
		r := check(t, project(t, cycle+`Log == PrintT(x) /\ x<2`, "INVARIANT Log"), 1)
		if r.Property != "Log" || r.Trace.States[2]["x"] != "2" || !slices.Equal(r.Values, []string{"0", "1", "2"}) {
			t.Fatal(r)
		}
	})
}
