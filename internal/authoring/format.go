// Package authoring defines file operations independently of CLI syntax.
package authoring

type Mode uint8

const (
	Preview Mode = iota
	Check
	Write
)

type Request struct {
	Path string
	Mode Mode
}

type Result struct {
	Preview []byte
	Changed bool
}
