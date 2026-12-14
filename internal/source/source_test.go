package source

import (
	"strings"
	"testing"
)

func TestPosition(t *testing.T) {
	for _, tc := range []struct {
		prefix string
		col    int
	}{{"\tP == ", 14}, {"P == (* é *) ", 14}, {"P == (* 😀 *) ", 15}, {"\t\t", 17}, {"", 1}} {
		prefix := "one\r\ntwo\r" + tc.prefix
		f, e := New("file", prefix+"Missing")
		if e != nil {
			t.Fatal(e)
		}
		s := f.At(uint32(len(prefix)), uint32(len(f.Text)))
		if l, c := s.Position(); l != 3 || c != tc.col || s.Text() != "Missing" {
			t.Fatal(l, c)
		}
	}
	if _, e := New("bad", "a\n\xff"); e == nil || !strings.Contains(e.Error(), "bad:2:1") {
		t.Fatal(e)
	}
}

func BenchmarkIndex(b *testing.B) {
	text := strings.Repeat("\tP == (* 😀 *) Missing\r\n", 128)
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		f, e := New("probe", text)
		if e != nil || f.Line(uint32(len(text))) != 129 {
			b.Fatal(e)
		}
	}
}
