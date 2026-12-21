package pluscal

import (
	"context"
	"strings"

	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/translation"
)

// Inspect records evidence before parsing TLA+. It never compiles a new
// translation. Discovery decides which of these modules are actually used.
func Inspect(ctx context.Context, f *source.File) ([]syntax.SavedTranslation, *source.Error) {
	if ctx.Err() != nil {
		return nil, f.At(0, 0).Error("cancelled", "translation inspection cancelled")
	}
	if !strings.Contains(f.Text, "--algorithm") && !strings.Contains(f.Text, "--fair") && !strings.Contains(f.Text, "TRANSLATION") {
		return nil, nil
	}
	tokens, e := scan.Scan(ctx, f, true)
	if e != nil && e.Kind == "cancelled" {
		return nil, e
	}
	// A lexical failure leaves a partial token stream. Preserve any complete
	// observations and let the normal parser report the original error.
	type pair struct {
		module              uint32
		comment, begin, end source.Span
		start               uint32
		before              uint32
	}
	var pairs []*pair
	var stack []uint32
	active := map[uint32]*pair{}
	var pos uint32
	for _, comment := range tokens.Comments {
		for ; pos < comment.Before; pos++ {
			word := tokens.Text(pos)
			if word == "MODULE" {
				stack = append(stack, pos+1)
			}
			if strings.HasPrefix(word, "====") && len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
		if len(stack) == 0 {
			continue
		}
		module := stack[len(stack)-1]
		at := f.At(comment.Start, comment.End)
		text := at.Text()
		p := active[module]
		switch syntax.Marker(text) {
		case syntax.BeginTranslation:
			if p == nil || p.begin.File != nil {
				p = &pair{module: module}
				active[module] = p
				pairs = append(pairs, p)
			}
			p.begin = at
			p.before = comment.Before
		case syntax.EndTranslation:
			if p != nil && p.begin.File != nil {
				if comment.Before > p.before {
					p.end = at
				}
				delete(active, module)
			}
		default:
			if !strings.HasPrefix(text, "(*") {
				continue
			}
			off := header(text)
			if off < 0 {
				continue
			}
			p = &pair{module: module, comment: at, start: at.Start + uint32(off)}
			pairs = append(pairs, p)
			active[module] = p
		}
	}
	var observations []syntax.SavedTranslation
	for _, p := range pairs {
		if ctx.Err() != nil {
			return nil, f.At(0, 0).Error("cancelled", "translation inspection cancelled")
		}
		n := syntax.SavedTranslation{Module: p.module, At: p.comment, Algorithm: "unverifiable", Body: "missing"}
		if p.end.File == nil && (e == nil || p.begin.File == nil) {
			if p.comment.File != nil {
				observations = append(observations, n)
			}
			continue
		}
		n.At = p.begin
		digest, body := translation.InspectChecksums(p.begin, p.end)
		n.Body = body
		if digest != "" && p.comment.File != nil {
			a, err := parseComment(ctx, tokens, p.comment, p.start)
			if err == nil {
				var b *Bound
				b, err = Bind(ctx, a)
				if err == nil {
					var got string
					got, err = AlgorithmChecksum(ctx, b)
					if err == nil {
						n.Algorithm = "mismatch"
						if strings.EqualFold(got, digest) {
							n.Algorithm = "match"
						}
					}
				}
			}
			if err != nil && err.Kind == "cancelled" {
				return nil, err
			}
		}
		observations = append(observations, n)
	}
	return observations, nil
}
