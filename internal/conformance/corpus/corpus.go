// Package corpus resolves only declared modules. No tool can modify the sources.
package corpus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/korya/gotla/internal/conformance/record"
)

const PublicCases = 36

type Manifest struct {
	Directory string
	Files     map[string]record.File
	Cases     []record.Case
	Expected  map[string]record.Expectation
}

func Read(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err = decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("unexpected data in %s", path)
	}
	return nil
}

var label = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]*$`)

// Resolve expands each root's dependency closure, including the selected
// configuration. Built-in modules belong to the pinned checker distribution.
func (m Manifest) Resolve() ([]record.Case, error) {
	seen := map[string]bool{}
	var cases []record.Case
	for _, c := range m.Cases {
		if !label.MatchString(c.ID) || !label.MatchString(c.Root) || filepath.Base(c.Config) != c.Config || filepath.Ext(c.Config) != ".cfg" || seen[c.ID] || m.Expected[c.ID].Kind == "" {
			return nil, fmt.Errorf("invalid, duplicate or unreviewed case %q", c.ID)
		}
		if c.Workload && len(c.Checks) == 0 {
			return nil, fmt.Errorf("%s: workload has no checks", c.ID)
		}
		seen[c.ID] = true
		c.Files = make(map[string]record.File)
		todo := []string{c.Root + ".tla", c.Config}
		for len(todo) > 0 {
			name := todo[0]
			todo = todo[1:]
			if _, ok := c.Files[name]; ok {
				continue
			}
			f, ok := m.Files[name]
			if !ok || filepath.Base(name) != name || len(f.SHA256) != 64 {
				return nil, fmt.Errorf("%s: missing or invalid dependency %q", c.ID, name)
			}
			c.Files[name] = f
			for _, dep := range f.Imports {
				if !slices.Contains([]string{"Naturals", "Integers", "TLC", "FiniteSets", "Sequences"}, dep) {
					todo = append(todo, dep+".tla")
				}
			}
		}
		if seen[c.Identity()] {
			return nil, fmt.Errorf("%s: duplicate workload", c.ID)
		}
		seen[c.Identity()] = true
		cases = append(cases, c)
	}
	if len(cases) == 0 || len(cases) != len(m.Expected) {
		return nil, fmt.Errorf("empty suite or unmatched expectations")
	}
	return cases, nil
}

// Configuration records all settings with the run so readers can check
// substitutions without a copy of the cache.
func Configuration(c record.Case, source, cache string) (string, error) {
	f := c.Files[c.Config]
	if f.URL != "" {
		source = filepath.Join(cache, "inputs")
	}
	b, err := os.ReadFile(filepath.Join(source, c.Config))
	if err != nil {
		return "", err
	}
	if record.Digest(b) != f.SHA256 {
		return "", fmt.Errorf("configuration changed: %s", c.ID)
	}
	return string(b), nil
}

// Stage checks source digests again after each run when dest is empty.
func Stage(c record.Case, source, cache, dest string) error {
	for name, f := range c.Files {
		dir := source
		if f.URL != "" {
			dir = filepath.Join(cache, "inputs")
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if record.Digest(data) != f.SHA256 {
			return fmt.Errorf("input changed: %s", name)
		}
		if dest != "" {
			if err = os.WriteFile(filepath.Join(dest, name), data, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}
