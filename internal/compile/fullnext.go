package compile

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// A generated successor satisfies one branch of Next. Testing Next on
// that pair can still diagnose an incompatible equality in an earlier
// branch (for example x'=1 \/ x'=TRUE). Require a consistent top-level
// kind for every assignment, including Init and unselected branches.
// Keep the ordinary evaluator for unknown shapes.
func uniformAssignments(code *p.Program, end int) bool {
	kinds := make([]value.Kind, len(code.Variables))
	known := make([]bool, len(kinds))
	for _, step := range code.Flow[code.Init:end] {
		if step.Op != p.Bind {
			continue
		}
		rhs := code.Code[step.B]
		var kind value.Kind
		switch rhs.Op {
		case p.Current:
			if rhs.A != step.A {
				return false
			}
			continue
		case p.Literal:
			kind = value.KindOf(rhs.Value)
		case p.Tuple, p.Function, p.Record, p.Update:
			kind = value.Mapping
		case p.Not:
			kind = value.Boolean
		case p.Add, p.Sub, p.Mul, p.Mod:
			kind = value.Number
		default:
			return false
		}
		if known[step.A] && kinds[step.A] != kind {
			return false
		}
		known[step.A], kinds[step.A] = true, kind
	}
	return true
}
