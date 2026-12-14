package record

// FrontFacts are reviewed independently of the product tree and model types.
type FrontFacts struct {
	Instance                        string            `json:",omitempty"`
	Substitutions                   map[string]string `json:",omitempty"`
	Identity                        string
	Error                           string `json:",omitempty"`
	Symbol                          SymbolFact
	ListSizes                       []int `json:",omitempty"`
	Settings, Behavior, Obligations []string
}

type SymbolFact struct {
	Name                       string
	Level, Arity, Line, Column int
}
