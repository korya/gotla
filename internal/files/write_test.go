package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type failingClose struct{ io.Writer }

func (failingClose) Close() error { return io.ErrClosedPipe }
func TestExclusive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out")
	put := func(w io.Writer) error { _, err := io.WriteString(w, "result"); return err }
	if err := writeAndClose(failingClose{io.Discard}, put); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if err := Create(path, func(w io.Writer) error { put(w); return io.ErrShortWrite }); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if err := Create(path, put); err != nil {
		t.Fatal(err)
	}
	alias := path + ".link"
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{path, alias, dir} {
		if err := Create(target, func(w io.Writer) error { _, err := io.WriteString(w, "overwrite"); return err }); err == nil {
			t.Fatal(target)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "result" {
		t.Fatal(string(b), err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}
