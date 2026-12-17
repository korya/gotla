package compatibility

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// StrictJSON prevents duplicate fields (including escaped spellings) from
// replacing earlier evidence during decoding into a struct.
func StrictJSON(data []byte, dst any) error {
	if !utf8.Valid(data) || !json.Valid(data) {
		return fmt.Errorf("invalid JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := unique(d, 0); err != nil {
		return err
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}
func unique(d *json.Decoder, depth int) error {
	if depth > 96 {
		return fmt.Errorf("JSON depth")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token == nil {
		return fmt.Errorf("unexpected JSON null")
	}
	switch token {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name := strings.ToUpper(key.(string))
			if seen[name] {
				return fmt.Errorf("duplicate JSON key")
			}
			seen[name] = true
			if err := unique(d, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for d.More() {
			if err := unique(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = d.Token()
	return err
}
