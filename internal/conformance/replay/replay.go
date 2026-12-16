// Package replay checks small, hand-specified transition systems independently
// of the reference checker and its action labels.
package replay

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

type state = record.State

func single(states []state, key string, values ...string) bool {
	if len(states) != len(values) {
		return false
	}
	for i, s := range states {
		if len(s) != 1 || s[key] != values[i] {
			return false
		}
	}
	return true
}

func Check(c record.Case, o record.Observation) error {
	if !o.Violation() {
		return nil
	}
	w := o.Trace
	if len(w.States) == 0 || w.Loop < 0 || w.Loop > len(w.States) || (w.Loop != 0) != (o.Kind == "temporal") {
		return fmt.Errorf("%s: missing states or invalid loop", c.ID)
	}
	if !slices.Contains(c.Checks, o.Property) || !legal(c, o) {
		return fmt.Errorf("%s: invalid or unsupported %s witness for %s", c.ID, o.Kind, o.Property)
	}
	return nil
}

func legal(c record.Case, o record.Observation) bool {
	states := o.Trace.States
	switch c.Root {
	case "Counter":
		// Follow modulo three even when the last edge returns to a visited state.
		for i, s := range states {
			if len(s) != 1 || s["n"] != []string{"0", "1", "2"}[i%3] {
				return false
			}
		}
		switch o.Property {
		case "BelowTwo":
			return o.Kind == "invariant" && len(states) == 3
		case "NoWrap":
			return o.Kind == "action" && len(states) == 4
		}
	case "Seeds":
		return o.Kind == "invariant" && o.Property == "BelowTwo" && single(states, "n", "2")
	case "Clip":
		// The excluded successor still has to satisfy both checks.
		return single(states, "x", "0", "1") && ((o.Kind == "action" && o.Property == "Stay") || (o.Kind == "invariant" && o.Property == "Small"))
	case "Inner":
		return o.Kind == "invariant" && o.Property == "P" && single(states, "x", "FALSE")
	case "Terminal":
		return o.Kind == "deadlock" && o.Property == "deadlock" && !c.DisableDeadlock && single(states, "x", "FALSE", "TRUE")
	case "Mixed":
		switch o.Property {
		case "WrongStart":
			return o.Kind == "initial" && single(states, "x", "FALSE")
		case "WrongStep":
			return o.Kind == "action" && single(states, "x", "FALSE", "TRUE")
		case "Correct":
			return o.Kind == "temporal" && c.Config == "NoFair.cfg" && allFalse(states)
		}
	case "Quiet":
		return o.Kind == "temporal" && o.Property == "Progress" && allFalse(states)
	case "Switch":
		init := state{"pc": `"SetFlag"`, "flag": "FALSE"}
		if o.Kind == "temporal" && o.Property == "Termination" {
			for _, s := range states {
				if !maps.Equal(s, init) {
					return false
				}
			}
			return true
		}
		if o.Kind != "invariant" || o.Property != "NeverSet" || len(states) < 2 {
			return false
		}
		for _, s := range states[:len(states)-1] {
			if !maps.Equal(s, init) {
				return false
			}
		}
		return maps.Equal(states[len(states)-1], state{"pc": `"Done"`, "flag": "TRUE"})
	case "Actors":
		if o.Kind != "temporal" {
			return false
		}
		if o.Property == "Fair" && c.Config == "Property.cfg" {
			return unfairActor(o.Trace)
		}
		// The actor controls use the same clock and service transitions
		// as Progress. The number of identical Tick actions is immaterial.
		return o.Property == "Goal" && progress(c.Config, o.Trace)
	case "Progress":
		return o.Kind == "temporal" && o.Property == "ProgressMade" && progress(c.Config, o.Trace)
	}
	return false
}

// The checked property requires weak fairness of Tick and Serve under
// Base. Serve is continuously enabled until done, and Tick is always enabled.
// A closing step that undoes service or changes both variables is illegal.
func unfairActor(w record.Witness) bool {
	first := w.States[0]
	if first["turn"] != "TRUE" || first["done"] != "FALSE" {
		return false
	}
	tick, waiting := false, true
	for i, s := range w.States {
		if len(s) != 2 || (s["turn"] != "TRUE" && s["turn"] != "FALSE") || (s["done"] != "TRUE" && s["done"] != "FALSE") {
			return false
		}
		next := w.Loop - 1
		if i+1 < len(w.States) {
			next = i + 1
		}
		dst := w.States[next]
		toggled := s["turn"] != dst["turn"]
		if s["done"] != dst["done"] && (toggled || s["done"] == "TRUE") {
			return false
		}
		if i >= w.Loop-1 {
			tick = tick || toggled
			waiting = waiting && s["done"] == "FALSE"
		}
	}
	return !tick || waiting
}

func allFalse(states []state) bool {
	for _, s := range states {
		if !single([]state{s}, "x", "FALSE") {
			return false
		}
	}
	return true
}

// A violation of <>done never serves. While done stays false, changing turn
// is Tick and an unchanged pair is a legal stuttering step.
func progress(cfg string, w record.Witness) bool {
	if w.States[0]["turn"] != "TRUE" {
		return false
	}
	always := strings.HasSuffix(cfg, "TRUE.cfg")
	if !always && !strings.HasSuffix(cfg, "FALSE.cfg") {
		return false
	}
	tick, enabledAll, enabledSome := false, true, false
	for i, s := range w.States {
		if len(s) != 2 || s["done"] != "FALSE" || (s["turn"] != "TRUE" && s["turn"] != "FALSE") {
			return false
		}
		if i < w.Loop-1 {
			continue
		}
		j := i + 1
		if j == len(w.States) {
			j = w.Loop - 1
		}
		tick = tick || s["turn"] != w.States[j]["turn"]
		enabled := always || s["turn"] == "TRUE"
		enabledAll = enabledAll && enabled
		enabledSome = enabledSome || enabled
	}
	if !tick {
		return false
	} // WF(Tick) applies in every configuration.
	switch {
	case strings.HasPrefix(cfg, "Base"):
		return true
	case strings.HasPrefix(cfg, "Weak"):
		return !enabledAll
	case strings.HasPrefix(cfg, "Strong"):
		return !enabledSome
	}
	return false
}
