package cli

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/korya/gotla/internal/app/check"
	"github.com/korya/gotla/internal/result"
)

func TestCLI(t *testing.T) {
	calls := 0
	var last result.Result
	c := CLI{Check: func(_ context.Context, req check.Request) result.Result {
		calls++
		if req.Root != "Root.tla" || req.Config != "Model.cfg" || !req.DisableDeadlock || !req.TemporalView {
			t.Fatal(req)
		}
		return result.Result{Outcome: "incomplete", Pending: []string{"X"}}
	}, Write: func(_ io.Writer, r result.Result, _ bool) error { last = r; return nil }}
	for _, args := range [][]string{nil, {"help", "foo"}, {"validate", "X.tla", "--config", "X.cfg"}, {"validate", "X.tla", "--temporal-view"}, {"check", "X.tla", "--temporal-view", "--temporal-view"}, {"check", "a", "b"}, {"check", "--config"}, {"check", "x", "--workers", "0"}, {"check", "x", "--json", "--json"}} {
		if c.Run(t.Context(), args, io.Discard, io.Discard) != 3 || calls != 0 {
			t.Fatal(args)
		}
	}
	args := []string{"check", "--json", "Root.tla", "--workers", "1", "--no-deadlock", "--temporal-view", "--config", "Model.cfg"}
	if c.Run(t.Context(), args, io.Discard, io.Discard) != 2 || calls != 1 || last.Outcome != "incomplete" || len(last.Pending) != 1 {
		t.Fatal(last)
	}
	c.Write = func(io.Writer, result.Result, bool) error { return io.ErrShortWrite }
	if c.Run(t.Context(), args, io.Discard, io.Discard) != 4 {
		t.Fatal("write failure lost")
	}
}

func TestOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := CLI{
		Check: func(ctx context.Context, req check.Request) result.Result {
			if req.Limit != 17 {
				t.Fatal(req.Limit)
			}
			return result.Result{Outcome: "pass", Exhaustive: true}
		},
		Create: func(path string, write func(io.Writer) error) error {
			if path != "result" {
				t.Fatal(path)
			}
			return io.ErrClosedPipe
		},
		Write: func(w io.Writer, r result.Result, machine bool) error {
			if r.Cause != "write" || r.Outcome != "execution-error" {
				t.Fatal(r)
			}
			_, err := io.WriteString(w, "write failed")
			return err
		},
	}
	args := []string{"check", "x", "--output", "result", "--max-states", "17"}
	if c.Run(t.Context(), args, &stdout, &stderr) != 4 || stdout.Len() != 0 || stderr.String() != "write failed" {
		t.Fatal(stdout.String(), stderr.String())
	}
	stderr.Reset()
	if c.Run(t.Context(), append(args, "--json"), &stdout, &stderr) != 4 || stderr.Len() != 0 || stdout.String() != "write failed" {
		t.Fatal(stdout.String(), stderr.String())
	}
	for _, bad := range [][]string{{"validate", "x", "--output", "x"}, {"check", "x", "--max-states", "1", "--max-states", "2"}, {"check", "x", "--output"}} {
		if _, err := parse(bad); err == "" {
			t.Fatal(bad)
		}
	}
}

func TestWriteErrorAfterEvent(t *testing.T) {
	var events result.Events
	if err := events.Append("42", 4); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	c := CLI{
		Check: func(context.Context, check.Request) result.Result {
			return result.Result{Outcome: "input-error", Events: &events}
		},
		WriteEvents: func(io.Writer, *result.Events) error { return io.ErrClosedPipe },
		Write:       func(io.Writer, result.Result, bool) error { t.Fatal("second delivery after failure"); return nil },
	}
	if c.Run(t.Context(), []string{"check", "A.tla"}, io.Discard, &stderr) != 4 || stderr.Len() == 0 {
		t.Fatal(stderr.String())
	}
}
