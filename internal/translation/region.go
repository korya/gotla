// Package translation describes generated source and protected marker ranges.
package translation

import (
	"fmt"
	"hash/crc32"
	"regexp"
	"strings"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// Region describes exactly the bytes a translation can change. A missing
// block has an empty Edit span at the insertion point. The end marker,
// including its indentation, is always outside an existing Edit.
type Region struct {
	Edit, Body            source.Span
	AlgorithmCRC, BodyCRC source.Span
	EOL                   string
}

func (r Region) Present() bool { return r.Body.File != nil }

func BodyChecksum(text string) string {
	sum := crc32.NewIEEE()
	for line := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\r' || r == '\n' }) {
		sum.Write([]byte(line))
	}
	return fmt.Sprintf("%x", sum.Sum32())
}

var metadata = regexp.MustCompile("(?i:ch(?:ec)?ksum)\\((?i:p(?:lus)?cal|tla\\+?)\\)\\s*(?:=\\s*\"([0-9a-fA-F]{1,8})\"|\\\\in\\s+STRING)")
var checksumWord = regexp.MustCompile("(?i)ch(?:ec)?ksum")

func (r *Region) fields(header source.Span) *source.Error {
	text := header.Text()
	if !checksumWord.MatchString(text) {
		return nil
	}
	bad := func() *source.Error { return header.Error("syntax-error", "malformed translation checksum metadata") }
	_, tail, _ := strings.Cut(text, "TRANSLATION")
	tail = strings.TrimSpace(tail)
	if len(tail) < 2 || tail[0] != '(' || tail[len(tail)-1] != ')' {
		return bad()
	}
	parts := strings.Split(tail[1:len(tail)-1], "/\\")
	if len(parts) > 2 {
		return bad()
	}
	offset := strings.Index(text, tail) + 1
	seen := map[bool]bool{}
	for _, part := range parts {
		idx := metadata.FindStringSubmatchIndex(part)
		if idx == nil || strings.TrimSpace(part[:idx[0]]) != "" || strings.TrimSpace(part[idx[1]:]) != "" {
			return bad()
		}
		alg := strings.Contains(strings.ToLower(part), "(p")
		if seen[alg] {
			return bad()
		}
		seen[alg] = true
		if idx[2] >= 0 {
			pos := header.Start + uint32(offset)
			value := header.File.At(pos+uint32(idx[2]), pos+uint32(idx[3]))
			if alg {
				r.AlgorithmCRC = value
			} else {
				r.BodyCRC = value
			}
		}
		offset += len(part) + 2
	}
	return nil
}

func lineStart(text string, at uint32) uint32 {
	return uint32(strings.LastIndexAny(text[:at], "\r\n") + 1)
}

func newline(text string) string {
	switch {
	case strings.HasPrefix(text, "\r\n"):
		return "\r\n"
	case strings.HasPrefix(text, "\r"):
		return "\r"
	case strings.HasPrefix(text, "\n"):
		return "\n"
	}
	return ""
}

// Locate accepts only standalone markers between primary module declarations.
// Caller must pass the algorithm comment from the same source snapshot.
func Locate(t *syntax.Tree, comment source.Span) (Region, *source.Error) {
	var r Region
	f := t.File
	if comment.File != f || t.Ambiguous {
		return r, comment.Error("unsupported", "ambiguous translation boundaries")
	}
	var begin, end source.Span
	for _, c := range t.Comments {
		at := f.At(c.Start, c.End)
		k := syntax.Marker(at.Text())
		if k == syntax.NoMarker {
			continue
		}
		_, tail, _ := strings.Cut(at.Text(), "TRANSLATION")
		if c.Start < comment.End || c.End > t.PrimaryEnd() || strings.TrimSpace(f.Text[lineStart(f.Text, c.Start):c.Start]) != "" || len(tail) > 0 && tail[0] != ' ' && tail[0] != '\t' {
			return r, at.Error("unsupported", "unsafe translation marker location or spelling")
		}
		if k == syntax.BeginTranslation && begin.File == nil {
			begin = at
			continue
		}
		if k == syntax.EndTranslation && begin.File != nil && end.File == nil {
			end = at
			continue
		}
		return r, at.Error("unsupported", "expected one translation marker pair")
	}
	if begin.File == nil {
		if end.File != nil {
			return r, end.Error("unsupported", "missing beginning of translation")
		}
		pos := comment.End
		rest := f.Text[pos:]
		if n := strings.IndexAny(rest, "\r\n"); n >= 0 {
			r.EOL = newline(rest[n:])
			if strings.TrimSpace(rest[:n]) == "" || strings.HasPrefix(strings.TrimSpace(rest[:n]), "\\*") {
				pos += uint32(n)
			}
		}
		if r.EOL == "" {
			r.EOL = "\n"
		}
		r.Edit = f.At(pos, pos)
	} else {
		if end.File == nil {
			return r, begin.Error("unsupported", "missing end of translation")
		}
		if checksumWord.MatchString(end.Text()) {
			return r, end.Error("syntax-error", "unexpected checksum on end marker")
		}
		r.EOL = newline(f.Text[begin.End:])
		r.Body = f.At(begin.End+uint32(len(r.EOL)), lineStart(f.Text, end.Start))
		r.Edit = f.At(begin.Start, r.Body.End)
		if e := r.fields(begin); e != nil {
			return r, e
		}
	}
	for i := t.First(t.Root); i != 0; i = t.Next(i) {
		n := t.Nodes[i]
		start, stop := t.Items[n.First].Start, t.Items[n.End-1].End
		if start >= r.Edit.End || stop <= r.Edit.Start {
			continue
		}
		if start < r.Edit.Start || stop > r.Edit.End || n.Kind == syntax.Module || n.Kind == syntax.Extends {
			return r, r.Edit.Error("unsupported", "translation boundary crosses a declaration or nested module")
		}
	}
	return r, nil
}

func (r Region) Replacement(body, algorithm string) string {
	digest := BodyChecksum(body)
	if !r.Present() {
		return r.EOL + fmt.Sprintf("\\* BEGIN TRANSLATION (chksum(pcal) = \"%s\" /\\ chksum(tla) = \"%s\")", algorithm, digest) + r.EOL + body + "\\* END TRANSLATION"
	}
	// Patch values right to left so edits never shift an unprocessed span.
	header := r.Edit.File.Text[r.Edit.Start:r.Body.Start]
	patch := func(at source.Span, value string) {
		if at.File != nil {
			header = header[:at.Start-r.Edit.Start] + value + header[at.End-r.Edit.Start:]
		}
	}
	if r.AlgorithmCRC.Start > r.BodyCRC.Start {
		patch(r.AlgorithmCRC, algorithm)
		patch(r.BodyCRC, digest)
	} else {
		patch(r.BodyCRC, digest)
		patch(r.AlgorithmCRC, algorithm)
	}
	return header + body
}

// InspectChecksums is deliberately more tolerant than the writer. A damaged
// field must not prevent comparison of the other independent checksum.
func InspectChecksums(begin, end source.Span) (algorithm, body string) {
	text := begin.Text()
	_, tail, _ := strings.Cut(text, "TRANSLATION")
	tail = strings.TrimSpace(tail)
	if len(tail) < 2 || tail[0] != '(' || tail[len(tail)-1] != ')' {
		return "", "unverifiable"
	}
	var values [2]string
	var seen [2]bool
	for _, part := range strings.Split(tail[1:len(tail)-1], "/\\") {
		part = strings.TrimSpace(part)
		m := metadata.FindStringSubmatch(part)
		if m == nil || m[0] != part {
			continue
		}
		i := 0
		if strings.Contains(strings.ToLower(part), "(t") {
			i = 1
		}
		if seen[i] {
			values[i] = ""
		} else {
			values[i] = m[1]
		}
		seen[i] = true
	}
	body = "unverifiable"
	if values[1] != "" && end.File == begin.File {
		f := begin.File
		start := begin.End + uint32(len(newline(f.Text[begin.End:])))
		stop := lineStart(f.Text, end.Start)
		if start <= stop && strings.TrimSpace(f.Text[stop:end.Start]) == "" {
			body = "mismatch"
			if strings.EqualFold(BodyChecksum(f.Text[start:stop]), values[1]) {
				body = "match"
			}
		}
	}
	return values[0], body
}
