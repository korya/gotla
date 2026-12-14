// Package adapter translates between pinned reference tools and run records.
package adapter

import (
	"fmt"

	"github.com/korya/gotla/internal/conformance/record"
)

// Prepare always supplies the configuration explicitly. The JRE path is only
// used for TLC. The three reference tools share model selection flags.
func Prepare(c record.Case, t record.Tool, java string) (record.Invocation, error) {
	in := record.Invocation{Path: t.Path, Workers: 1}
	switch t.Name {
	case "gotla":
		in.Args = []string{"check", c.Root + ".tla", "--config", c.Config, "--json", "--workers", "1"}
		if c.DisableDeadlock {
			in.Args = append(in.Args, "--no-deadlock")
		}
		return in, nil
	case "tlc":
		in.Path = java
		in.Args = []string{"-XX:+UseParallelGC", "-cp", t.Path, "tlc2.TLC"}
	case "manyan", "everystate":
	default:
		return in, fmt.Errorf("unknown checker %q", t.Name)
	}
	in.Args = append(in.Args, "-workers", "1")
	if c.DisableDeadlock {
		in.Args = append(in.Args, "-deadlock")
	}
	in.Args = append(in.Args, "-config", c.Config, c.Root)
	return in, nil
}
