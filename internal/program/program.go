// Package program describes an immutable program. No instruction
// holds a reference to the module graph, resolver or compiler.
package program

import (
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

type Op uint8

const (
	Literal Op = iota
	Current
	Candidate
	Not
	Boolean
	And
	Or
	Add
	Mod
	Equal
	Less
	LessEqual
	Greater
	GreaterEqual
	After // read a variable in a supplied successor
	Local
	Save
	Fixed
	Recur
	IndexCall   // A indexes a function frame, B evaluates its key.
	LocalDomain // A is the whole function, B its key domain, Value the application flag.
	Scope
	Conditional
	Implies
	Equivalent
	NotEqual
	Sub
	Mul
	Div
	Exp
	Print
	PrintValue
	ToString
	Diameter
	GetRegister // Numeric TLCGet in startup assumptions.
	SetRegister // Numeric TLCSet in startup assumptions.
	Assert      // A must evaluate to TRUE. B supplies the diagnostic value.
	Set
	Tuple
	Record
	RecordSpace
	FunctionSpace
	Range
	Contains
	InNat
	InInt
	Subset
	Intersect
	Union
	Difference
	BigUnion
	Power
	Override // Left-biased function union.
	RandomElement
	Product
	Cartesian // Args[A:B] indexes the factors of a flat product of three or more sets.
	Domain
	Apply // Value 1 permits a checked single-key fallback for a small fixed table.
	Update
	Size
	IsFiniteSet
	IsFiniteSeq // IsFiniteSet(Seq(S)) evaluates S without constructing Seq(S).
	Probe       // A is the action entry for ENABLED, B selects the source state.
	InDomain    // A evaluates the candidate, B indexes DomainTests.
	InString    // Symbolic STRING domain. Never enumerate the set.
	InSequence  // A evaluates the candidate, B indexes SequenceTests.
	Length
	Append
	Concat
	Head
	Tail
	SubSeq    // Args[A:B] holds the sequence, first and last indices.
	SelectSeq // A evaluates the sequence, B the predicate with local slot Value (-1 in B if uncallable).
	ForAll
	Exists
	Choose
	Image
	Filter
	Function
	// Control instructions use A for a slot or jump target, B for an expression.
	Bind
	Guard
	Split
	Jump
	Emit
	TestEnabled
	Mark
	Each
	Branch
	Reset
	Compose // Left starts at the next instruction, A starts the right side, B resumes the caller.
	// Planned expressions. Field reads a literal key from local A.
	Field
	CachedCall
	DirectedPath
	UndirectedPath
	Forward // Evaluate A at its original source location.
	SortSeq // A is the sequence. B compares locals Value and Value+1 (-1 for a literal instead of an operator).
)

type Instr struct {
	Op                   Op
	Effect               bool // expression may produce model output
	Path                 Path
	Test                 TestPath
	TestSlot, ObjectSlot uint16 // one-based indices into the plan
	A, B                 int
	Value                value.Word
}

type Step struct {
	Name string
	At   source.Location
}

// A bound group assigns one value to each slot or destructures a tuple.
type Bound struct {
	Domain int   // Code index, or a symbolic domain for indexed functions
	Slots  []int // allocated after enclosing bindings and before the body (see eval.releaseBody)
	Tuple  bool
}
type Rule struct {
	Name string
	Expr int
}

type Frame struct {
	First, End, Body int
}

// IndexedFunction binds each requested key before evaluating the body.
type IndexedFunction struct {
	Frame
	Groups    []int // indices into Bounds
	Width     int   // length of the key before tuple destructuring
	Recursive bool
	Local     int // optional index of the application flag, after the whole value slot
	Table     int // optional Fixed instruction for a precomputed module constant
}

// DomainTest probes a set that cannot be enumerated. Finite operands
// are evaluated once per test and held in worker-local slots.
type DomainTest struct {
	Op         Op
	Expr, Slot int        // operand and local slot. InSequence uses Expr to index SequenceTests.
	Key        value.Word // field name inside a record space
	Parts      []DomainTest
	Order      []int // record field test order
}

// SequenceTest describes a membership predicate without constructing Seq(S).
// Depth counts nested Seq calls. Keys is a Code index for [D -> Seq(S)]
// or -1. Subset checks every member of a candidate set.
type SequenceTest struct {
	Depth, Keys int
	Subset      bool
	Element     int // Code index for a finite domain or one of the constants below
}

// Negative indices stand for non-enumerable element and key domains.
const (
	DomainNat = -1 - iota
	DomainInt
	DomainString
)

// Interval retains the unwrapped Range instruction and its proven endpoints.
type Interval struct {
	ID     int
	Lo, Hi int64
}

// FiniteFilter describes a total predicate over two integer fields or a
// function space. The original Filter remains executable for other uses.
type FiniteFilter struct {
	Space, Slot, Body int
	Ranges            [2]Interval   // fields in canonical order, or keys and values
	Keys              [2]value.Word // record fields
	Sum               Interval      // accepted record totals
	Ordered           bool          // nondecreasing function with a fixed sum
}

// Rendering is immutable. Identifier ranks never replace string IDs.
type Rendering struct {
	Retain, Ordered bool
	Ranks           map[string]int
}

// Program uses separate tapes for expressions (Code) and action control
// (Flow). Init and Next are entry points into Flow. Expression operands
// index Code, except variadic operations which reference a range in Args. Locations
// run parallel to Code. Step zero identifies seed generation.
type Program struct {
	Rendering   *Rendering
	Comparisons *Comparisons
	// Generators maps the instruction binding variable zero to the
	// matching fairness group. No compiler or syntax identities escape.
	Generators                                  map[int]Generator
	FiniteFilters                               map[int]FiniteFilter // keyed by Filter instruction
	TemporalView                                bool                 // allow temporal analysis on the configured VIEW graph
	Alias                                       *Alias
	DomainTests                                 []DomainTest
	View                                        []int // state slots used for search identity
	ComputedView                                *Rule
	ViewAt                                      source.Location
	Symmetry                                    []int // constant set expressions passed to Permutations
	ConstantsOnly                               bool  // evaluate assumptions and constant checks without generating states
	SequenceTests                               []SequenceTest
	TemporalDomains                             []*TemporalDomain // also validated on graph-free safety runs
	Temporal                                    *Temporal
	Calls                                       []Call
	Fixed                                       int
	Precompute                                  []int // effectful constant functions in declaration order
	Frames                                      []Frame
	Indexed                                     []IndexedFunction
	Variables, Strings, Checks                  []string
	Deadlock                                    string
	Locals                                      int
	Bounds                                      []Bound
	Composite, Effects, PostArgs                bool
	Actions, Constraints, ActionConstraints     []Rule
	Args                                        []int
	Flow                                        []Instr
	Code                                        []Instr
	Locations                                   []source.Location
	Init, Next                                  int
	Steps                                       []Step
	Assumptions, Constants, Initial, Invariants []Rule
	Postconditions                              []Rule
}

// Call describes a constant-level operator before inlining obscures the
// boundary between its arguments and body. Body starts at Start in Code.
type Call struct {
	Definition  int // nonzero only for definitions independent of an enclosing environment
	Site, Start int
	Args        []int
}

// InvariantMemo identifies one pure state invariant whose result depends
// only on a single state variable. Each worker owns the actual answers.
type InvariantMemo struct {
	Expr     int
	Variable int
}

// Plan owns a read-only view of the program. Rewrites keep instruction
// indices, frames, operands and source locations aligned with the original.
type Plan struct {
	Identity      []bool      // indexed functions returning their single checked key
	Witnesses     map[int]int // Each offset to first assignment after independent guards
	Generation    bool        // all expanded fairness facts could come from Next
	InvariantMemo *InvariantMemo
	Actions       map[int]ActionTable // indexed by the first Split of a disjoint group
	SubsetGuards  map[int]bool        // Each followed by an independent subset guard
	Program       *Program
	RecursiveMemo []bool // indexed function frames with overlapping recursive calls
	Functions     []int  // zero means no slot
	Slots         int
	Calls         map[int][]int
	Fields        bool
	DirectSets    bool
	Tests         [][2]int // up to two free local slots, -1 for absent
	Objects       []ObjectInputs
	PairSlots     int
	Guards        map[int][]GuardArm // indexed by existential expression

	InvariantClauses []InvariantClause
	FilterInputs     map[int]Projection
	ScopeInputs      map[int]Projection // tracked scalar calls, including recursive frames
	InvariantInputs  map[int]Projection
}

// InvariantClause retains the original rule for violation reports. Each
// bit corresponds to one state variable. Zero Reads requires a full check.
// For eligible two-key universals, Indexed[i] identifies mappings accessed
// through the i-th bound key.
type InvariantClause struct {
	Rule    Rule
	Expr    int
	Reads   uint64
	Indexed [2]uint64
}

// ScalarAction selects by the variable itself instead of an indexed lookup.
const ScalarAction = -1

// ActionTable selects one disjoint arm by its leading string guard.
// Scalar targets start at Mark. Indexed targets start at Reset.
type ActionTable struct {
	Variable, Slot int
	Targets        map[value.Word]int
}

// Alias is a display expression for a pair of consecutive trace states.
// A lowering error only affects the projection of a counterexample.
type Alias struct {
	Code  *Program
	Expr  int
	Error string
}
