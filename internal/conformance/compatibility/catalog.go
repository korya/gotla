// Package compatibility compares public model pairs independently of the
// curated release suite. It never imports the candidate's language engine.
package compatibility

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/korya/gotla/internal/conformance/record"
)

type Catalog struct {
	Revision                     string
	Files, Libraries, Submodules map[string]string
}

type Pair struct {
	Module, Config, Expected, Workers string
	Gap                               string `json:",omitempty"`
}

func (p Pair) Key() string { return p.Module + "|" + p.Config }

type Inventory struct {
	Pairs                        []Pair
	Modules, Manifests           int
	Modes                        map[string]int
	Ignored, Unmatched, Excluded []string
}

type manifest struct {
	Modules []struct {
		Path   string
		Models []struct {
			Path, Result  string
			Mode, Workers json.RawMessage
		}
	}
}

func valid(name string) bool {
	return fs.ValidPath(name) && name != "." && strings.IndexFunc(name, unicode.IsControl) < 0 && !strings.ContainsAny(name, "|:\\")
}

func project(name string) string {
	parts := strings.SplitN(name, "/", 3)
	if len(parts) != 3 || parts[0] != "specifications" {
		return ""
	}
	return parts[0] + "/" + parts[1] + "/"
}

// Discover uses the declared root, never a same-stem filename guess.
func Discover(files map[string][]byte) (Inventory, error) {
	inv := Inventory{Modes: map[string]int{}}
	seen := map[string]bool{}
	declared := map[string]bool{}
	for _, line := range strings.Split(string(files[".ciignore"]), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			inv.Ignored = append(inv.Ignored, line)
		}
	}
	for name, data := range files {
		if !valid(name) {
			return inv, fmt.Errorf("unsafe input %q", name)
		}
		if path.Base(name) != "manifest.json" {
			continue
		}
		prefix := project(name)
		var m manifest
		if prefix == "" || json.Unmarshal(data, &m) != nil || m.Modules == nil {
			return inv, fmt.Errorf("invalid manifest %s", name)
		}
		inv.Manifests++
		for _, mod := range m.Modules {
			if !valid(mod.Path) || project(mod.Path) != prefix || !strings.HasSuffix(mod.Path, ".tla") || mod.Models == nil {
				return inv, fmt.Errorf("invalid module %q", mod.Path)
			}
			inv.Modules++
			declared[mod.Path] = true
			for _, cfg := range mod.Models {
				p := Pair{Module: mod.Path, Config: cfg.Path, Expected: cfg.Result, Workers: string(cfg.Workers)}
				if !valid(cfg.Path) || project(cfg.Path) != prefix || !strings.HasSuffix(cfg.Path, ".cfg") || seen[p.Key()] {
					return inv, fmt.Errorf("invalid or duplicate pair %s", p.Key())
				}
				seen[p.Key()] = true
				declared[p.Config] = true
				var mode string
				if json.Unmarshal(cfg.Mode, &mode) != nil {
					var sim struct {
						Simulate *struct{ TraceCount *float64 }
					}
					if json.Unmarshal(cfg.Mode, &sim) != nil || sim.Simulate == nil || sim.Simulate.TraceCount == nil {
						return inv, fmt.Errorf("invalid mode in %s", p.Key())
					}
					mode = "simulate"
				}
				inv.Modes[mode]++
				switch mode {
				case "simulate", "generate", "symbolic":
					inv.Excluded = append(inv.Excluded, mode+" "+p.Key())
				case "exhaustive search":
					for _, input := range []string{p.Module, p.Config} {
						if _, ok := files[input]; !ok {
							p.Gap = "missing " + input
						}
					}
					if path.Dir(p.Module) != path.Dir(p.Config) {
						p.Gap = "unreviewed configuration layout"
					}
					for other := range files {
						if path.Dir(other) == path.Dir(p.Module) && (path.Ext(other) == ".class" || path.Ext(other) == ".jar") {
							p.Gap = "external executable dependency"
						}
					}
					inv.Pairs = append(inv.Pairs, p)
				default:
					return inv, fmt.Errorf("unknown mode %q", mode)
				}
			}
		}
	}
	for name := range files {
		if (path.Ext(name) == ".tla" || path.Ext(name) == ".cfg") && !declared[name] {
			inv.Unmatched = append(inv.Unmatched, name)
		}
	}
	sort.Slice(inv.Pairs, func(i, j int) bool { return inv.Pairs[i].Key() < inv.Pairs[j].Key() })
	slices.Sort(inv.Excluded)
	slices.Sort(inv.Unmatched)
	return inv, nil
}

// Tree includes nested sources but never stages upstream scripts or classes.
// A local module takes precedence over a library of the same name.
func (p Pair) Tree(files, libs map[string][]byte) map[string][]byte {
	tree := map[string][]byte{}
	for name, b := range files {
		if strings.HasPrefix(name, project(p.Module)) && (path.Ext(name) == ".tla" || path.Ext(name) == ".cfg") {
			tree[name] = b
		}
	}
	for name, b := range libs {
		local := path.Join(path.Dir(p.Module), name)
		if _, ok := tree[local]; !ok {
			tree[local] = b
		}
	}
	return tree
}

func Load(root fs.FS, pins map[string]string, library bool) (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, hash := range pins {
		if !valid(name) || library && (path.Base(name) != name || path.Ext(name) != ".tla") {
			return nil, fmt.Errorf("invalid path %s", name)
		}
		b, err := fs.ReadFile(root, name)
		if err != nil {
			return nil, err
		}
		if record.Digest(b) != hash {
			return nil, fmt.Errorf("changed source %s", name)
		}
		files[name] = b
	}
	return files, nil
}
