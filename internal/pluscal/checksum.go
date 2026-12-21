package pluscal

import (
	"context"
	"fmt"
	"hash/crc32"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// AlgorithmChecksum reproduces the CRC of pcal.trans v1.7.4's final AST.
// This representation is a compatibility format. Never use it to run a model.
func AlgorithmChecksum(ctx context.Context, b *Bound) (string, *source.Error) {
	tree, e := serialized(ctx, b)
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", crc32.ChecksumIEEE([]byte(tree))), nil
}

type serializer struct {
	*Bound
	ctx    context.Context
	owner  *Routine
	budget int
}

func serialized(ctx context.Context, b *Bound) (text string, err *source.Error) {
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			if err, ok = v.(*source.Error); !ok {
				panic(v)
			}
			text = ""
		}
	}()
	j := serializer{Bound: b, ctx: ctx, budget: 128 << 20}
	text = j.algorithm()
	j.charge(len(text))
	return strings.ReplaceAll(text, nl, "\n"), nil
}

func (j *serializer) charge(n int) {
	if j.ctx.Err() != nil {
		panic(j.Algorithm.Name.Error("cancelled", "PlusCal checksum cancelled"))
	}
	j.budget -= n
	if j.budget < 0 {
		panic(j.Algorithm.Name.Error("unsupported", "PlusCal checksum exceeds work limit"))
	}
}

// Structural newlines are indented relative to the enclosing field. Line
// breaks inside expressions always start in column one, even in nested lists.
const nl = "\x00"

func (j *serializer) field(prefix, value string) string {
	j.charge(len(prefix) + len(value) + len(prefix)*strings.Count(value, nl))
	return prefix + strings.ReplaceAll(value, nl, nl+strings.Repeat(" ", len(prefix)))
}

func (j *serializer) seq(items []string) string {
	return j.field("<<", strings.Join(items, ", "+nl)) + ">>"
}

func quoted(items []string) string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = strconv.Quote(s)
	}
	return "<<" + strings.Join(out, ", ") + ">>"
}

func relation(in bool) string {
	if in {
		return strconv.Quote("\\in")
	}
	return "\"=\""
}

func tokenSeq(tokens ...string) string {
	for i, s := range tokens {
		tokens[i] = strconv.Quote(s)
	}
	return "<< " + strings.Join(tokens, ", ") + " >>"
}

func (j *serializer) tokens(f *Frame, t *syntax.Tree, start int) string {
	var out strings.Builder
	var prev int
	for i := start; i < len(t.Items); i++ {
		at := t.Span(uint32(i))
		line := at.File.Line(at.Start)
		if i > start {
			if line != prev {
				out.WriteString(strings.Repeat("\n", line-prev))
			}
			out.WriteString(", ")
		}
		prev = line
		text := at.Text()
		if decl, ok := f.References[at]; ok {
			if arg := f.Arguments[decl]; arg != nil {
				v := j.tokens(f.Caller, arg, 0)
				if len(arg.Items) > 1 && len(t.Items) > 1 {
					v = "\"(\", " + v + ", \")\""
				}
				out.WriteString(v)
				continue
			}
			if name := j.Names[decl]; name != "" {
				text = name
			}
		}
		if strings.HasPrefix(text, "\"") {
			out.WriteString("\"\\\"\", " + text + ", \"\\\"\"")
		} else {
			out.WriteString(strconv.Quote(text))
		}
		j.charge(len(text) + 1)
	}
	j.charge(out.Len())
	return out.String()
}

func (j *serializer) expr(f *Frame, t *syntax.Tree) string {
	if t == nil {
		return tokenSeq("defaultInitValue")
	}
	return "<< " + j.tokens(f, t, 0) + " >>"
}

func (j *serializer) decls(f *Frame, ds []Declaration) string {
	var items []string
	for _, d := range ds {
		items = append(items, "[var |-> "+strconv.Quote(j.Names[d.Name])+", eqOrIn |-> "+relation(d.In)+", val |-> "+j.expr(f, d.Value)+"]")
	}
	return j.seq(items)
}

func (j *serializer) algorithm() string {
	a := j.Algorithm
	var defs, procs, processes []string
	prev := 0
	for _, t := range a.Definitions {
		v := j.tokens(j.Global, t, 0)
		if prev != 0 {
			v = strings.Repeat("\n", t.File.Line(t.Items[0].Start)-prev) + ", " + v
		}
		prev = t.File.Line(t.Items[len(t.Items)-1].Start)
		defs = append(defs, v)
	}
	for i := range a.Procedures {
		procs = append(procs, j.routine(&a.Procedures[i]))
	}
	for i := range a.Processes {
		processes = append(processes, j.routine(&a.Processes[i]))
	}
	j.owner = nil
	kind, pad := "multiprocess", ""
	last := ""
	if len(processes) == 0 {
		kind, pad = "uniprocess", " "
		last = j.field(" body  |-> ", j.labels(j.Main, "Done"))
	} else {
		last = j.field(" procs |-> ", j.seq(processes))
	}
	return "[type    " + pad + "|-> " + strconv.Quote(kind) + ", " + nl + " name  |-> " + strconv.Quote(a.Name.Text()) + ", " + nl +
		j.field(" decls "+pad+"|-> ", j.decls(j.Global, a.Globals)) + "," + nl +
		" defs  " + pad + "|-> << " + strings.Join(defs, "") + " >>," + nl +
		j.field(" prcds "+pad+"|-> ", j.seq(procs)) + "," + nl + last + "]"
}

func (j *serializer) routine(r *Routine) string {
	j.owner = r
	var minus, plus, calls []string
	bodyLabels := true
	var callees []*Routine
	var visit func([]*Step)
	visit = func(body []*Step) {
		for _, s := range body {
			if bodyLabels && s.Modifier == Excluded {
				minus = append(minus, s.Label)
			}
			if bodyLabels && s.Modifier == Strong {
				plus = append(plus, s.Label)
			}
			if s.Callee != nil && !slices.Contains(calls, s.Callee.Name.Text()) {
				calls = append(calls, s.Callee.Name.Text())
				callees = append(callees, s.Callee)
			}
			for _, br := range s.Branches {
				visit(br)
			}
		}
	}
	visit(j.Bodies[r])
	bodyLabels = false
	if r.Domain != nil {
		// A process records the transitive procedure set after translation.
		for i := 0; i < len(callees); i++ {
			visit(j.Bodies[callees[i]])
		}
	}
	prefix := "[name   |-> " + strconv.Quote(r.Name.Text()) + ","
	exit := "Done"
	if r.Domain == nil {
		exit = "Error"
		prefix += " " + nl
		// The Java parser retains the final procedure's call list for main.
		if len(j.Algorithm.Processes) == 0 && r == &j.Algorithm.Procedures[len(j.Algorithm.Procedures)-1] {
			visit(j.Main)
		}
	} else {
		prefix += nl + " fairness |-> " + strconv.Quote([]string{"unfair", "wf", "sf"}[r.Fair]) + ", "
	}
	prefix += "minusLabels |-> " + quoted(minus) + ", plusLabels |->" + quoted(plus) + ", proceduresCalled |->" + quoted(calls) + "," + nl
	if r.Domain == nil {
		var params []Declaration
		for _, p := range r.Params {
			params = append(params, Declaration{Name: p})
		}
		prefix += j.field(" params |-> ", j.decls(j.Frames[r], params)) + "," + nl
	} else {
		prefix += " eqOrIn |-> " + relation(r.In) + "," + nl + " id     |-> " + j.expr(j.Global, r.Domain) + "," + nl
	}
	return prefix + j.field(" decls  |-> ", j.decls(j.Frames[r], r.Locals)) + "," + nl + j.field(" body   |-> ", j.labels(j.Bodies[r], exit)) + "]"
}
