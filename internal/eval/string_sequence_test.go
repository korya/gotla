package eval

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

func textChain(parts int) *p.Program {
	code := []p.Instr{{Value: value.String(0)}, {Value: value.String(1)}}
	left := 0
	for j := 1; j < parts; j++ {
		code = append(code, p.Instr{Op: p.Concat, A: left, B: 1})
		left = len(code) - 1
	}
	return &p.Program{Composite: true, Strings: []string{"id", "x"}, Code: code, Locations: make([]source.Location, len(code))}
}

func evaluateText(w *Worker, id int) (v value.Word, err error) {
	defer catch(&err)
	return w.get(id, nil), nil
}

func TestTextChain(t *testing.T) {
	shared := textChain(192)
	for _, prefix := range []string{"A", "B"} {
		t.Run(prefix, func(t *testing.T) {
			t.Parallel()
			w := New(shared)
			w.Pool.Strings = append([]string(nil), shared.Strings...)
			w.Pool.Strings[0] = prefix
			for range 2 {
				v, err := evaluateText(w, 192)
				if err != nil || w.Pool.Strings[v>>2] != prefix+strings.Repeat("x", 191) || len(w.Pool.Strings) != 3 {
					t.Fatal(v, err, len(w.Pool.Strings))
				}
				w.Pool.Reset(0)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			w.Context = ctx
			if _, err := evaluateText(w, 192); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestTextStorage(t *testing.T) {
	code := textChain(3)
	code.Strings = []string{"a", "b", "abb"}
	code.Locations[2].Line = 12
	code.Locations[3].Line = 13
	w := New(code)
	// Leave no space for a prefix. The existing final literal must still work.
	limit := strings.Repeat("z", value.MaxTextBytes)
	w.intern(0, limit)
	if v, err := evaluateText(w, 3); err != nil || v != value.String(2) {
		t.Fatal(v, err)
	}
	var e *source.Error
	if _, err := evaluateText(w, 2); !errors.As(err, &e) || e.Kind != "unsupported" || e.Location.Line != 12 {
		t.Fatal(err)
	}
	// The first concatenation exceeds the construction ceiling. Do not print.
	code.Code[0].Value = value.String(3)
	code.Code = append(code.Code, p.Instr{Op: p.PrintValue, A: 1, B: 1})
	code.Code[3].B = 4
	w.PrintPair = func(value.Word, value.Word) error { t.Fatal("unreachable operand"); return nil }
	if _, err := evaluateText(w, 3); !errors.As(err, &e) || e.Location.Line != 12 {
		t.Fatal(err)
	}
}

func TestTextFilterLimit(t *testing.T) {
	for _, count := range []int{0, maxElements, maxElements + 1} {
		// Each predicate emits its input once. Only a match consumes tuple space.
		w := New(&p.Program{Composite: true, Locals: 1, Strings: []string{strings.Repeat("a", count) + strings.Repeat("b", maxElements+2-count), "a"},
			Locations: make([]source.Location, 6), Code: []p.Instr{
				{Value: value.String(0)}, {Op: p.Local}, {Value: value.String(1)},
				{Op: p.PrintValue, A: 1, B: 1}, {Op: p.Equal, A: 3, B: 2}, {Op: p.SelectSeq, A: 0, B: 4},
			}})
		calls := 0
		w.PrintPair = func(x, y value.Word) error { calls++; return nil }
		got, err := evaluateText(w, 5)
		if count > maxElements {
			var e *source.Error
			if !errors.As(err, &e) || e.Kind != "unsupported" || calls != maxElements+1 {
				t.Fatal(err, calls)
			}
		} else if err != nil || len(w.Pool.Items(got)) != count*2 || calls != maxElements+2 {
			t.Fatal(err, calls)
		}
	}
}

func FuzzTextSequences(f *testing.F) {
	for _, s := range []string{"", "a", "\t\\\"", "é", "é", "😀abc", "世界", "aaabbb"} {
		f.Add(s, uint8(1), uint8(2))
	}
	f.Fuzz(func(t *testing.T, s string, a, b uint8) {
		if !utf8.ValidString(s) || len(s) > 4096 {
			t.Skip()
		}
		runes := []rune(s)
		w := New(&p.Program{Composite: true, Strings: []string{s}, Code: []p.Instr{{Value: value.String(0)}, {Op: p.Length}, {Op: p.Head}, {Op: p.Tail}}})
		if w.get(1, nil) != value.Int(len(runes)) {
			t.Fatal(s)
		}
		check := func(v value.Word, want string) {
			t.Helper()
			if value.KindOf(v) != value.Text || w.Pool.Strings[v>>2] != want {
				t.Fatalf("%q want %q", w.Pool.Text(v), want)
			}
		}
		if len(runes) > 0 {
			check(w.get(2, nil), string(runes[:1]))
			check(w.get(3, nil), string(runes[1:]))
		}
		lo, hi := int(a)%(len(runes)+1), int(b)%(len(runes)+1)
		check(w.subText(0, value.String(0), int64(lo+1), int64(hi)), string(runes[lo:max(lo, hi)]))
		tuple := w.appendCharacters(0, nil, s)
		pairs := w.Pool.Items(tuple)
		if len(pairs) != len(runes)*2 {
			t.Fatal(len(pairs))
		}
		for j, r := range runes {
			check(pairs[j*2+1], string(r))
		}
	})
}

func BenchmarkTextSequences(b *testing.B) {
	for _, tc := range []struct {
		name string
		n    int
	}{{"binary", 2}, {"short", 4}, {"long", 192}} {
		b.Run(tc.name, func(b *testing.B) {
			w := New(textChain(tc.n))
			b.ReportAllocs()
			for b.Loop() {
				if w.get(tc.n, nil) != value.String(2) {
					b.Fatal("unexpected ID")
				}
			}
		})
	}
	b.Run("filter", func(b *testing.B) {
		w := New(&p.Program{Composite: true, Locals: 1, Strings: []string{strings.Repeat("ab", 32), "a"},
			Code: []p.Instr{{Value: value.String(0)}, {Op: p.Local}, {Value: value.String(1)}, {Op: p.Equal, A: 1, B: 2}, {Op: p.SelectSeq, A: 0, B: 3}}})
		b.ReportAllocs()
		for b.Loop() {
			if len(w.Pool.Items(w.get(4, nil))) != 64 {
				b.Fatal("wrong length")
			}
			w.Pool.Reset(0)
		}
	})
}
