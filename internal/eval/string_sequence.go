package eval

import (
	"strings"
	"unicode/utf8"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) textSequence(id int, i p.Instr, first value.Word, from state.View) value.Word {
	s := w.Pool.Strings[first>>2]
	switch i.Op {
	case p.Length:
		n := 0
		for range s {
			w.poll()
			n++
		}
		return value.Int(n)
	case p.Head, p.Tail:
		if s == "" {
			w.bad(id, "empty sequence")
		}
		_, n := utf8.DecodeRuneInString(s)
		if i.Op == p.Head {
			return w.intern(id, s[:n])
		}
		return w.intern(id, s[n:])
	default: // Append and concatenation both accept a string suffix.
		suffix := w.suffix(id, len(s), from)
		return w.intern(id, s+suffix)
	}
}

func (w *Worker) suffix(id, size int, from state.View) string {
	v := w.get(w.code.Code[id].B, from)
	if value.KindOf(v) != value.Text {
		w.bad(id, "expected string suffix")
	}
	s := w.Pool.Strings[v>>2]
	if len(s) > value.MaxTextBytes-size {
		w.unsupported(id, "generated string storage")
	}
	return s
}

// Visit only the direct left spine. Check each suffix before evaluating the
// next one, but intern only the result. A tuple prefix stays a tuple.
func (w *Worker) concatChain(id int, from state.View) value.Word {
	var stack [8]int
	ops := stack[:0]
	head := id
	for w.code.Code[head].Op == p.Concat {
		w.poll()
		ops = append(ops, head)
		head = w.code.Code[head].A
	}
	first := w.get(head, from)
	if value.KindOf(first) != value.Text {
		for j := len(ops) - 1; j >= 0; j-- {
			op := ops[j]
			first = w.concatTuple(op, w.seq(op, first), from)
		}
		return first
	}
	var buf [9]string
	parts := buf[:1]
	if len(ops) >= len(buf) {
		parts = make([]string, 1, len(ops)+1)
	}
	parts[0] = w.Pool.Strings[first>>2]
	size := len(parts[0])
	for j := len(ops) - 1; j >= 0; j-- {
		w.poll()
		s := w.suffix(ops[j], size, from)
		size += len(s)
		parts = append(parts, s)
	}
	return w.intern(id, strings.Join(parts, ""))
}

func (w *Worker) subText(id int, seq value.Word, lo, hi int64) value.Word {
	if lo > hi {
		return w.intern(id, "")
	}
	s := w.Pool.Strings[seq>>2]
	if lo >= 1 && hi <= int64(len(s)) {
		var n int64
		start := 0
		for pos := range s {
			w.poll()
			if n == hi {
				return w.intern(id, s[start:pos])
			}
			n++
			if n == lo {
				start = pos
			}
		}
		if n == hi {
			return w.intern(id, s[start:])
		}
	}
	w.bad(id, "SubSeq index outside sequence domain")
	return 0
}

// Text is already owned by the worker for the run. A substring can share
// its storage without retaining a transient buffer.
func (w *Worker) selectText(id int, i p.Instr, s string, from state.View) value.Word {
	if s != "" && i.B < 0 {
		w.bad(id, "SelectSeq requires a named predicate or LAMBDA")
	}
	slot := int(i.Value)
	var small [32]value.Word
	kept := small[:0]
	for len(s) > 0 {
		w.poll()
		_, width := utf8.DecodeRuneInString(s)
		char := w.intern(id, s[:width])
		s = s[width:]
		w.locals[slot] = char
		if w.matches(i.B, slot, from) {
			if len(kept) == maxElements {
				w.unsupported(id, "sequence size")
			}
			kept = append(kept, char)
		}
	}
	return w.Pool.Tuple(kept)
}

func (w *Worker) appendCharacters(id int, pairs []value.Word, s string) value.Word {
	n := len(pairs) / 2
	for range s {
		w.poll()
		n++
		if n > maxElements {
			w.unsupported(id, "sequence size")
		}
	}
	result, out := w.Pool.Alloc(value.Mapping, 2*n)
	w.Pool.MarkForm(result, value.Sequence, nil)
	copy(out, pairs)
	j := len(pairs)
	for len(s) > 0 {
		w.poll()
		_, width := utf8.DecodeRuneInString(s)
		out[j], out[j+1] = value.Int(j/2+1), w.intern(id, s[:width])
		s = s[width:]
		j += 2
	}
	return result
}
