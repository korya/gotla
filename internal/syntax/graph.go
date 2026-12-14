package syntax

// Unit separates the lexical module scope from the file containing it.
type Unit struct {
	Tree    *Tree
	Root    ID
	Parent  *Unit
	Imports map[ID]*Unit
	Nested  map[string]*Unit
}

type Graph struct {
	Root     *Unit
	Files    map[string]*Tree
	Standard map[string]bool
}
