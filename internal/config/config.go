// Package config parses TLC configuration syntax independently of module syntax.
package config

import (
	"context"
	"strings"

	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/settings"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func directive(name string) string {
	switch name {
	case "CONSTANTS", "INVARIANTS", "CONSTRAINTS", "ACTION_CONSTRAINTS":
		return strings.TrimSuffix(name, "S")
	case "PROPERTIES":
		return "PROPERTY"
	case "INIT", "NEXT", "SPECIFICATION", "CONSTANT", "INVARIANT", "CONSTRAINT", "ACTION_CONSTRAINT", "PROPERTY", "CHECK_DEADLOCK", "SYMMETRY", "VIEW", "ALIAS", "POSTCONDITION", "PERIODIC", "TYPE", "TYPE_CONSTRAINT":
		return name
	}
	return ""
}

type reader struct {
	syntax.Tokens
	i uint32
}

func (p *reader) cur() string { return p.Text(p.i) }

func (p *reader) eat(x string) bool {
	if p.cur() == x {
		p.i++
		return true
	}
	return false
}

func (p *reader) fail(msg string) {
	panic(p.Span(p.i).Error("config-error", "%s, found %q", msg, p.cur()))
}

func (p *reader) name() string {
	n := p.cur()
	if !scan.Name(n) || directive(n) != "" {
		p.fail("expected a name")
	}
	p.i++
	for p.eat("!") {
		if !scan.Name(p.cur()) {
			p.fail("expected qualified name")
		}
		n += "!" + p.cur()
		p.i++
	}
	return n
}

func (p *reader) value(depth int) settings.Literal {
	var v settings.Literal
	if depth > 128 {
		p.fail("set nesting too deep")
	}
	if p.eat("{") {
		if p.eat("}") {
			return v
		}
		for {
			v.Items = append(v.Items, p.value(depth+1))
			if !p.eat(",") {
				break
			}
		}
		if !p.eat("}") {
			p.fail("expected closing brace")
		}
		return v
	}
	n := p.cur()
	if n == "" || directive(n) != "" || !(scan.Name(n) || strings.HasPrefix(n, "\"") || strings.Trim(n, "0123456789") == "") {
		p.fail("expected constant value")
	}
	p.i++
	return settings.Literal{Text: n}
}

func Parse(ctx context.Context, file *source.File) (cfg *settings.Config, err *source.Error) {
	t, e := scan.Scan(ctx, file, false)
	if e != nil {
		if e.Kind == "syntax-error" {
			e.Kind = "config-error"
		}
		return nil, e
	}
	defer func() {
		if v := recover(); v != nil {
			var ok bool
			err, ok = v.(*source.Error)
			if !ok {
				panic(v)
			}
			cfg = nil
		}
	}()
	p := reader{Tokens: t}
	cfg = &settings.Config{File: file}
	for p.cur() != "" {
		key := directive(p.cur())
		if key == "" {
			p.fail("unknown directive")
		}
		p.i++
		switch key {
		case "POSTCONDITION", "PERIODIC", "TYPE", "TYPE_CONSTRAINT":
			return nil, p.Span(p.i-1).Error("unsupported", "unsupported directive %s", key)
		}
		// A list may have no entries, for example when every property
		// in a configuration has been commented out.
		switch key {
		case "CONSTANT", "INVARIANT", "PROPERTY", "CONSTRAINT", "ACTION_CONSTRAINT":
			if p.cur() == "" || directive(p.cur()) != "" {
				continue
			}
		}
		for {
			e := settings.Entry{Directive: key, At: p.Span(p.i)}
			e.Name = p.name()
			if key == "CONSTANT" {
				if p.cur() == "(" {
					return nil, e.At.Error("unsupported", "operator value assignments")
				}
				e.Override = p.eat("<-")
				if !e.Override && !p.eat("=") {
					p.fail("expected = or <-")
				}
				if p.eat("[") {
					e.Module = p.name()
					if !p.eat("]") {
						p.fail("expected ]")
					}
				}
				e.ValueAt = p.Span(p.i)
				if e.Override {
					e.Value = p.name()
				} else {
					v := p.value(0)
					e.Literal = &v
					e.ValueAt.End = p.Span(p.i - 1).End
					e.Value = e.ValueAt.Text()
				}
			}
			if key == "CHECK_DEADLOCK" && e.Name != "TRUE" && e.Name != "FALSE" {
				return nil, e.At.Error("config-error", "expected TRUE or FALSE")
			}
			cfg.Entries = append(cfg.Entries, e)
			if key == "ALIAS" || key == "VIEW" || key == "SYMMETRY" || key == "CHECK_DEADLOCK" || key == "INIT" || key == "NEXT" || key == "SPECIFICATION" || p.cur() == "" || directive(p.cur()) != "" {
				break
			}
		}
	}
	return cfg, nil
}
