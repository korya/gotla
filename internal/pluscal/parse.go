package pluscal

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

type reader struct {
	ctx context.Context
	syntax.Tokens
	pos    uint32
	end    uint32
	depth  int
	braces bool
}

// Parse reads one algorithm in a block comment. The input file owns all
// positions, including the columns used to group TLA+ conjunction lists.
func Parse(ctx context.Context, f *source.File) (alg *Algorithm, err *source.Error) {
	tokens, e := scan.Scan(ctx, f, true)
	if e != nil {
		return nil, e
	}
	var at source.Span
	var start uint32
	var pos uint32
	depth := 0
	closed := false
	advance := func(end uint32) {
		for ; pos < end; pos++ {
			word := tokens.Text(pos)
			if word == "MODULE" {
				depth++
			} else if strings.HasPrefix(word, "====") {
				depth--
				closed = closed || depth == 0
			}
		}
	}
	for _, c := range tokens.Comments {
		advance(c.Before)
		text := f.Text[c.Start:c.End]
		if !strings.HasPrefix(text, "(*") {
			continue
		}
		offset := header(text)
		if offset < 0 {
			continue
		}
		if depth != 1 || closed {
			return nil, f.At(c.Start, c.End).Error("unsupported", "PlusCal requires the primary module")
		}
		if at.File != nil {
			return nil, f.At(c.Start, c.End).Error("unsupported", "multiple PlusCal algorithms")
		}
		at = f.At(c.Start, c.End)
		start = c.Start + uint32(offset)
	}
	if at.File == nil {
		return nil, f.At(0, 0).Error("syntax-error", "missing PlusCal algorithm")
	}
	advance(uint32(len(tokens.Items)))
	if !closed {
		return nil, at.Error("syntax-error", "missing module terminator")
	}
	return parseComment(ctx, tokens, at, start)
}

// Parse the selected algorithm without interpreting other modules in the file.
func parseComment(ctx context.Context, tokens syntax.Tokens, at source.Span, start uint32) (alg *Algorithm, err *source.Error) {
	f := tokens.File
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			if err, ok = v.(*source.Error); !ok {
				panic(v)
			}
			alg = nil
		}
	}()
	end := at.End - 2
	t, e := scan.Algorithm(ctx, f.At(start, end))
	if e != nil {
		return nil, e
	}
	p := reader{ctx: ctx, Tokens: t, end: end}
	alg = &Algorithm{Comment: at, Options: options(tokens, start)}
	p.need("--")
	alg.Fair = p.eat("fair")
	p.need("algorithm")
	alg.Name = p.name()
	p.braces = p.eat("{")
	alg.Braces = p.braces
	alg.Globals = p.variables()
	if p.eat("define") {
		if p.braces {
			p.need("{")
		}
		for !p.isEnd() {
			alg.Definitions = append(alg.Definitions, p.fragment(parser.Definition))
		}
		p.close("define")
		p.eat(";")
	}
	for p.eat("macro") {
		alg.Macros = append(alg.Macros, p.routine("macro"))
	}
	for p.eat("procedure") {
		alg.Procedures = append(alg.Procedures, p.routine("procedure"))
	}
	for p.cur() == "fair" || p.cur() == "process" {
		fair := Default
		if p.eat("fair") {
			fair = Weak
			if p.eat("+") {
				fair = Strong
			}
		}
		p.need("process")
		r := p.routine("process")
		r.Fair = fair
		if fair == Default {
			switch alg.Options.Fairness {
			case "wf":
				r.Fair = Weak
			case "sf":
				r.Fair = Strong
			}
		}
		alg.Processes = append(alg.Processes, r)
	}
	if len(alg.Processes) == 0 {
		alg.Body = p.block()
		if alg.Fair {
			alg.Options.Fairness = "wf"
		}
	}
	p.close("algorithm")
	p.eat(";")
	for ; int(p.pos) < len(p.Items); p.pos++ {
		if p.cur() == "--" && algorithmStart(f.Text[p.at().Start:end]) {
			return nil, p.at().Error("unsupported", "multiple PlusCal algorithms")
		}
	}
	return alg, nil
}

// Ignore nested block comments and line comments inside the outer comment.
// An inline mention in explanatory prose is not a directive. Allow the
// decoration commonly used at the left edge of a PlusCal comment.
func activeHeader(text string, off int) bool {
	prefix := text[2:off]
	prefix = prefix[strings.LastIndexAny(prefix, "\r\n")+1:]
	if strings.Trim(prefix, " \t*") == "" {
		return true
	}
	// An algorithm may follow another nested comment on the same line.
	return strings.HasSuffix(strings.TrimSpace(prefix), "*)")
}

func header(text string) int {
	depth := 1
	for i := 2; i < len(text); i++ {
		switch {
		case strings.HasPrefix(text[i:], "(*"):
			depth++
			i++
		case strings.HasPrefix(text[i:], "*)"):
			depth--
			i++
		case depth != 1:
			continue
		case strings.HasPrefix(text[i:], "\\*"):
			n := strings.IndexAny(text[i:], "\r\n")
			if n < 0 {
				return -1
			}
			i += n
		case text[i] == '-' && algorithmStart(text[i:]) && activeHeader(text, i):
			return i
		}
	}
	return -1
}

func algorithmStart(s string) bool {
	if rest, ok := strings.CutPrefix(s, "--fair"); ok {
		if len(rest) == 0 || !strings.ContainsAny(rest[:1], " \t\r\n") {
			return false
		}
		rest = strings.TrimLeft(rest, " \t\r\n")
		s, ok = strings.CutPrefix(rest, "algorithm")
		if !ok {
			return false
		}
	} else {
		var ok bool
		s, ok = strings.CutPrefix(s, "--algorithm")
		if !ok {
			return false
		}
	}
	return len(s) == 0 || strings.ContainsAny(s[:1], " \t\r\n")
}

func (p *reader) cur() string { return p.Text(p.pos) }

func (p *reader) at() source.Span {
	if int(p.pos) >= len(p.Items) {
		return p.File.At(p.end, p.end)
	}
	return p.Span(p.pos)
}

func (p *reader) fail(msg string) { panic(p.at().Error("syntax-error", "%s, found %q", msg, p.cur())) }

func (p *reader) take() source.Span {
	if p.ctx.Err() != nil {
		panic(p.at().Error("cancelled", "PlusCal parsing cancelled"))
	}
	if p.cur() == "" {
		p.fail("unexpected end of algorithm")
	}
	s := p.at()
	p.pos++
	return s
}

func (p *reader) eat(v string) bool {
	if p.cur() != v {
		return false
	}
	p.take()
	return true
}

func (p *reader) need(v string) {
	if !p.eat(v) {
		p.fail("expected " + v)
	}
}

func (p *reader) name() source.Span {
	if !scan.Name(p.cur()) {
		p.fail("expected name")
	}
	switch p.cur() {
	case "begin", "end", "if", "then", "else", "elsif", "while", "do", "or", "either", "with", "procedure", "process", "macro", "variables", "variable", "define", "goto", "call", "return", "skip", "assert", "print", "await", "when":
		p.fail("reserved PlusCal keyword")
	}
	return p.take()
}

func (p *reader) fragment(parse func(context.Context, syntax.Tokens) (*syntax.Tree, *source.Error)) *syntax.Tree {
	t, e := parse(p.ctx, syntax.Tokens{File: p.File, Items: p.Items[p.pos:]})
	if e != nil {
		if e.At.Start >= p.end {
			e.At = p.File.At(p.end, p.end)
		}
		panic(e)
	}
	for i := range t.Items {
		s := t.Text(uint32(i))
		if strings.HasPrefix(s, "\"") {
			for _, r := range s {
				if r >= utf8.RuneSelf {
					k := t.Items[i].Start
					panic(p.File.At(k, t.Items[i].End).Error("syntax-error", "illegal character in PlusCal string"))
				}
			}
		}
	}
	p.pos += uint32(len(t.Items))
	return t
}

func (p *reader) expr() *syntax.Tree {
	switch p.cur() {
	case "then", "else", "elsif", "do", "end", "or", "begin":
		p.fail("expected expression")
	}
	return p.fragment(parser.Expression)
}

func (p *reader) declaration(required bool) Declaration {
	d := Declaration{Name: p.name()}
	d.In = p.eat("\\in")
	if d.In || p.eat("=") {
		d.Value = p.expr()
	} else if required {
		p.fail("expected = or \\in")
	}
	return d
}

func (p *reader) variables() []Declaration {
	var vars []Declaration
	for p.eat("variable") || p.eat("variables") {
		for {
			vars = append(vars, p.declaration(false))
			if p.eat(",") {
				continue
			}
			if !p.eat(";") || !scan.Name(p.cur()) {
				break
			}
			switch p.cur() {
			case "variable", "variables", "begin", "define", "macro", "procedure", "process", "fair", "end":
				return vars
			}
		}
	}
	return vars
}

func (p *reader) routine(kind string) Routine {
	r := Routine{}
	if kind == "process" {
		if p.braces {
			p.need("(")
		}
		d := p.declaration(true)
		r.Name, r.Domain, r.In = d.Name, d.Value, d.In
		if p.braces {
			p.need(")")
		}
	} else {
		r.Name = p.name()
		p.need("(")
		if !p.eat(")") {
			for {
				r.Params = append(r.Params, p.name())
				if !p.eat(",") {
					break
				}
			}
			p.need(")")
		}
	}
	if kind != "macro" {
		r.Locals = p.variables()
	}
	r.Body = p.block()
	if !p.braces {
		p.close(kind)
	}
	p.eat(";")
	return r
}

func (p *reader) isEnd() bool {
	if p.braces {
		return p.cur() == "}"
	}
	return p.cur() == "end"
}

func (p *reader) close(kind string) {
	if p.braces {
		p.need("}")
	} else {
		p.need("end")
		p.need(kind)
	}
}

func (p *reader) block() []*Statement {
	if p.braces {
		p.need("{")
	} else {
		p.need("begin")
	}
	body := p.sequence()
	if p.braces {
		p.need("}")
	}
	return body
}
