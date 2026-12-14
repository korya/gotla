package cli

import (
	"context"
	"io"
	"testing"

	"github.com/korya/gotla/internal/app/project"
	"github.com/korya/gotla/internal/model"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/source"
)

func TestCLI(t *testing.T) {
	calls := 0
	var last result.Result
	c := CLI{Check: func(_ context.Context, req project.Request) (*model.Model, *source.Error) {
		calls++
		if req.Root != "Root.tla" || req.Config != "Model.cfg" || !req.DisableDeadlock {
			t.Fatal(req)
		}
		return &model.Model{Checks: []string{"X"}}, nil
	}, Write: func(_ io.Writer, r result.Result, _ bool) error { last = r; return nil }}
	for _, args := range [][]string{nil, {"help", "foo"}, {"validate", "X.tla", "--config", "X.cfg"}, {"check", "a", "b"}, {"check", "--config"}, {"check", "x", "--workers", "0"}, {"check", "x", "--json", "--json"}} {
		if c.Run(t.Context(), args, io.Discard, io.Discard) != 3 || calls != 0 {
			t.Fatal(args)
		}
	}
	args := []string{"check", "--json", "Root.tla", "--workers", "1", "--no-deadlock", "--config", "Model.cfg"}
	if c.Run(t.Context(), args, io.Discard, io.Discard) != 2 || calls != 1 || last.Outcome != "incomplete" || len(last.Pending) != 1 {
		t.Fatal(last)
	}
	c.Write = func(io.Writer, result.Result, bool) error { return io.ErrShortWrite }
	if c.Run(t.Context(), args, io.Discard, io.Discard) != 4 {
		t.Fatal("write failure lost")
	}
}
