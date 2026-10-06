package twowaytemplate

type Template struct {
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	AudioFilename string        `json:"audioFilename"`
	AudioLength   int           `json:"audioLength"`  // in seconds
	AudioPackets  int           `json:"audioPackets"` // number of packets
	Tests         []*TwoWayTest `json:"tests"`
}

// TwoWayTest defines a single test case
type TwoWayTest struct {
	Name      string `json:"name"`      // Name of the test
	Source    string `json:"source"`    // "APP", "TRANSCRIPT", "STATS", "QA", "SCORE"
	Location  string `json:"location"`  // Path to the value
	ValueType string `json:"valueType"` // "int64", "int32", "int", "bool", "string", etc.
	Operation string `json:"operation"` // "ISNULL", "NOTNULL", "=", "!=", "<", ">", "<=", ">=", "Range", "RegexMatch", "Contains", "ContainsI", "ContainsAnyI", "NotContains", "NotContainsI"
	Expected  string `json:"expected"`  // Expected value(s)
}

// App represents the application state and metrics
type TemplateApp struct {
	TransactionID string
	Values        map[string]interface{}
}
