package adapter

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

// This independent reader accepts the directive subset used by the corpus.
// The product parser must never supply its own expected obligations.
var configToken = regexp.MustCompile(`(?s)^(?:\s+|\\\*[^\n]*|\(\*|\*\)|"(?:\\.|[^"\\])*"|[a-zA-Z_0-9]+|<-|.)`)
var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func tokens(text string) (out []string, err error) {
	depth := 0
	for len(text) > 0 {
		word := configToken.FindString(text)
		text = text[len(word):]
		switch {
		case word == "(*":
			depth++
		case word == "*)" && depth > 0:
			depth--
		case depth > 0 || strings.HasPrefix(word, `\*`) || strings.TrimSpace(word) == "":
		case word == `"` || word == "*)":
			return nil, fmt.Errorf("malformed configuration near %q", word)
		default:
			out = append(out, word)
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unterminated configuration comment")
	}
	return out, nil
}

func directive(s string) bool {
	switch s {
	case "INIT", "NEXT", "SPECIFICATION", "CONSTANT", "CONSTANTS", "CONSTRAINT", "CONSTRAINTS", "ACTION_CONSTRAINT", "ACTION_CONSTRAINTS", "SYMMETRY", "VIEW", "CHECK_DEADLOCK", "INVARIANT", "INVARIANTS", "PROPERTY", "PROPERTIES":
		return true
	}
	return false
}

// ConfiguredChecks verifies both the original case and the snapshot stored
// with a report. The digest ties the reviewed settings to the invocation.
func ConfiguredChecks(c record.Case) ([]string, error) {
	if c.Directives == "" || record.Digest([]byte(c.Directives)) != c.Files[c.Config].SHA256 {
		return nil, fmt.Errorf("%s: missing or changed configuration snapshot", c.ID)
	}
	words, err := tokens(c.Directives)
	if err != nil {
		return nil, err
	}
	var checks []string
	deadlock, policy := true, false
	for len(words) > 0 {
		key := words[0]
		words = words[1:]
		n := 0
		for n < len(words) && !directive(words[n]) {
			n++
		}
		if !directive(key) || n == 0 {
			return nil, fmt.Errorf("unknown or empty directive %q", key)
		}
		args := words[:n]
		words = words[n:]
		switch key {
		case "CHECK_DEADLOCK":
			if policy || n != 1 || (args[0] != "TRUE" && args[0] != "FALSE") {
				return nil, fmt.Errorf("ambiguous deadlock setting")
			}
			policy = true
			deadlock = args[0] == "TRUE"
		case "INVARIANT", "INVARIANTS", "PROPERTY", "PROPERTIES":
			for _, name := range args {
				if !identifier.MatchString(name) || name == "deadlock" || slices.Contains(checks, name) {
					return nil, fmt.Errorf("ambiguous check %q", name)
				}
				checks = append(checks, name)
			}
		}
	}
	if deadlock && !c.DisableDeadlock {
		checks = append(checks, "deadlock")
	}
	if !slices.Equal(checks, c.Checks) {
		return nil, fmt.Errorf("%s: configuration checks %v differ from manifest %v", c.ID, checks, c.Checks)
	}
	return checks, nil
}
