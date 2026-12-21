package formatfile

import (
	"context"
	"errors"
	"testing"

	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func stub(save func(context.Context, []byte) error) Operations {
	return Operations{
		Open: func(context.Context, string, bool) (*source.File, func(context.Context, []byte) error, *source.Error) {
			f, _ := source.New("M", "original")
			return f, save, nil
		},
		Parse: func(_ context.Context, f *source.File) (*syntax.Tree, *source.Error) {
			if f.Text == "invalid" {
				return nil, &source.Error{Kind: "syntax-error"}
			}
			return &syntax.Tree{Tokens: syntax.Tokens{File: f}}, nil
		},
		Preflight: func(*syntax.Tree) error { return nil },
		Render:    func(_ context.Context, t *syntax.Tree) ([]byte, error) { return []byte(t.File.Text), nil },
		Compare: func(a, b *syntax.Tree) error {
			if b.File.Text == "regrouped" {
				return errors.New("grouping")
			}
			return nil
		},
	}
}

func TestGuard(t *testing.T) {
	for _, mode := range []authoring.Mode{authoring.Preview, authoring.Check, authoring.Write} {
		for _, output := range []string{"invalid", "regrouped", "oscillating", "unchanged", "changed", "cancel", "save error"} {
			calls, saves := 0, 0
			ctx, cancel := context.WithCancel(t.Context())
			op := stub(func(_ context.Context, b []byte) error {
				saves++
				if output == "save error" {
					return errors.New("disk")
				}
				return nil
			})
			op.Render = func(_ context.Context, tree *syntax.Tree) ([]byte, error) {
				calls++
				switch output {
				case "unchanged":
					return []byte(tree.File.Text), nil
				case "cancel":
					cancel()
				case "oscillating":
					if calls == 2 {
						return []byte("original"), nil
					}
				}
				return []byte(output), nil
			}
			result, e := op.Run(ctx, authoring.Request{Mode: mode})
			cancel()
			pass := output == "unchanged" || output == "changed" || output == "save error" && mode != authoring.Write
			if (e == nil) != pass || !pass && (result.Changed || len(result.Preview) != 0) || pass && calls != 2 || (saves != 0) != (mode == authoring.Write && (output == "changed" || output == "save error")) {
				t.Errorf("%v %s: %+v %v calls=%d saves=%d", mode, output, result, e, calls, saves)
			}
		}
	}
}

func BenchmarkGuard(b *testing.B) {
	op := stub(nil)
	ctx := b.Context()
	for b.Loop() {
		if _, e := op.Run(ctx, authoring.Request{}); e != nil {
			b.Fatal(e)
		}
	}
}
