package program

// Comparisons records facts lost when the evaluator canonicalizes values.
// Code and Flow are separate address spaces. The facts never enter a
// fingerprint, a serialized value or a state key.
type Comparisons struct {
	Ordered []BoundOrder   // indexed by bound group for images and choices
	Ranks   map[string]int // TLC token order for normalized text searches
	Code    []*Shape
	Mixed   []bool // indexed by comparison site
	Flow    map[int]Binding
	State   []*Shape
}

// An image can be searched in construction order or materialized as a
// canonical set. Only witnesses and effects always observe iteration.
type BoundOrder uint8

const (
	PoolOrder BoundOrder = iota
	ProbeOrder
	ObserveOrder
)

type Binding struct {
	Membership int // one plus the target slot of a generated Each/Bind pair
	Unchanged  bool
}

// Shape describes possible producers, independently of the current value.
// Nil means unknown. Only a proven tuple can be compared to characters.
// Parts are positional, even for nested tuples. Element describes a set.
type Shape struct {
	Tuple, Text, OtherMapping bool
	Parts                     []*Shape
	Element                   *Shape
	Order                     SetOrder
}

type SetOrder uint8

const (
	UnknownOrder SetOrder = iota
	Fresh
	Normalized
)

func (s *Shape) Part(j int) *Shape {
	if s == nil || j >= len(s.Parts) {
		return nil
	}
	return s.Parts[j]
}

func (s *Shape) Member() *Shape {
	if s == nil {
		return nil
	}
	return s.Element
}

func (s *Shape) IsTuple() bool { return s != nil && s.Tuple && !s.OtherMapping }

func (c *Program) Mixed(id int) bool {
	return c.Comparisons != nil && c.Comparisons.Mixed[id]
}

// MayCompare reports whether exact storage comparison could miss a mixed
// operand at some depth. Spend bounded work even on shared expression DAGs.
func MayCompare(l, r *Shape) bool {
	budget := 128
	return mayCompare(l, r, &budget)
}
func mayCompare(l, r *Shape, budget *int) bool {
	if l == nil {
		return r == nil || r.Text || r.Tuple || r.OtherMapping
	}
	if r == nil {
		return l.Text || l.Tuple || l.OtherMapping
	}
	if l.Text && (r.Tuple || r.OtherMapping) || r.Text && (l.Tuple || l.OtherMapping) {
		return true
	}
	if !l.Tuple || !r.Tuple {
		return false
	}
	if len(l.Parts) == 0 || len(r.Parts) == 0 {
		return true
	}
	for j := 0; j < min(len(l.Parts), len(r.Parts)); j++ {
		*budget--
		if *budget <= 0 || mayCompare(l.Parts[j], r.Parts[j], budget) {
			return true
		}
	}
	return false
}
