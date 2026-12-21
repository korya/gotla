package translate

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/translation"
)

const module = "---- MODULE M ----\n(* algorithm *)\n===="
const body = "VARIABLE x\nvars == <<x>>\nInit == x = 0\nNext == x'=1\nSpec == Init /\\ [][Next]_vars\n"

func operations(text string, save func(context.Context, []byte) error) Operations {
	return Operations{
		Open: func(_ context.Context, path string, _ bool) (*source.File, func(context.Context, []byte) error, *source.Error) {
			f, e := source.New(path, text)
			return f, save, e
		},
		Parse:     parser.Parse,
		Preflight: func(*syntax.Tree) error { return nil },
		Generate: func(_ context.Context, f *source.File) (*translation.Generation, *source.Error) {
			i := uint32(strings.Index(f.Text, "(* algorithm *)"))
			return &translation.Generation{Translation: &translation.Translation{Body: body}, Comment: f.At(i, i+15), Checksum: "abc"}, nil
		},
	}
}

func TestVerification(t *testing.T) {
	req := authoring.TranslationRequest{Request: authoring.Request{Path: "M.tla", Mode: authoring.Write}}
	var writes int
	op := operations(module, func(_ context.Context, data []byte) error {
		writes++
		if !strings.Contains(string(data), body) {
			t.Error("wrong body")
		}
		return nil
	})
	if r, e := op.Run(t.Context(), req); e != nil || !r.Changed || writes != 1 {
		t.Fatal(r, e, writes)
	}
	req.Replace = true
	for _, stage := range []string{"preflight", "generate", "syntax", "arity", "drift", "missing", "cancel", "save", "collision"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			writes = 0
			src := module
			if stage == "collision" {
				src = strings.Replace(src, "====", "Init == TRUE\n====", 1)
			}
			op := operations(src, func(context.Context, []byte) error { writes++; return errors.New("save failed") })
			gen := op.Generate
			calls := 0
			op.Generate = func(ctx context.Context, f *source.File) (*translation.Generation, *source.Error) {
				calls++
				g, e := gen(ctx, f)
				switch stage {
				case "arity":
					g.Actions = []translation.Action{{Name: "Next", Arity: 1, At: g.Comment}}
				case "syntax":
					g.Body = "X == (\n"
				case "generate":
					return nil, g.Comment.Error("syntax-error", "bad algorithm")
				case "missing":
					g.Body = "X == TRUE\n"
				case "cancel":
					cancel()
				case "drift":
					if calls == 2 {
						g.Body += "Y == TRUE\n"
					}
				}
				return g, e
			}
			if stage == "preflight" {
				op.Preflight = func(*syntax.Tree) error { return errors.New("ambiguous") }
			}
			r, e := op.Run(ctx, req)
			if e == nil || r.Preview != nil || r.Changed || (writes > 0) != (stage == "save") {
				t.Fatal(stage, r, e, writes)
			}
			if stage == "collision" && (e.Kind != "semantic-error" || e.Related == nil) {
				t.Fatal(e)
			}
			if stage == "cancel" && e.Kind != "cancelled" {
				t.Fatal(e)
			}
		})
	}
}

func BenchmarkTranslate(b *testing.B) {
	op := operations(module, nil)
	req := authoring.TranslationRequest{Request: authoring.Request{Path: "M.tla"}}
	for b.Loop() {
		if _, e := op.Run(b.Context(), req); e != nil {
			b.Fatal(e)
		}
	}
}
