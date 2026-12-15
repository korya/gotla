package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/record"
)

// A probe uses one model and has no release status. Never send its captures
// to the four-workload report writer.
func (s *session) probe(ctx context.Context, pins []record.Tool, start process) error {
	var c record.Case
	for _, x := range s.run.Cases {
		if x.ID == "Counter-Bounded" {
			c = x
		}
	}
	if c.ID == "" {
		return errors.New("missing Counter-Bounded fixture")
	}
	s.run.Cases = []record.Case{c}
	s.setup(pins)
	r := &s.run
	r.Timeout = s.timeout.String()
	dir, err := os.MkdirTemp(s.base, "probe-")
	if err != nil {
		return err
	}
	fmt.Println(dir)
	recordOne := func(name string, round int) error {
		trial, err := s.one(ctx, dir, c, name, round, start)
		if err != nil {
			return err
		}
		err = analyze(dir, *r, c, &trial)
		if err != nil {
			trial.Gap = err.Error()
		}
		r.Trials = append(r.Trials, trial)
		return errors.Join(err, write(filepath.Join(dir, "probe.json"), *r))
	}
	if err = recordOne("tlc", 1); err != nil {
		return fmt.Errorf("TLC reference: %w", err)
	}
	order := [2]string{"manyan", "gotla"}
	for round := 1; round <= 5; round++ {
		for _, name := range order {
			if err = recordOne(name, round); err != nil {
				return fmt.Errorf("%s round %d: %w", name, round, err)
			}
		}
		order[0], order[1] = order[1], order[0]
	}
	return summarizeProbe(*r, c, dir)
}

func summarizeProbe(r record.Run, c record.Case, dir string) error {
	series := map[string]compare.Series{}
	for _, name := range []string{"manyan", "gotla"} {
		x := compare.Summarize(r, c, name)
		if x.Gap != "" {
			return fmt.Errorf("%s: %s", name, x.Gap)
		}
		series[name] = x
		fmt.Printf("%s: %.3f ms, %d bytes peak RSS\n", name, float64(x.Median.WallNS)/1e6, x.Median.PeakBytes)
	}
	a, b := series["gotla"].Median, series["manyan"].Median
	fmt.Printf("Counter only, relative to Manyan: %.1f%% wall, %.1f%% RSS\nPlanning targets. %s\n", 100*float64(a.WallNS)/float64(b.WallNS), 100*float64(a.PeakBytes)/float64(b.PeakBytes), medianLimits)
	return write(filepath.Join(dir, "medians.json"), series)
}
