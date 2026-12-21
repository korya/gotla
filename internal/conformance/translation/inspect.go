// Package translation reads the pinned Java translator's output independently
// of the product scanner. It only handles the surveyed reference fixtures.
package translation

import (
	"fmt"
	"hash/crc32"
	"regexp"
	"strings"
)

var (
	marker = regexp.MustCompile("(?m)^[ \\t]*\\\\\\*+[ \\t]*(BEGIN|END)[ \\t]*TRANSLATION[^\\n]*(?:\\n|$)")
	pair   = regexp.MustCompile("chksum\\(pcal\\) = \"([0-9a-f]+)\" /\\\\ chksum\\(tla\\) = \"([0-9a-f]+)\"")
)

type Block struct {
	Before, Header, Body, Footer, After string
	Algorithm, Translation              string
}

// Extract requires exactly one ordered pair. Preserve whitespace inside the
// generated body, including trailing spaces used in Java's checksum.
func Extract(text string) (Block, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	matches := marker.FindAllStringSubmatchIndex(text, 3)
	if len(matches) != 2 || text[matches[0][2]:matches[0][3]] != "BEGIN" || text[matches[1][2]:matches[1][3]] != "END" {
		return Block{}, fmt.Errorf("expected one ordered translation marker pair")
	}
	a, b := matches[0], matches[1]
	out := Block{Before: text[:a[0]], Header: text[a[0]:a[1]], Body: text[a[1]:b[0]], Footer: text[b[0]:b[1]], After: text[b[1]:]}
	if m := pair.FindStringSubmatch(out.Header); m != nil {
		out.Algorithm, out.Translation = m[1], m[2]
	} else if strings.Contains(out.Header, "chksum") {
		return Block{}, fmt.Errorf("unrecognized reference checksums in %q", out.Header)
	}
	return out, nil
}

func Checksum(s string) string { return fmt.Sprintf("%x", crc32.ChecksumIEEE([]byte(s))) }

func (b Block) BodyChecksum() string {
	return Checksum(strings.ReplaceAll(b.Body, "\n", ""))
}

// ValidateFresh requires the two checksums that Java adds on insertion.
// Repetition and raw AST comparisons are separate observations.
func (b Block) ValidateFresh() error {
	if b.Algorithm == "" || b.Translation == "" || strings.TrimSpace(b.Body) == "" {
		return fmt.Errorf("missing fresh output or checksums")
	}
	if actual := b.BodyChecksum(); actual != b.Translation {
		return fmt.Errorf("body checksum %s, marker says %s", actual, b.Translation)
	}
	return nil
}

// RawTree excludes the wrapper written by -writeAST. The printed tree is
// captured before conflict resolution and can differ from the tree Java hashes.
func RawTree(module string) (string, error) {
	module = strings.ReplaceAll(module, "\r\n", "\n")
	_, rest, found := strings.Cut(module, "\nast == \n")
	tree, closed := strings.CutSuffix(rest, "\n==========================\n")
	if !found || !closed || !strings.HasPrefix(tree, "[type") || !strings.HasSuffix(tree, "]") {
		return "", fmt.Errorf("malformed AST.tla")
	}
	return tree, nil
}
