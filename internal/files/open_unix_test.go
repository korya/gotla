//go:build unix

package files

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSpecialFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "target")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, e := OpenFormat(t.Context(), path, true); e == nil {
		t.Fatal("accepted FIFO")
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	if f, e := openRegular(path + ".link"); e == nil {
		f.Close()
		t.Fatal("followed link")
	}
}

func TestSwappedTarget(t *testing.T) {
	for _, kind := range []string{"fifo", "symlink", "directory"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "A.tla")
			if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			_, save, e := OpenFormat(t.Context(), path, true)
			if e != nil {
				t.Fatal(e)
			}
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			var err error
			switch kind {
			case "fifo":
				err = syscall.Mkfifo(path, 0600)
			case "symlink":
				err = os.Symlink(path+".old", path)
			case "directory":
				err = os.Mkdir(path, 0700)
			}
			if err != nil {
				t.Fatal(err)
			}
			if save(t.Context(), []byte("new")) == nil {
				t.Fatal("replaced special file")
			}
			if b, err := os.ReadFile(path + ".old"); err != nil || string(b) != "old" {
				t.Fatal("damaged original")
			}
			if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 2 {
				t.Fatal("leaked lock or temporary file")
			}
		})
	}
}
