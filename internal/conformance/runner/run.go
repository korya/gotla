// Package runner measures a direct child. Callers stage the model before Run.
package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/korya/gotla/internal/conformance/record"
)

// MaxLog caps each stdout or stderr stream during capture and offline review.
const MaxLog = 16 << 20

func Run(ctx context.Context, in record.Invocation, dir, logs string, env []string) (result record.Capture) {
	result.Exit = -1
	out, err := os.Create(filepath.Join(logs, "stdout"))
	if err != nil {
		result.Failure = err.Error()
		return
	}
	defer out.Close()
	stderr, err := os.Create(filepath.Join(logs, "stderr"))
	if err != nil {
		result.Failure = err.Error()
		return
	}
	defer stderr.Close()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	cmd := exec.CommandContext(ctx, in.Path, in.Args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, out, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				for _, f := range []*os.File{out, stderr} {
					if s, e := f.Stat(); e != nil || s.Size() > MaxLog {
						cancel(errors.New("output limit or stat failure"))
						return
					}
				}
			}
		}
	}()
	start := time.Now()
	if !in.Interrupt {
		err = cmd.Run()
	} else if err = cmd.Start(); err == nil {
		// Test graceful SIGINT separately from the hard deadline.
		delivered := make(chan error, 1)
		timer := time.AfterFunc(300*time.Millisecond, func() { delivered <- cmd.Process.Signal(os.Interrupt) })
		err = cmd.Wait()
		if timer.Stop() || <-delivered != nil {
			result.Failure = "checker exited before interrupt"
		}
	}
	result.WallNS = time.Since(start).Nanoseconds()
	cause := context.Cause(ctx)
	cancel(nil)
	<-done
	if state := cmd.ProcessState; state != nil {
		result.Exit = state.ExitCode()
		result.CPUNS = (state.UserTime() + state.SystemTime()).Nanoseconds()
		if u, ok := state.SysUsage().(*syscall.Rusage); ok {
			result.PeakBytes = int64(u.Maxrss)
			if runtime.GOOS == "linux" {
				result.PeakBytes *= 1024
			}
		}
	}
	switch {
	case cause != nil:
		result.Failure = cause.Error()
	case err != nil && result.Exit < 0:
		result.Failure = err.Error()
	}
	for _, f := range []*os.File{out, stderr} {
		s, e := f.Stat()
		if e != nil || s.Size() > MaxLog {
			result.Failure = "output limit or stat failure"
			_ = f.Truncate(MaxLog)
			continue
		}
		b, e := os.ReadFile(f.Name())
		if e != nil {
			result.Failure = fmt.Sprintf("read output: %v", e)
			continue
		}
		if f == out {
			result.Stdout = string(b)
		} else {
			result.Stderr = string(b)
		}
	}
	return
}
