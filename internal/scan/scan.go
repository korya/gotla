// Package scan tokenizes source and configuration files without rewriting bytes.
package scan

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func letter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func digit(b byte) bool { return b >= '0' && b <= '9' }

func word(b byte) bool { return letter(b) || digit(b) || b == '_' }

func Name(s string) bool {
	alpha := false
	for i := 0; i < len(s); i++ {
		if !word(s[i]) {
			return false
		}
		alpha = alpha || letter(s[i])
	}
	return alpha
}

var symbols = []string{"(-)", "-+->", "|->", "<=>", "...", "::=", "WF_", "SF_", "/\\", "\\/", "<<", ">>", "=>", "=<", "==", "<>", "<=", ">=", "/=", "->", "<-", "[]", "..", "~>", ":>", "@@", "!!", "::", "||", "**", "++", "--", "^^", "##", "%%", "$$", "&&", "??", "//", "|-", "|=", "=|", "-|"}

func width(s string) int {
	if strings.HasPrefix(s, "WF_") || strings.HasPrefix(s, "SF_") {
		return 3
	}
	if word(s[0]) {
		n := 1
		for n < len(s) && word(s[n]) {
			n++
		}
		return n
	}
	if s[0] == '\\' {
		n := 1
		for n < len(s) && letter(s[n]) {
			n++
		}
		if n > 1 {
			return n
		}
	}
	if s[0] == '<' && len(s) > 2 && (digit(s[1]) || s[1] == '*' || s[1] == '+') {
		n := 2
		for n < len(s) && digit(s[n]) {
			n++
		}
		if n < len(s) && s[n] == '>' {
			n++
			for n < len(s) && word(s[n]) {
				n++
			}
			if n < len(s) && s[n] == '.' {
				n++
			}
			return n
		}
	}
	if strings.HasPrefix(s, "----") || strings.HasPrefix(s, "====") {
		n := 4
		for n < len(s) && s[n] == s[0] {
			n++
		}
		return n
	}
	for _, v := range symbols {
		if strings.HasPrefix(s, v) {
			return len(v)
		}
	}
	_, n := utf8.DecodeRuneInString(s)
	return n
}

func header(s string) int {
	for start := 0; ; {
		i := strings.Index(s[start:], "----")
		if i < 0 {
			return 0
		}
		i += start
		j := i + 4
		for j < len(s) && s[j] == '-' {
			j++
		}
		if strings.HasPrefix(strings.TrimLeft(s[j:], " \t\r\n"), "MODULE") {
			return i
		}
		start = j
	}
}

func Scan(ctx context.Context, f *source.File, module bool) (syntax.Tokens, *source.Error) {
	return scan(ctx, f, 0, len(f.Text), module, false)
}

// Algorithm scans inside a block comment using original file coordinates.
// PlusCal's := must win over =< when followed by a tuple, as in x:=<<1>>.
func Algorithm(ctx context.Context, body source.Span) (syntax.Tokens, *source.Error) {
	return scan(ctx, body.File, int(body.Start), int(body.End), false, true)
}

func scan(ctx context.Context, f *source.File, i, end int, module, algorithm bool) (syntax.Tokens, *source.Error) {
	t := syntax.Tokens{File: f, Items: make([]source.Range, 0, (end-i)/6)}
	s := f.Text[:end]
	depth := 0
	if module {
		i = header(s)
		if i > 0 {
			t.Protected = append(t.Protected, source.Range{Start: 0, End: uint32(i)})
		}
	}
	translation := -1
	for i < len(s) {
		if ctx.Err() != nil {
			return t, f.At(uint32(i), uint32(i)).Error("cancelled", "scanning cancelled")
		}
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f' {
			i++
			continue
		}
		a := i
		bad := func(msg string) *source.Error { return f.At(uint32(a), uint32(i)).Error("syntax-error", "%s", msg) }
		switch {
		case strings.HasPrefix(s[i:], "(*") || strings.HasPrefix(s[i:], "\\*"):
			if s[i] == '\\' {
				for i < len(s) && s[i] != '\n' && s[i] != '\r' {
					i++
				}
			} else {
				i += 2
				for level := 1; level > 0; {
					switch {
					case i >= len(s):
						return t, bad("unterminated comment")
					case strings.HasPrefix(s[i:], "(*"):
						level++
						i += 2
					case strings.HasPrefix(s[i:], "*)"):
						level--
						i += 2
					default:
						i++
					}
				}
			}
			r := source.Range{Start: uint32(a), End: uint32(i)}
			t.Comments = append(t.Comments, syntax.Comment{Range: r, Before: uint32(len(t.Items))})
			comment := s[a:i]
			switch syntax.Marker(comment) {
			case syntax.BeginTranslation:
				if translation < 0 {
					translation = a
				} else {
					t.Ambiguous = true
				}
			case syntax.EndTranslation:
				if translation >= 0 {
					r.Start = uint32(translation)
					translation = -1
				} else {
					t.Ambiguous = true
				}
				t.Protected = append(t.Protected, r)
			default:
				if strings.Contains(comment, "--algorithm") || strings.Contains(comment, "--fair algorithm") {
					t.Protected = append(t.Protected, r)
				}
			}
			continue
		case s[i] == '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\n' || s[i] == '\r' {
					return t, bad("unterminated string")
				}
				if s[i] == '\\' {
					i++
					if i >= len(s) || !strings.ContainsRune("tnfr\"\\", rune(s[i])) {
						return t, bad("invalid escape")
					}
				}
				i++
			}
			if i == len(s) {
				return t, bad("unterminated string")
			}
			i++
		default:
			if algorithm && strings.HasPrefix(s[i:], ":=") {
				i += 2
			} else if (module || algorithm) && len(t.Items) > 0 && (s[i] == '_') && (t.Text(uint32(len(t.Items)-1)) == "]" || t.Text(uint32(len(t.Items)-1)) == ">>") {
				i++
			} else {
				i += width(s[i:])
			}
		}
		t.Items = append(t.Items, source.Range{Start: uint32(a), End: uint32(i)})
		if module {
			if s[a:i] == "MODULE" {
				depth++
			}
			if strings.HasPrefix(s[a:i], "====") {
				depth--
				if depth <= 0 {
					// Another top-level module can follow the terminator.
					// Keep arbitrary trailing prose outside the token stream.
					rest := strings.TrimLeft(s[i:], " \t\r\n\f")
					if strings.HasPrefix(rest, "----") {
						after := strings.TrimLeft(strings.TrimLeft(rest, "-"), " \t\r\n")
						if strings.HasPrefix(after, "MODULE") && len(after) > 6 && !word(after[6]) {
							continue
						}
					}
					if i < len(s) {
						t.Protected = append(t.Protected, source.Range{Start: uint32(i), End: uint32(len(s))})
					}
					break
				}
			}
		}
	}
	if translation >= 0 {
		t.Ambiguous = true
		t.Protected = append(t.Protected, source.Range{Start: uint32(translation), End: uint32(len(s))})
	}
	return t, nil
}
