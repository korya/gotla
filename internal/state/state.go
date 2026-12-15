// Package state defines the borrowed data shared between enumeration and search.
package state

import "github.com/korya/gotla/internal/value"

type ID uint32 // Zero denotes no predecessor.
type ActionID uint32

const Initial ActionID = 0

type View []value.Word

// Emit may use the candidate only until it returns.
type Emit func(ActionID, View) error
