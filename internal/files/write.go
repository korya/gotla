package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Create publishes a complete result without ever opening an existing
// destination for writing. A hard link fails if the final name already
// exists, including a symlink. Only the private temporary name is removed.
func Create(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".gotla-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := writeAndClose(f, write); err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

func writeAndClose(w io.WriteCloser, write func(io.Writer) error) error {
	return errors.Join(write(w), w.Close())
}
