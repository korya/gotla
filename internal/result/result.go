// Package result owns output data, independent of CLI flags and rendering.
package result

type Result struct {
	Version   int      `json:"version"`
	Outcome   string   `json:"outcome"`
	Kind      string   `json:"kind,omitempty"`
	Cause     string   `json:"cause,omitempty"`
	Message   string   `json:"message,omitempty"`
	Property  string   `json:"property,omitempty"`
	File      string   `json:"file,omitempty"`
	Line      int      `json:"line,omitempty"`
	Column    int      `json:"column,omitempty"`
	Pending   []string `json:"pending"`
	Completed []string `json:"completed"`
}
