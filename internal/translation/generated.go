package translation

import "github.com/korya/gotla/internal/source"

// Translation holds the generated body only. Offsets in Mappings are byte
// ranges relative to Body. Inner clauses have more specific source locations.
type Translation struct {
	Body     string
	Mappings []Mapping
	Actions  []Action
}

// Action describes a control-flow block before its formula is rendered.
type Action struct {
	Name  string
	Arity int
	At    source.Span
}

type Mapping struct {
	Generated source.Range
	Original  source.Span
}

// Generation keeps metadata separate from the executable TLA+ body.
type Generation struct {
	*Translation
	Comment  source.Span
	Checksum string
}
