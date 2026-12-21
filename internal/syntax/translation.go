package syntax

import "strings"

type TranslationMarker uint8

const (
	NoMarker TranslationMarker = iota
	BeginTranslation
	EndTranslation
)

// Marker reads a complete comment token. Java accepts repeated stars and
// optional horizontal space both before and between the marker words.
func Marker(comment string) TranslationMarker {
	rest, ok := strings.CutPrefix(comment, "\\*")
	if !ok {
		return NoMarker
	}
	rest = strings.TrimLeft(strings.TrimLeft(rest, "*"), " \t")
	var marker TranslationMarker
	switch {
	case strings.HasPrefix(rest, "BEGIN"):
		marker, rest = BeginTranslation, rest[len("BEGIN"):]
	case strings.HasPrefix(rest, "END"):
		marker, rest = EndTranslation, rest[len("END"):]
	default:
		return NoMarker
	}
	if !strings.HasPrefix(strings.TrimLeft(rest, " \t"), "TRANSLATION") {
		return NoMarker
	}
	return marker
}
