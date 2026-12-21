package pluscal

import (
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/syntax"
)

// Java copies the outer list before lowering a labeled action, but shares
// nested branch lists. Only edits to the shared lists affect its checksum.
type tailMode uint8

const (
	copied tailMode = iota
	shared
	continued
)

func splitLabel(steps []*Step) ([]*Step, []*Step) {
	for i, s := range steps {
		if s.Label != "" {
			return steps[:i], steps[i:]
		}
	}
	return steps, nil
}

func (j *serializer) labels(steps []*Step, exit string) string {
	var items []string
	for len(steps) > 0 {
		head := steps[0]
		rest, more := splitLabel(steps[1:])
		next := exit
		if len(more) > 0 {
			next = more[0].Label
		}
		body := j.statements(steps[:1+len(rest)], next, copied)
		items = append(items, "[label |-> "+strconv.Quote(head.Label)+","+nl+j.field(" stmts |-> ", body)+"]")
		steps = more
	}
	return j.seq(items)
}

func (j *serializer) statements(steps []*Step, next string, mode tailMode) string {
	var items []string
	for i, s := range steps {
		j.charge(1)
		st := s.Source
		if i > 0 && steps[i-1].Source.Kind == Call && (st.Kind == Goto || st.Kind == Return) {
			continue
		}
		switch st.Kind {
		case Skip:
			items = append(items, "[type |-> \"skip\"]")
		case Assign:
			var parts []string
			for k, update := range st.Writes {
				name := j.Names[s.Writes[k]]
				sub := j.subscript(s.Frame, update.Target)
				parts = append(parts, pair(name, "<< "+sub+" >>", j.expr(s.Frame, update.Value)))
			}
			items = append(items, j.assignment(parts...))
		case Await, Print, Assert:
			kind := map[Kind]string{Await: "when", Print: "print", Assert: "assert"}[st.Kind]
			items = append(items, "[type |-> "+strconv.Quote(kind)+", "+nl+" exp |-> "+j.expr(s.Frame, st.Args[0])+"]")
		case Goto:
			label := "Done"
			if s.Jump != nil {
				label = s.Jump.Label
			}
			if mode == copied {
				items = append(items, "[type |-> \"goto\",  to |-> "+strconv.Quote(label)+"]")
			} else {
				items = append(items, j.update(label))
			}
		case While:
			plain, labels := splitLabel(s.Branches[0])
			target := s.Label
			if len(labels) > 0 {
				target = labels[0].Label
			}
			items = append(items, "[type    |-> \"while\", "+nl+" test    |-> "+j.expr(s.Frame, st.Branches[0].Guard)+","+nl+
				j.field(" labDo   |-> ", j.labels(labels, s.Label))+","+nl+j.field(" unlabDo |-> ", j.statements(plain, target, copied))+"]")
		case With:
			body := j.statements(s.Branches[0], next, shared)
			for n := len(st.Bindings) - 1; n >= 0; n-- {
				d := st.Bindings[n]
				text := "[type   |-> \"with\", " + nl + " var    |-> " + strconv.Quote(d.Name.Text()) + "," + nl + " eqOrIn |-> " + relation(d.In) + "," + nl + " exp    |-> " + j.expr(s.Frame, d.Value) + "," + nl + j.field(" do     |-> ", body) + "]"
				if n == 0 {
					items = append(items, text)
				} else {
					body = j.seq([]string{text})
				}
			}
		case If, Either:
			items = append(items, j.choice(s, next, mode))
		case Call, Return:
			items = append(items, j.procedure(s, steps[i+1:], next, mode)...)
		}
	}
	if mode == continued && !endsControl(steps) {
		items = append(items, j.update(next))
	}
	return j.seq(items)
}

func endsControl(steps []*Step) bool {
	if len(steps) == 0 {
		return false
	}
	s := steps[len(steps)-1]
	switch s.Source.Kind {
	case Call, Return, Goto:
		return true
	default:
		return transfers(s)
	}
}

func (j *serializer) subscript(f *Frame, t *syntax.Tree) string {
	path := j.tokens(f, t, 1)
	if arg := f.Arguments[f.References[t.Span(0)]]; arg != nil {
		prefix := j.subscript(f.Caller, arg)
		if prefix != "" && path != "" {
			prefix += ", "
		}
		path = prefix + path
	}
	return path
}

func pair(name, sub, value string) string {
	return "[lhs |-> [var |-> " + strconv.Quote(name) + ", sub |-> " + sub + "]," + nl + " rhs |-> " + value + "]"
}

func (j *serializer) assignment(parts ...string) string {
	return "[type |-> \"assignment\"," + nl + j.field(" ass  |-> ", j.seq(parts)) + "]"
}

func (j *serializer) update(label string) string {
	return j.assignment(pair("pc", tokenSeq(), tokenSeq("\"", label, "\"")))
}

func hasLabels(s *Step) bool {
	for _, br := range s.Branches {
		for _, child := range br {
			if child.Label != "" || hasLabels(child) {
				return true
			}
		}
	}
	return false
}

func (j *serializer) choice(s *Step, next string, mode tailMode) string {
	labeled := hasLabels(s)
	keep := labeled && mode == copied
	nested := shared
	if transfers(s) {
		nested = continued
	}
	var plain, labs []string
	for _, br := range s.Branches {
		before, after := splitLabel(br)
		target := next
		if len(after) > 0 {
			target = after[0].Label
		}
		mode := nested
		if keep && len(before) == 0 {
			mode = copied
		}
		plain = append(plain, j.statements(before, target, mode))
		labs = append(labs, j.labels(after, next))
	}
	if s.Source.Kind == Either {
		if keep {
			var clauses []string
			for i, p := range plain {
				clauses = append(clauses, j.field("[unlabOr |-> ", p)+","+nl+j.field(" labOr   |-> ", labs[i])+"]"+nl)
			}
			return "[type    |-> \"labelEither\"," + nl + j.field(" clauses |-> ", j.seq(clauses)) + "]" + nl
		}
		return "[type |-> \"either\", " + nl + j.field(" ors  |-> ", j.field("<< ", strings.Join(plain, ", "+nl))+" >>") + "]"
	}
	if s.Source.Branches[len(plain)-1].Guard != nil {
		if keep {
			nested = copied
		}
		plain = append(plain, j.statements(nil, next, nested))
		labs = append(labs, "<<>>")
	}
	tail := plain[len(plain)-1]
	for i := len(plain) - 2; i >= 0; i-- {
		test := j.expr(s.Frame, s.Source.Branches[i].Guard)
		if keep {
			tail = "[type      |-> \"labelIf\"," + nl + " test      |-> " + test + "," + nl + j.field(" unlabThen |-> ", plain[i]) + "," + nl + j.field(" labThen   |-> ", labs[i]) + "," + nl + j.field(" unlabElse |-> ", tail) + "," + nl + j.field(" labElse   |-> ", labs[i+1]) + "]" + nl
		} else {
			tail = "[type    |-> \"if\", " + nl + " test    |-> " + test + "," + nl + j.field(" then |-> ", plain[i]) + "," + nl + j.field(" else |-> ", tail) + "]"
		}
		if i > 0 {
			tail = j.seq([]string{tail})
		}
	}
	return tail
}
