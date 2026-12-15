// Package settings preserves source order and locations before binding.
package settings

import "github.com/korya/gotla/internal/source"

type Literal struct {
	Text  string
	Items []Literal
}
type Entry struct {
	Literal                        *Literal
	Directive, Name, Module, Value string
	At, ValueAt                    source.Span
	Override                       bool
}

type Config struct {
	File    *source.File
	Entries []Entry
}
