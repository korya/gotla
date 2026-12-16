// Package testbinary selects the executable for CLI scenario tests.
package testbinary

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Candidate uses the same pinned artifact throughout a qualification run.
// Ordinary tests build the package from source.
func Candidate(t *testing.T, pkg string) string {
	t.Helper()
	path, want := os.Getenv("GOTLA_CANDIDATE"), os.Getenv("GOTLA_CANDIDATE_SHA256")
	if path == "" && want == "" {
		path = filepath.Join(t.TempDir(), "gotla")
		if out, err := exec.Command("go", "build", "-o", path, pkg).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		return path
	}
	if !filepath.IsAbs(path) || want == "" {
		t.Fatal("provide an absolute GOTLA_CANDIDATE and GOTLA_CANDIDATE_SHA256 together")
	}
	check := func() {
		data, err := os.ReadFile(path)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != want {
			t.Fatal("candidate missing or SHA-256 mismatch")
		}
	}
	check()
	t.Cleanup(check)
	return path
}
