// Package settings preserves source order and locations before binding.
package settings

import "github.com/korya/gotla/internal/source"

type Entry struct {
	Directive, Name, Module, Value string
	At, ValueAt                    source.Span
	Override                       bool
}

type Config struct {
	File    *source.File
	Entries []Entry
}
