package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/korya/gotla/internal/source"
)

// OpenFormat binds replacement authority to a single snapshot. Check and
// preview never receive a writer. The existing Create contract is unchanged.
func OpenFormat(ctx context.Context, path string, write bool) (*source.File, func(context.Context, []byte) error, *source.Error) {
	if !write {
		f, e := Read(ctx, path)
		return f, nil, e
	}
	text, info, err := snapshot(path)
	if err != nil {
		kind := "execution-error"
		if errors.Is(err, os.ErrNotExist) {
			kind = "missing"
		}
		return nil, nil, &source.Error{Kind: kind, Message: err.Error()}
	}
	f, e := source.New(path, text)
	if e != nil {
		return nil, nil, e
	}
	return f, func(ctx context.Context, b []byte) error {
		return replace(ctx, path, info, text, b)
	}, nil
}

func snapshot(path string) (string, os.FileInfo, error) {
	entry, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if !entry.Mode().IsRegular() {
		return "", nil, errors.New("write requires a regular file, not a link or device")
	}
	f, err := openRegular(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	if !st.Mode().IsRegular() || !os.SameFile(entry, st) {
		return "", nil, errors.New("file changed while opening")
	}
	b, err := io.ReadAll(f)
	return string(b), st, err
}

func replace(ctx context.Context, path string, original os.FileInfo, text string, b []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gotla-format-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Chmod(original.Mode().Perm())
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}

	lock := path + ".gotla.lock"
	guard, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("acquire formatting lock: %w", err)
	}
	defer os.Remove(lock)
	if err = guard.Close(); err != nil {
		return err
	}
	now, st, err := snapshot(path)
	if err != nil {
		return err
	}
	if !os.SameFile(original, st) || st.Mode() != original.Mode() || text != now {
		return errors.New("source changed since formatting started")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
