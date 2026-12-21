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

// TranslationRequest limits replacement consent to explicit translation writes.
type TranslationRequest struct {
	Request
	Replace bool
}
