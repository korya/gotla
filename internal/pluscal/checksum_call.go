package pluscal

import (
	"strconv"
	"strings"
)

func (j *serializer) procedure(s *Step, rest []*Step, next string, mode tailMode) []string {
	if s.Source.Kind == Return {
		if mode == copied {
			return []string{"[type |-> \"return\", from |-> " + strconv.Quote(j.owner.Name.Text()) + "]"}
		}
		items := []string{j.assignment(pair("pc", tokenSeq(), tokenSeq("Head", "(", "stack", ")", ".", "pc")))}
		for _, n := range j.fields(j.owner) {
			items = append(items, j.assignment(pair(n, tokenSeq(), tokenSeq("Head", "(", "stack", ")", ".", n))))
		}
		return append(items, j.assignment(pair("stack", tokenSeq(), tokenSeq("Tail", "(", "stack", ")"))))
	}
	r := s.Callee
	var args []string
	for _, arg := range s.Source.Args {
		args = append(args, j.expr(s.Frame, arg))
	}
	if mode == copied {
		head := "[type     |-> \"call\"," + nl + " returnTo |-> \"\"," + nl
		pre, end := " args     |-> ", "]"
		if len(rest) > 0 {
			pre = "args     |-> "
			end += nl
			if rest[0].Source.Kind == Return {
				head = "[type     |-> \"callReturn\"," + nl + " from     |-> " + strconv.Quote(j.owner.Name.Text()) + "," + nl
			} else {
				head = "[type     |-> \"callGoto\"," + nl + " after    |-> " + strconv.Quote(rest[0].Source.Name.Text()) + "," + nl
			}
		}
		return []string{head + " to       |-> " + strconv.Quote(r.Name.Text()) + "," + nl + j.field(pre, j.seq(args)+end)}
	}
	tail := len(rest) > 0 && rest[0].Source.Kind == Return
	if len(rest) > 0 && !tail {
		next = "Done"
		if rest[0].Jump != nil {
			next = rest[0].Jump.Label
		}
	}
	var parts []string
	for i, p := range r.Params {
		parts = append(parts, pair(j.Names[p], tokenSeq(), args[i]))
	}
	if !tail || r != j.owner {
		parts = append(parts, pair("stack", tokenSeq(), j.stack(r, next, tail)))
		if tail {
			for _, d := range j.owner.Locals {
				name := j.Names[d.Name]
				parts = append(parts, pair(name, tokenSeq(), tokenSeq("Head", "(", "stack", ")", ".", name)))
			}
		}
	}
	items := []string{j.assignment(parts...)}
	for _, d := range r.Locals {
		items = append(items, j.assignment(pair(j.Names[d.Name], tokenSeq(), j.expr(j.Frames[r], d.Value))))
	}
	return append(items, j.update(j.Bodies[r][0].Label))
}

func (j *serializer) fields(r *Routine) []string {
	var names []string
	for _, d := range r.Locals {
		names = append(names, j.Names[d.Name])
	}
	for _, p := range r.Params {
		names = append(names, j.Names[p])
	}
	return names
}

func (j *serializer) stack(r *Routine, next string, tail bool) string {
	ret := []string{"pc", "|->", "\"", next, "\""}
	stack := []string{"\\o", "stack"}
	if tail {
		ret = []string{"pc", "|->", "Head", "(", "stack", ")", ".", "pc"}
		stack = []string{"\\o", "Tail", "(", "stack", ")"}
	}
	lines := [][]string{{"<<", "[", "procedure", "|->", "\"", r.Name.Text(), "\""}, ret}
	for _, n := range j.fields(r) {
		lines = append(lines, []string{n, "|->", n})
	}
	for i := range lines {
		if i < len(lines)-1 {
			lines[i] = append(lines[i], ",")
		} else {
			lines[i] = append(lines[i], "]", ">>")
		}
	}
	lines = append(lines, stack)
	var body []string
	for _, line := range lines {
		for i := range line {
			line[i] = strconv.Quote(line[i])
		}
		body = append(body, strings.Join(line, ", "))
	}
	return "<< " + strings.Join(body, "\n, ") + " >>"
}
