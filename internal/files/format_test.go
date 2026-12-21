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
			_, save, e := OpenFormat(t.Context(), path, true)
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
