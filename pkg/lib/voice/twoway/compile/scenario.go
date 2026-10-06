package compile

// Languages names the language each party speaks.
type Languages struct {
	Caller string `json:"caller" yaml:"caller"`
	Agent  string `json:"agent" yaml:"agent"`
}

// Expectation is one thing a scenario wants proved on a call output.
//
// Source may be empty: the compiler then looks the location up in the
// registry. Name may be empty: the compiler derives a unique one. ValueType
// may be empty: it comes from the registry's field map, then from the
// operation and expected value. An expectation with no source and no registry
// match is unexpressible; Text names it in the report.
type Expectation struct {
	Name      string   `json:"name,omitempty" yaml:"name,omitempty"`
	Text      string   `json:"text,omitempty" yaml:"text,omitempty"`
	Source    string   `json:"source,omitempty" yaml:"source,omitempty"`
	Location  string   `json:"location,omitempty" yaml:"location,omitempty"`
	Operation string   `json:"operation,omitempty" yaml:"operation,omitempty"`
	ValueType string   `json:"valueType,omitempty" yaml:"valueType,omitempty"`
	Expected  string   `json:"expected,omitempty" yaml:"expected,omitempty"`
	ACIDs     []string `json:"acIds,omitempty" yaml:"acIds,omitempty"`
}

// Scenario is the compiler's input. It carries the native expectations of a
// voice scenario (the part the compiler maps onto twoway tests).
type Scenario struct {
	ID          string     `json:"id,omitempty" yaml:"id,omitempty"`
	Name        string     `json:"name" yaml:"name"`
	Description string     `json:"description,omitempty" yaml:"description,omitempty"`
	TicketKey   string     `json:"ticketKey,omitempty" yaml:"ticketKey,omitempty"`
	ACIDs       []string   `json:"acIds,omitempty" yaml:"acIds,omitempty"`
	Route       string     `json:"route,omitempty" yaml:"route,omitempty"`
	Languages   *Languages `json:"languages,omitempty" yaml:"languages,omitempty"`
	// NoBaseline leaves out the call-health tests Compile otherwise puts in
	// front of the expectations. Decompile sets it because the imported tests
	// already hold their own.
	NoBaseline   bool          `json:"noBaseline,omitempty" yaml:"noBaseline,omitempty"`
	Expectations []Expectation `json:"expectations" yaml:"expectations"`
}
