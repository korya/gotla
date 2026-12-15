package report

import (
	"encoding/json/jsontext"
	"io"
	"unicode/utf8"

	"github.com/korya/gotla/internal/result"
)

// QuotedSize counts the bytes produced by AppendQuote without copying the
// entire value. Split only at rune boundaries.
func QuotedSize(s string) int {
	var buf [1024]byte
	size := 2
	for len(s) > 0 {
		end := min(len(s), 128)
		for end < len(s) && end > 0 && !utf8.RuneStart(s[end]) {
			end--
		}
		if end == 0 {
			return result.MaxOutput + 1
		}
		q, _ := jsontext.AppendQuote(buf[:0], s[:end])
		size += len(q) - 2
		if size > result.MaxOutput {
			break
		}
		s = s[end:]
	}
	return size
}

func send(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}

func WriteEvents(w io.Writer, e *result.Events) error {
	if e.Empty() {
		return nil
	}
	if err := send(w, []byte("Model output:\n")); err != nil {
		return err
	}
	return e.Each(func(line []byte) error {
		if err := send(w, line); err != nil {
			return err
		}
		return send(w, []byte("\n"))
	})
}

func writeJSON(w io.Writer, data []byte, e *result.Events) error {
	if e.Empty() {
		return send(w, data)
	}
	if err := send(w, append(data[:len(data)-2], `,"values":[`...)); err != nil {
		return err
	}
	var b []byte
	err := e.Each(func(line []byte) error {
		if len(b) > 0 {
			b = append(b[:0], ',')
		}
		b, _ = jsontext.AppendQuote(b, line)
		return send(w, b)
	})
	if err != nil {
		return err
	}
	return send(w, []byte("]}\n"))
}
