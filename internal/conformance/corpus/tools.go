package corpus

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/korya/gotla/internal/conformance/record"
)

// VerifyTool checks the bytes again immediately before a reference launch.
// The TLC jar is data, not an executable.
func VerifyTool(t record.Tool) error {
	if t.Path == "" || t.SHA256 == "" {
		return fmt.Errorf("missing pin for %s", t.Name)
	}
	return check(t.Path, t.SHA256)
}

func check(path, hash string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if record.Digest(b) != hash {
		return fmt.Errorf("checksum mismatch: %s", path)
	}
	return nil
}

func download(path, url, hash string) error {
	if check(path, hash) == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "download-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	cmd := exec.Command("curl", "--fail", "--silent", "--show-error", "--location", "--retry", "2", "--max-time", "180", "-o", name, url)
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	if err = check(name, hash); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Install accepts the repository pins only. Private manifests never provide downloads.
func Install(base string, files map[string]record.File, tools []record.Tool) error {
	for n, f := range files {
		if f.URL != "" {
			if err := download(filepath.Join(base, "inputs", n), f.URL, f.SHA256); err != nil {
				return err
			}
		}
	}
	for _, t := range tools {
		dir := filepath.Join(base, "tools", t.SHA256)
		path := filepath.Join(dir, t.Path)
		if check(path, t.SHA256) == nil {
			continue
		}
		if t.Archive == "" {
			if err := download(path, t.URL, t.SHA256); err != nil {
				return err
			}
			continue
		}
		archive := filepath.Join(base, "tools", t.Name)
		if err := download(archive, t.URL, t.Archive); err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		if err := exec.Command("tar", "-xzf", archive, "-C", dir).Run(); err != nil {
			return err
		}
		if err := check(path, t.SHA256); err != nil {
			return err
		}
	}
	return nil
}

func Tools(base string, pins []record.Tool) map[string]record.Tool {
	tools := map[string]record.Tool{}
	for _, t := range pins {
		t.Path = filepath.Join(base, "tools", t.SHA256, t.Path)
		if check(t.Path, t.SHA256) != nil {
			t.Path = ""
		}
		tools[t.Name] = t
	}
	return tools
}
