// Package source owns immutable snapshots and byte-based diagnostics.
package source

import (
	"fmt"
	"path/filepath"
	"sort"
	"unicode/utf8"
)

type File struct {
	Path  string
	Text  string
	lines []uint32
}

type Range struct{ Start, End uint32 }

type Span struct {
	File *File
	Range
}

type Error struct {
	Kind, Message, Property string
	At                      Span
	Related                 *Span
	Location                Location
}

func (e *Error) Error() string {
	if e.At.File == nil {
		return e.Message
	}
	l, c := e.At.Position()
	return fmt.Sprintf("%s:%d:%d: %s", e.At.File.Path, l, c, e.Message)
}

func (s Span) Position() (int, int) { return s.File.Position(s.Start) }

func (s Span) Text() string { return s.File.Text[s.Start:s.End] }

func (s Span) Error(kind string, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...), At: s}
}

func New(path, text string) (*File, *Error) {
	f := &File{Path: path, Text: text, lines: []uint32{0}}
	if uint64(len(text)) >= 1<<32-1 {
		return nil, f.At(0, 0).Error("unsupported", "file too large for source offsets")
	}
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError && n == 1 {
			return nil, f.At(uint32(i), uint32(i+1)).Error("syntax-error", "invalid UTF-8")
		}
		i += n
		if r == '\r' && i < len(text) && text[i] == '\n' {
			i++
		}
		if r == '\r' || r == '\n' {
			f.lines = append(f.lines, uint32(i))
		}
	}
	return f, nil
}

func (f *File) At(start, end uint32) Span { return Span{f, Range{start, end}} }

func (f *File) Line(offset uint32) int {
	return sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > offset })
}

// SANY reports one-based UTF-16 columns, expanding tabs at eight-column stops.
func (f *File) Position(off uint32) (int, int) {
	line := f.Line(off)
	col := 0
	for _, r := range f.Text[f.lines[line-1]:off] {
		switch {
		case r == '\t':
			col += 8 - col%8
		case r > 0xffff:
			col += 2
		default:
			col++
		}
	}
	return line, col + 1
}

// Location survives compilation without keeping the source snapshot alive.
type Location struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

func (s Span) Location() Location {
	if s.File == nil {
		return Location{}
	}
	l, c := s.Position()
	return Location{File: filepath.Base(s.File.Path), Line: l, Column: c}
}
