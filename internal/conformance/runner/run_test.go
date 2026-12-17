package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/record"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	in := record.Invocation{Path: "/bin/sh", Args: []string{"-c", "i=0; while [ $i -lt 20000 ]; do i=$((i+1)); done; echo out; echo err >&2; exit 13"}}
	r := Run(t.Context(), in, dir, dir, nil)
	if r.Exit != 13 || r.Stdout != "out\n" || r.Stderr != "err\n" || r.Failure != "" || r.PeakBytes <= 0 || r.CPUNS <= 0 || r.WallNS <= 0 {
		t.Fatalf("%+v", r)
	}
	in.Args = []string{"-c", "/bin/sleep 30"}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	r = Run(ctx, in, dir, dir, nil)
	if !strings.Contains(r.Failure, "deadline") || r.WallNS > int64(5*time.Second) {
		t.Fatal(r)
	}
	if Run(t.Context(), in, dir, filepath.Join(dir, "missing"), nil).Failure == "" {
		t.Fatal("write failed silently")
	}
	in.Path = filepath.Join(dir, "unknown")
	r = Run(t.Context(), in, dir, dir, os.Environ())
	if r.Failure == "" || r.Exit >= 0 {
		t.Fatal(r)
	}
}

func TestOutputLimit(t *testing.T) {
	dir := t.TempDir()
	// A child can exit before the periodic size check. Always check again at exit.
	in := record.Invocation{Path: "/bin/dd", Args: []string{"if=/dev/zero", "bs=1048576", "count=17"}}
	got := Run(t.Context(), in, dir, dir, nil)
	info, err := os.Stat(filepath.Join(dir, "stdout"))
	if !strings.Contains(got.Failure, "output limit") || err != nil || info.Size() != MaxLog {
		t.Fatalf("expected capped output, got %v %v %q", info, err, got.Failure)
	}
}
