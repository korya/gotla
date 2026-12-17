package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
	"github.com/korya/gotla/internal/conformance/runner"
)

func trialName(round int, id, tool string) string { return fmt.Sprintf("%02d-%s-%s", round, id, tool) }

func toolNames(r record.Run) []string {
	if _, ok := r.Tools["gotla"]; ok && r.Mode == "measure" {
		return append(slices.Clone(names), "gotla")
	}
	return names
}

func analyze(dir string, r record.Run, c record.Case, t *record.Trial) error {
	t.Observation, t.Gap = record.Observation{}, ""
	if t.Identity != c.Identity() {
		return errors.New("workload identity mismatch")
	}
	expected, err := adapter.Prepare(c, r.Tools[t.Tool], r.Tools["java"].Path)
	if err != nil {
		return err
	}
	if t.Command.Interrupt || r.Tools[t.Tool].Name != t.Tool || t.Command.Path != expected.Path || t.Command.Workers != expected.Workers || !slices.Equal(expected.Args, t.Command.Args) {
		return errors.New("unexpected invocation")
	}
	if t.Capture.Failure != "" {
		return errors.New(t.Capture.Failure)
	}
	raw, err := readCapture(dir, trialName(t.Round, c.ID, t.Tool), t.Capture)
	if err != nil {
		return err
	}
	t.Observation, err = adapter.Decode(c, t.Tool, raw)
	if err != nil {
		return err
	}
	if err = compare.Match(c, r.Expected[c.ID], t.Tool, t.Observation); err != nil {
		return err
	}
	return replay.Check(c, t.Observation)
}

func readCapture(dir, name string, raw record.Capture) (record.Capture, error) {
	path := filepath.Join(dir, name)
	out, err := readLog(filepath.Join(path, "stdout"))
	if err != nil {
		return raw, err
	}
	stderr, err := readLog(filepath.Join(path, "stderr"))
	if err != nil {
		return raw, err
	}
	raw.Stdout, raw.Stderr = string(out), string(stderr)
	return raw, nil
}

type report struct {
	Run         record.Run
	Series      []compare.Series   `json:",omitempty"`
	Performance string             `json:",omitempty"`
	Decisions   []compare.Decision `json:",omitempty"`
	Valid       int
	Gaps        []string
}

func regenerate(dir string) error {
	if err := external(dir); err != nil {
		return err
	}
	var results report
	if err := corpus.Read(filepath.Join(dir, "run.json"), &results.Run); err != nil {
		return err
	}
	if err := results.evaluate(dir); err != nil {
		return err
	}
	if err := write(filepath.Join(dir, "results.json"), results); err != nil {
		return err
	}
	summary := results.markdown()
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte(summary), 0600); err != nil {
		return err
	}
	fmt.Print(summary)
	if len(results.Gaps) > 0 {
		return errors.New("reference run has gaps, see report.md")
	}
	return nil
}

func (p *report) evaluate(dir string) error {
	r := &p.Run
	if r.Version != record.Schema && r.Version != 1 {
		return errors.New("unrecognized schema")
	}
	rounds, count := 2, corpus.PublicCases
	if r.Version == 1 {
		count = 30
	}
	if r.Suite == "full" {
		count += 2
	} else if r.Suite != "public" {
		return errors.New("unknown suite")
	}
	if r.Mode == "measure" && r.Suite == "full" {
		rounds, count = 5, 4
	} else if r.Mode != "verify" {
		return errors.New("unknown run mode")
	}
	if len(r.Cases) != count {
		return fmt.Errorf("incomplete suite: expected %d cases", count)
	}
	trials := map[string]*record.Trial{}
	for i := range r.Trials {
		t := &r.Trials[i]
		k := trialName(t.Round, t.CaseID, t.Tool)
		if trials[k] != nil {
			return fmt.Errorf("duplicate trial %s", k)
		}
		trials[k] = t
	}
	seen := map[string]bool{}
	for _, c := range r.Cases {
		if seen[c.Identity()] || seen[c.ID] || filepath.Base(c.ID) != c.ID || r.Expected[c.ID].Kind == "" {
			return fmt.Errorf("unknown or duplicate case %s", c.ID)
		}
		seen[c.Identity()], seen[c.ID] = true, true
		for _, name := range toolNames(*r) {
			for round := 1; round <= rounds; round++ {
				key := trialName(round, c.ID, name)
				t := trials[key]
				delete(trials, key)
				if t == nil {
					p.Gaps = append(p.Gaps, key+": missing trial")
					continue
				}
				if err := analyze(dir, *r, c, t); err != nil {
					t.Gap = err.Error()
					p.Gaps = append(p.Gaps, key+": "+t.Gap)
				} else {
					p.Valid++
				}
			}
			if r.Mode == "measure" {
				s := compare.Summarize(*r, c, name)
				p.Series = append(p.Series, s)
				if s.Gap != "" {
					p.Gaps = append(p.Gaps, c.ID+" "+name+": "+s.Gap)
				}
			}
		}
	}
	if r.Mode == "measure" {
		p.Performance = "pending"
	}
	if r.Pins != nil || len(toolNames(*r)) > len(names) {
		var err error
		p.Decisions, err = compare.Decide(*r, r.Pins)
		p.Performance = "pass"
		if err != nil {
			p.Performance = "fail"
			p.Gaps = append(p.Gaps, err.Error())
		}
	}
	if len(trials) > 0 {
		return errors.New("unexpected trials")
	}
	return nil
}

const medianLimits = "Median wall time may exceed Manyan's by at most the smaller of 25% and 2 s. Median peak RSS must stay at or below 2.5 times Manyan's median."

func (p report) markdown() string {
	r := p.Run
	var b strings.Builder
	fmt.Fprintf(&b, "# Reference %s\n\n%s · %s · %s · %s\n\n", r.Mode, r.Suite, r.Started, r.Host, r.Revision)
	fmt.Fprintf(&b, "Pinned builds include TLC %s (%s), Manyan %s and everystate %s. Each command requests one worker.\n\n",
		r.Tools["tlc"].Version, r.Tools["java"].Version, r.Tools["manyan"].Version, r.Tools["everystate"].Version)
	if r.Mode == "measure" {
		if candidate, ok := r.Tools["gotla"]; ok {
			fmt.Fprintf(&b, "Native candidate %s. Limits apply to each workload. %s See gaps below.\n\n", candidate.Version, medianLimits)
		} else {
			b.WriteString("Native gotla comparisons pending. No release decision.\n\n")
		}
		b.WriteString("| Workload | Tool | Valid | Median wall (ms) | Median peak (bytes) | Gap |\n| --- | --- | ---: | ---: | ---: | --- |\n")
		for _, s := range p.Series {
			if s.Gap != "" {
				fmt.Fprintf(&b, "| %s | %s | %d | - | - | %s |\n", s.CaseID, s.Tool, s.Valid, s.Gap)
			} else {
				fmt.Fprintf(&b, "| %s | %s | 5 | %.3f | %d | |\n", s.CaseID, s.Tool, float64(s.Median.WallNS)/1e6, s.Median.PeakBytes)
			}
		}
		if len(p.Decisions) > 0 {
			fmt.Fprintf(&b, "\nTLA-006 metrics only · %s\n\n| Workload | Wall time | Peak RSS |\n| --- | --- | --- |\n", p.Performance)
			for _, d := range p.Decisions {
				label := func(ok bool) string {
					if d.Gap != "" {
						return "gap"
					}
					if ok {
						return "pass"
					}
					return "fail"
				}
				fmt.Fprintf(&b, "| %s | %s | %s |\n", d.CaseID, label(d.WallOK), label(d.MemoryOK))
			}
		}
	} else {
		b.WriteString("| Case | TLC | Manyan | everystate |\n| --- | --- | --- | --- |\n")
		for _, c := range r.Cases {
			fmt.Fprintf(&b, "| %s ", c.ID)
			for _, name := range names {
				fmt.Fprintf(&b, "| %s ", status(r, c.ID, name))
			}
			b.WriteString("|\n")
		}
	}
	fmt.Fprintf(&b, "\n%d validated trials, %d gaps.\n", p.Valid, len(p.Gaps))
	for _, problem := range p.Gaps {
		fmt.Fprintf(&b, "\n- %s", problem)
	}
	return b.String() + "\n"
}

func status(r record.Run, id, tool string) string {
	valid := 0
	var fact record.Fact
	for _, t := range r.Trials {
		if t.CaseID == id && t.Tool == tool && t.Gap == "" {
			valid++
			fact = t.Observation.Fact
		}
	}
	if valid != 2 {
		return "gap"
	}
	s := fact.Kind
	if fact.Property != "" && fact.Property != s {
		s += " " + fact.Property
	}
	if fact.Count != 0 {
		if fact.Count == 1 {
			s += " (1 state)"
		} else {
			s += fmt.Sprintf(" (%d states)", fact.Count)
		}
	}
	if _, ok := r.Expected[id].Differences[tool]; ok {
		s += " (reviewed difference)"
	}
	return s
}

func readLog(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, runner.MaxLog+1))
	if len(data) > runner.MaxLog {
		return nil, errors.New("oversized capture")
	}
	return data, err
}
