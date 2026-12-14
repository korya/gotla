// Package report renders prepared results, without running an operation.
package report

import (
	"encoding/json/jsontext"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/result"
)

func Write(w io.Writer, r result.Result, machine bool) error {
	if machine {
		data := encode(r)
		n, err := w.Write(data)
		if n != len(data) && err == nil {
			return io.ErrShortWrite
		}
		return err
	}
	var text string
	switch r.Outcome {
	case "validated":
		text = "Validated " + r.File
	case "incomplete":
		text = "Incomplete: " + r.Cause
		if len(r.Pending) > 0 {
			text += "\nPending: " + strings.Join(r.Pending, ", ")
		}
	default:
		text = r.Outcome + ": " + r.Message
	}
	_, e := fmt.Fprintln(w, text)
	return e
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
	add(`,"kind":`, r.Kind)
	add(`,"cause":`, r.Cause)
	add(`,"message":`, r.Message)
	add(`,"property":`, r.Property)
	add(`,"file":`, r.File)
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
	return append(b, '}', '\n')
}
