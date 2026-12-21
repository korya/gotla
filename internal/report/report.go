// Package report renders prepared results, without running an operation.
package report

import (
	"encoding/json/jsontext"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/result"
)

func Write(w io.Writer, r result.Result, machine bool) error {
	if machine {
		return writeJSON(w, encode(r), r.Events)
	}
	var text string
	switch r.Outcome {
	case "pass":
		text = fmt.Sprintf("Pass: %d distinct states", r.Count)
		if r.Message != "" {
			text += "\n" + r.Message
		}
		if len(r.Completed) > 0 {
			text += "\nCompleted: " + strings.Join(r.Completed, ", ")
		}
	case "violation":
		var b strings.Builder
		fmt.Fprintf(&b, "Violation: %s (%s)", r.Property, r.Kind)
		if r.Line > 0 {
			fmt.Fprintf(&b, " at %s:%d:%d", r.File, r.Line, r.Column)
		}
		if r.Message != "" {
			fmt.Fprintf(&b, "\n%s", r.Message)
		}
		writeFields := func(row map[string]string) {
			for j, k := range slices.Sorted(maps.Keys(row)) {
				if j != 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "%s = %s", k, row[k])
			}
		}
		for i, row := range r.Trace.States {
			step := r.Trace.Steps[i]
			fmt.Fprintf(&b, "\n%s at %s:%d:%d\nState %d: ", step.Action, step.File, step.Line, step.Column, i+1)
			writeFields(row)
			if r.Trace.Aliases != nil {
				b.WriteString("\nAlias: ")
				writeFields(r.Trace.Aliases[i])
			}
			if r.Trace.ViewLoop != 0 {
				next := i + 2
				if i+1 == len(r.Trace.States) {
					next = r.Trace.ViewLoop
					fmt.Fprintf(&b, "\nClosing action: %s", r.Trace.ClosingStep.Action)
				}
				fmt.Fprintf(&b, "\nSuccessor (same VIEW as state %d): ", next)
				writeFields(r.Trace.Successors[i])
			}
		}
		if loop := r.Trace.Loop; loop > 0 {
			if loop == len(r.Trace.States) {
				fmt.Fprintf(&b, "\nStutter forever at state %d", loop)
			} else {
				fmt.Fprintf(&b, "\nBack to state %d", loop)
			}
		}
		text = b.String()
	case "validated":
		text = "Validated " + r.File
	case "incomplete":
		text = "Incomplete: " + r.Cause
		if r.File != "" && r.Line > 0 {
			text += fmt.Sprintf(" at %s:%d:%d", r.File, r.Line, r.Column)
		}
		if len(r.Pending) > 0 {
			text += "\nPending: " + strings.Join(r.Pending, ", ")
		}
	default:
		text = r.Outcome + ": " + r.Message
	}
	if len(r.Translations) > 0 {
		var notes strings.Builder
		for _, n := range r.Translations {
			status := "Checked saved TLA+"
			if n.Source == "not-run" {
				status = "No model ran"
			}
			fmt.Fprintf(&notes, "\nPlusCal %s:%d:%d. %s. Algorithm checksum %s. Translation checksum %s. %s", n.File, n.Line, n.Column, status, n.Algorithm, n.Body, n.Hint)
		}
		text += notes.String()
	}
	data := text + "\n"
	n, err := io.WriteString(w, data)
	if n != len(data) && err == nil {
		return io.ErrShortWrite
	}
	if err != nil {
		return err
	}
	return WriteEvents(w, r.Events)
}

// Build the small fixed result schema directly. Generic reflective encoding
// consumes a significant part of the peak RSS budget on short-lived runs.
func encode(r result.Result) []byte {
	b := make([]byte, 0, 192)
	b = append(b, `{"version":`...)
	b = strconv.AppendInt(b, int64(r.Version), 10)
	add := func(key, value string) {
		if value == "" {
			return
		}
		b = append(b, key...)
		// Like encoding/json, replace invalid UTF-8 in OS error messages.
		b, _ = jsontext.AppendQuote(b, value)
	}
	add(`,"outcome":`, r.Outcome)
	add(`,"scope":`, r.Scope)
	add(`,"kind":`, r.Kind)
	add(`,"cause":`, r.Cause)
	add(`,"message":`, r.Message)
	add(`,"property":`, r.Property)
	add(`,"file":`, r.File)
	if len(r.Translations) > 0 {
		b = append(b, `,"translations":[`...)
		for i, n := range r.Translations {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, `{"line":`...)
			b = strconv.AppendInt(b, int64(n.Line), 10)
			b = append(b, `,"column":`...)
			b = strconv.AppendInt(b, int64(n.Column), 10)
			add(`,"file":`, n.File)
			add(`,"source":`, n.Source)
			add(`,"algorithm":`, n.Algorithm)
			add(`,"body":`, n.Body)
			add(`,"hint":`, n.Hint)
			b = append(b, '}')
		}
		b = append(b, ']')
	}
	if r.Line != 0 {
		b = append(b, `,"line":`...)
		b = strconv.AppendInt(b, int64(r.Line), 10)
	}
	if r.Column != 0 {
		b = append(b, `,"column":`...)
		b = strconv.AppendInt(b, int64(r.Column), 10)
	}
	list := func(key string, values []string) {
		b = append(b, key...)
		for i, v := range values {
			if i != 0 {
				b = append(b, ',')
			}
			b, _ = jsontext.AppendQuote(b, v)
		}
		b = append(b, ']')
	}
	list(`,"pending":[`, r.Pending)
	list(`,"completed":[`, r.Completed)
	if r.Exhaustive {
		b = append(b, `,"exhaustive":true,"count":`...)
		b = strconv.AppendInt(b, int64(r.Count), 10)
	}
	if tr := r.Trace; tr != nil {
		b = append(b, `,"trace":{"loop":`...)
		b = strconv.AppendInt(b, int64(tr.Loop), 10)
		b = append(b, `,"states":[`...)
		appendRows := func(rows []map[string]string) {
			for i, row := range rows {
				if i > 0 {
					b = append(b, ',')
				}
				b = append(b, '{')
				for j, k := range slices.Sorted(maps.Keys(row)) {
					if j != 0 {
						b = append(b, ',')
					}
					b, _ = jsontext.AppendQuote(b, k)
					b = append(b, ':')
					b, _ = jsontext.AppendQuote(b, row[k])
				}
				b = append(b, '}')
			}
		}
		appendRows(tr.States)
		if tr.Aliases != nil {
			b = append(b, `],"aliases":[`...)
			appendRows(tr.Aliases)
		}
		appendStep := func(step result.Step) {
			b = append(b, `{"action":`...)
			b, _ = jsontext.AppendQuote(b, step.Action)
			add(`,"file":`, step.File)
			b = append(b, `,"line":`...)
			b = strconv.AppendInt(b, int64(step.Line), 10)
			b = append(b, `,"column":`...)
			b = strconv.AppendInt(b, int64(step.Column), 10)
			b = append(b, '}')
		}
		if tr.ViewLoop != 0 {
			b = append(b, `],"viewLoop":`...)
			b = strconv.AppendInt(b, int64(tr.ViewLoop), 10)
			b = append(b, `,"closingStep":`...)
			appendStep(*tr.ClosingStep)
			b = append(b, `,"successors":[`...)
			appendRows(tr.Successors)
		}
		b = append(b, `],"steps":[`...)
		for i, step := range tr.Steps {
			if i != 0 {
				b = append(b, ',')
			}
			appendStep(step)
		}
		b = append(b, ']', '}')
	}
	return append(b, '}', '\n')
}
