// Package result owns output data, independent of CLI flags and rendering.
package result

type Translation struct {
	Hint      string `json:"hint"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	Algorithm string `json:"algorithm"`
	Body      string `json:"body"`
	Source    string `json:"source"`
}

type Result struct {
	Translations []Translation `json:"translations,omitempty"`
	Scope        string        `json:"scope,omitempty"`
	Events       *Events       `json:"-"`
	Exhaustive   bool          `json:"exhaustive"`
	Count        int           `json:"count"`
	Trace        *Trace        `json:"trace,omitempty"`
	Version      int           `json:"version"`
	Outcome      string        `json:"outcome"`
	Kind         string        `json:"kind,omitempty"`
	Cause        string        `json:"cause,omitempty"`
	Message      string        `json:"message,omitempty"`
	Property     string        `json:"property,omitempty"`
	File         string        `json:"file,omitempty"`
	Line         int           `json:"line,omitempty"`
	Column       int           `json:"column,omitempty"`
	Pending      []string      `json:"pending"`
	Completed    []string      `json:"completed"`
}

type Step struct {
	Action string `json:"action"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type Trace struct {
	ViewLoop    int                 `json:"viewLoop,omitempty"`
	Successors  []map[string]string `json:"successors,omitempty"`
	ClosingStep *Step               `json:"closingStep,omitempty"`
	Aliases     []map[string]string `json:"aliases,omitempty"`
	States      []map[string]string `json:"states"`
	Steps       []Step              `json:"steps"`
	Loop        int                 `json:"loop"`
}
