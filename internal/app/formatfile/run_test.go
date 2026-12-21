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

func TestFailureStages(t *testing.T) {
	for _, tc := range []struct{ stage, kind string }{
		{"mode", "arguments"}, {"open", "input-error"}, {"parse", "syntax-error"}, {"preflight", "unsupported"},
		{"first render", "execution-error"}, {"invalid bytes", "execution-error"}, {"second render", "execution-error"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			op := stub(func(context.Context, []byte) error { t.Fatal("saved after failure"); return nil })
			mode := authoring.Write
			switch tc.stage {
			case "mode":
				mode++
			case "open":
				op.Open = func(context.Context, string, bool) (*source.File, func(context.Context, []byte) error, *source.Error) {
					return nil, nil, &source.Error{Kind: "input-error"}
				}
			case "parse":
				op.Parse = func(context.Context, *source.File) (*syntax.Tree, *source.Error) {
					return nil, &source.Error{Kind: "syntax-error"}
				}
			case "preflight":
				op.Preflight = func(*syntax.Tree) error { return errors.New("ambiguous") }
			default:
				op.Render = func(_ context.Context, tree *syntax.Tree) ([]byte, error) {
					if tc.stage == "invalid bytes" {
						return []byte{0xff}, nil
					}
					if tc.stage == "second render" && tree.File.Text == "original" {
						return []byte("changed"), nil
					}
					return nil, errors.New("render failed")
				}
			}
			result, e := op.Run(t.Context(), authoring.Request{Mode: mode})
			if e == nil || e.Kind != tc.kind || result.Changed || len(result.Preview) > 0 {
				t.Fatal(result, e)
			}
		})
	}
}
