package program

// Path describes the operand shapes selected by the optimizer. The zero
// value keeps ordinary evaluation, including for unplanned programs.
type Path uint8

const (
	Generic Path = iota
	FixedLocal
	CurrentLocal
	LiteralKey
	FixedKey
	LocalKey
	CompareLocals
	CompareFieldLiteral
	CompareFieldLocal
	CompareLookupLiteral
	CompareLookupEmptySet
	CompareLiteral
	FilterFields
	FilterRelation
)

// TestPath lets a Boolean context bypass construction of an intermediate
// Boolean Word. Value contexts for the same instruction remain unchanged.
type TestPath uint8

const (
	GeneralTest TestPath = iota
	CompareTest
	LookupMemberTest
	CallMemberTest
	CallTest
	LogicalTest
	ImplicationTest
)

// Input identifies a worker slot, including which state it belongs to.
type Input struct {
	Op   Op // Current, Candidate, After, Local or a live recursive Save
	Slot int
}

type ObjectInputs struct {
	Keys     [3]Input
	Count    int
	PairSlot int // one-based slot for equivalent closed choices in a single transition
}

// A prefix cannot read the innermost bound variable. Tail stays in order.
type GuardArm struct {
	Prefix, Tail []int
}

// Projection lists every external input to one pure expression in traversal
// order. A plan fixes both the slot kinds and the length for each site.
type Projection struct {
	Inputs [6]Input
	Count  int
}
