// Package state defines the borrowed data shared between enumeration and search.
package state

import "github.com/korya/gotla/internal/value"

type ID uint32 // Zero denotes no predecessor.
type ActionID uint32

const Initial ActionID = 0

type View []value.Word

// Target borrows the destination of one pair evaluation. All copies
// report reads to the same flag, including reads through object keys.
type Target struct {
	row  View
	read *bool
}

// BorrowTarget accepts a nil flag when the caller needs no tracking.
func BorrowTarget(row View, read *bool) Target { return Target{row, read} }

func (t Target) Present() bool { return t.row != nil }

func (t Target) Read() View {
	if t.read != nil {
		*t.read = true
	}
	return t.row
}

// Emit may use the candidate only until it returns.
type Emit func(ActionID, View) error
