package replay

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The survey accepts printed finite values, never expressions. Canonical keys
// preserve tuple order and scalar types, but ignore set and map ordering.
type value struct {
	key    string
	items  []value
	fields map[string]value
}

type reader struct {
	rest string
	left int
}

const maxValue = 1 << 20

func (p *reader) space() { p.rest = strings.TrimLeft(p.rest, " \t\r\n") }
func (p *reader) take(s string) bool {
	p.space()
	var ok bool
	p.rest, ok = strings.CutPrefix(p.rest, s)
	return ok
}

func (p *reader) ident() string {
	i := 0
	for ; i < len(p.rest); i++ {
		c := p.rest[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || i > 0 && c >= '0' && c <= '9') {
			break
		}
	}
	name := p.rest[:i]
	p.rest = p.rest[i:]
	return name
}

var invalid = errors.New("invalid trace value")

func (p *reader) read(depth int) (value, error) {
	p.space()
	if depth >= 64 || p.left <= 0 || p.rest == "" {
		return value{}, invalid
	}
	p.left--
	switch {
	case p.take("<<"):
		return p.collection(depth, "<<", ">>", ",")
	case p.take("{"):
		return p.collection(depth, "{", "}", ",")
	case p.take("["):
		return p.collection(depth, "[", "]", ",")
	case p.take("("):
		return p.collection(depth, "(", ")", "@@")
	case p.rest[0] == '"':
		for i := 1; i < len(p.rest); i++ {
			if p.rest[i] == '\\' {
				i++
				continue
			}
			if p.rest[i] == '"' {
				s, err := strconv.Unquote(p.rest[:i+1])
				if err != nil {
					return value{}, invalid
				}
				p.rest = p.rest[i+1:]
				return value{key: strconv.Quote(s)}, nil
			}
		}
	case p.rest[0] == '-' || p.rest[0] >= '0' && p.rest[0] <= '9':
		i := 0
		if p.rest[0] == '-' {
			i++
		}
		for i < len(p.rest) && p.rest[i] >= '0' && p.rest[i] <= '9' {
			i++
		}
		n, err := strconv.ParseInt(p.rest[:i], 10, 64)
		if err == nil && strconv.FormatInt(n, 10) == p.rest[:i] {
			key := p.rest[:i]
			p.rest = p.rest[i:]
			return value{key: key}, nil
		}
	default:
		if name := p.ident(); name != "" {
			return value{key: name}, nil
		}
	}
	return value{}, invalid
}

func (p *reader) collection(depth int, open, close, sep string) (value, error) {
	var v value
	var keys []string
	seen := map[string]bool{}
	if open == "[" || open == "(" {
		v.fields = map[string]value{}
	}
	for !p.take(close) {
		if len(keys) > 0 && !p.take(sep) {
			return value{}, invalid
		}
		var k string
		if open == "[" {
			p.space()
			k = p.ident()
			if k == "" || !p.take("|->") {
				return value{}, invalid
			}
		} else if open == "(" {
			x, err := p.read(depth + 1)
			if err != nil || !p.take(":>") {
				return value{}, invalid
			}
			k = x.key
		}
		x, err := p.read(depth + 1)
		if err != nil {
			return value{}, err
		}
		if v.fields == nil {
			k = x.key
			v.items = append(v.items, x)
		}
		if open != "<<" && seen[k] {
			return value{}, invalid
		}
		seen[k] = true
		if v.fields != nil {
			v.fields[k] = x
			k += ":" + x.key
		}
		keys = append(keys, k)
	}
	if open == "(" && len(keys) == 0 {
		return value{}, invalid
	}
	if open != "<<" {
		slices.Sort(keys)
	}
	v.key = open + strings.Join(keys, ",") + close
	return v, nil
}

func parse(s string) (value, error) {
	if len(s) > maxValue || !utf8.ValidString(s) {
		return value{}, invalid
	}
	p := reader{s, 1 << 16}
	v, err := p.read(0)
	p.space()
	if err != nil || len(p.rest) != 0 {
		return value{}, invalid
	}
	return v, nil
}

// CompareEvents keeps event boundaries, order and duplicates. Each reviewed
// output site determines whether PrintT (one) or Print (two) produced it.
func CompareEvents(want, got []string, arity []int) error {
	if len(want) != len(got) || len(want) != len(arity) {
		return errors.New("event count")
	}
	for i, n := range arity {
		if n != 1 && n != 2 || len(want[i]) > maxValue || len(got[i]) > maxValue {
			return invalid
		}
		a, b := reader{want[i], 1 << 16}, reader{got[i], 1 << 16}
		for j := 0; j < n; j++ {
			if j != 0 && (!strings.HasPrefix(a.rest, "  ") || !strings.HasPrefix(b.rest, "  ")) {
				return invalid
			}
			x, err := a.read(0)
			y, err2 := b.read(0)
			if err != nil || err2 != nil || x.key != y.key {
				return fmt.Errorf("event %d value %d", i+1, j+1)
			}
		}
		a.space()
		b.space()
		if a.rest != "" || b.rest != "" {
			return invalid
		}
	}
	return nil
}
