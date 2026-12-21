// Package record defines the data exchanged by the development tools.
// No reference types belong in the native checker.
package record

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

const Schema = 2

type File struct {
	SHA256  string
	URL     string   `json:",omitempty"`
	Imports []string `json:",omitempty"`
}

type Case struct {
	ID, Root, Config string
	Checks           []string
	Fairness         []string `json:",omitempty"`
	// Directives preserve the exact constants, substitutions and check policy.
	Directives                string `json:",omitempty"`
	DisableDeadlock, Workload bool
	Files                     map[string]File `json:",omitempty"`
}

func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Identity excludes labels, paths and URLs. Aliases must not count as workloads.
func (c Case) Identity() string {
	hashes := map[string]string{}
	for name, f := range c.Files {
		if name == c.Config {
			name = "@config"
		}
		hashes[name] = f.SHA256
	}
	b, _ := json.Marshal([]any{c.Root, hashes, c.DisableDeadlock})
	return Digest(b)
}

type Tool struct{ Name, Version, URL, Archive, Path, SHA256 string }
type Invocation struct {
	Path      string
	Args      []string
	Workers   int
	Interrupt bool `json:",omitempty"`
}
type Capture struct {
	Exit              int
	WallNS, PeakBytes int64
	CPUNS             int64  `json:",omitempty"` // Direct child user + system time. Older receipts omit this field.
	Failure           string `json:",omitempty"`
	Stdout, Stderr    string `json:"-"`
}

type State map[string]string
type Witness struct {
	States []State
	// Loop is the one-based target of the final edge, or zero for finite traces.
	Loop int
}
type Fact struct {
	Kind     string
	Property string   `json:",omitempty"`
	Count    int      `json:",omitempty"`
	Values   []string `json:",omitempty"`
}
type Observation struct {
	Fact
	Trace Witness `json:",omitzero"`
	// Aggregate lists checks in an exhaustively completed configuration.
	// Completed is reserved for individually identified outcomes.
	Aggregate          []string `json:",omitempty"`
	Completed, Pending []string
}
type Expectation struct {
	Fact
	Example     Witness         `json:",omitzero"`
	Differences map[string]Fact `json:",omitempty"`
}
type Trial struct {
	CaseID, Identity, Tool string
	Round                  int
	Command                Invocation
	Capture                Capture
	Observation            Observation
	Gap                    string `json:",omitempty"`
}
type Run struct {
	Version                                           int
	Mode, Suite, Started, Host, Go, Revision, Timeout string
	Environment                                       []string
	Tools                                             map[string]Tool
	Cases                                             []Case
	Expected                                          map[string]Expectation
	Trials                                            []Trial
	Pins                                              map[string]string `json:",omitempty"`
}

func (f Fact) Violation() bool {
	switch f.Kind {
	case "initial", "invariant", "action", "temporal", "deadlock":
		return true
	}
	return false
}

// Receipt pins the original ordered trial record and the exact streams that
// went into it. Retain its digest separately before regenerating any report.
type Receipt struct {
	Version            int
	ID, Source, Inputs string
	Streams            []Streams
}

type Streams struct {
	Trial, Stdout, Stderr string
}

// Translation is the optional saved-source evidence in a check result.
type Translation struct {
	File, Source, Algorithm, Body, Hint string
	Line, Column                        int
}

func (n Translation) Valid() bool {
	status := func(s string) bool { return s == "match" || s == "mismatch" || s == "unverifiable" }
	return n.File != "" && n.Line > 0 && n.Column > 0 && n.Hint != "" && (n.Source == "saved-tla" || n.Source == "not-run") &&
		status(n.Algorithm) && (status(n.Body) || n.Body == "missing" && n.Source == "not-run")
}
