// Package testcheck detects skipped tests and empty benchmark selections
// that would otherwise produce a successful go test exit.
package testcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

type Workload struct {
	Tests      []string
	Benchmarks map[string]string
}
type Registry map[string]Workload

func (r Registry) Validate(rules io.Reader) error {
	var roles map[string]struct{ Critical bool }
	if err := json.NewDecoder(rules).Decode(&roles); err != nil {
		return err
	}
	if len(r) == 0 {
		return errors.New("empty workload registry")
	}
	for name, role := range roles {
		w := r[name]
		if role.Critical && (len(w.Tests) == 0 || len(w.Benchmarks) == 0) {
			return fmt.Errorf("unregistered critical package: %s", name)
		}
	}
	for pkg, w := range r {
		if !roles[pkg].Critical {
			return fmt.Errorf("unclassified workload: %s", pkg)
		}
		for name, desc := range w.Benchmarks {
			if !strings.HasPrefix(name, "Benchmark") || strings.TrimSpace(desc) == "" {
				return fmt.Errorf("missing benchmark or workload for %s", pkg)
			}
		}
	}
	return nil
}

func measured(name, line string) bool {
	fields := strings.Fields(line)
	if len(fields) < 8 {
		return false
	}
	base, cpus, hasSuffix := strings.Cut(fields[0], "-")
	if base != name {
		return false
	}
	if hasSuffix {
		if n, err := strconv.Atoi(cpus); err != nil || n < 1 {
			return false
		}
	}
	if n, err := strconv.Atoi(fields[1]); err != nil || n < 1 {
		return false
	}
	units := map[string]bool{}
	for i := 2; i+1 < len(fields); i += 2 {
		v, err := strconv.ParseFloat(fields[i], 64)
		if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
		units[fields[i+1]] = true
	}
	return units["ns/op"] && units["B/op"] && units["allocs/op"]
}

func (r Registry) Check(events io.Reader, bench bool, log io.Writer) error {
	required := map[string]bool{}
	for pkg, w := range r {
		if bench {
			for name := range w.Benchmarks {
				required[pkg+"."+name] = true
			}
		} else {
			for _, name := range w.Tests {
				required[pkg+"."+name] = true
			}
		}
	}
	decoder := json.NewDecoder(events)
	// test2json can split one benchmark line across several output events.
	// Keep partial output separate by package, even if Test is absent.
	partial := map[string]string{}
	var failures []error
	for {
		var e struct{ Action, Package, Test, Output string }
		if err := decoder.Decode(&e); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		pkg := strings.TrimPrefix(e.Package, "github.com/korya/gotla/")
		key := pkg + "." + e.Test
		switch e.Action {
		case "output", "build-output":
			fmt.Fprint(log, e.Output)
			if bench && e.Action == "output" {
				text := partial[pkg] + e.Output
				for {
					line, tail, ok := strings.Cut(text, "\n")
					if !ok {
						partial[pkg] = line
						break
					}
					for name := range r[pkg].Benchmarks {
						if measured(name, line) {
							delete(required, pkg+"."+name)
						}
					}
					text = tail
				}
			}
		case "fail", "build-fail":
			failures = append(failures, fmt.Errorf("failed: %s", key))
		case "skip":
			parent, _, _ := strings.Cut(e.Test, "/")
			if required[pkg+"."+parent] {
				failures = append(failures, fmt.Errorf("skipped: %s", key))
			}
		}
		if !bench && e.Action == "pass" {
			delete(required, key)
		}
	}
	for key := range required {
		failures = append(failures, fmt.Errorf("missing result: %s", key))
	}
	return errors.Join(failures...)
}
