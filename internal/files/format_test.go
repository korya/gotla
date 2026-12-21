package files

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReplacement(t *testing.T) {
	for _, tc := range []string{"edited", "swapped", "permissions", "locked", "cancelled", "success", "removed"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "A.tla")
			write := func(path, text string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(path, "old")
			_, save, e := OpenSource(t.Context(), path, true)
			if e != nil {
				t.Fatal(e)
			}
			want := "old"
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch tc {
			case "edited":
				want = "other"
				write(path, want)
			case "swapped":
				write(path+".new", want)
				if err := os.Rename(path+".new", path); err != nil {
					t.Fatal(err)
				}
			case "permissions":
				if err := os.Chmod(path, 0400); err != nil {
					t.Fatal(err)
				}
			case "removed":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "locked":
				write(path+".gotla.lock", "busy")
			case "cancelled":
				cancel()
			case "success":
				want = "new"
			}
			err := save(ctx, []byte("new"))
			if (err == nil) != (tc == "success") {
				t.Fatal(err)
			}
			b, err := os.ReadFile(path)
			if tc == "removed" {
				if !os.IsNotExist(err) {
					t.Fatal(err)
				}
			} else if err != nil || string(b) != want {
				t.Fatal(err, string(b))
			}
			entries, _ := os.ReadDir(dir)
			for _, f := range entries {
				if f.Name() != "A.tla" && !(tc == "locked" && f.Name() == "A.tla.gotla.lock") {
					t.Fatal(f.Name())
				}
			}
		})
	}
}

func TestFormatAuthority(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "M.tla")
	if _, save, e := OpenSource(t.Context(), path, true); e == nil || e.Kind != "missing" || save != nil {
		t.Fatal("missing", e)
	}
	if _, save, e := OpenSource(t.Context(), dir, true); e == nil || e.Kind != "execution-error" || save != nil {
		t.Fatal("directory", e)
	}
	if err := os.WriteFile(path, []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, save, e := OpenSource(t.Context(), path, true); e == nil || save != nil {
		t.Fatal("invalid encoding", e)
	}
	if err := os.WriteFile(path, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if f, save, e := OpenSource(t.Context(), path, false); e != nil || save != nil || f.Text != "source" {
		t.Fatal("read-only", e)
	}
	_, save, e := OpenSource(t.Context(), path, true)
	if e != nil {
		t.Fatal(e)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := save(t.Context(), []byte("new")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
