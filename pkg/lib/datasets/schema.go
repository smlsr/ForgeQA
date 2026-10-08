package datasets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// DefaultRows is the row count of a table that does not name one.
const DefaultRows = 200

// MaxRows caps one table so a typo cannot fill the object store.
const MaxRows = 1_000_000

// Schema describes a synthetic dataset. Name is the dataset name; versions of
// one name share it.
type Schema struct {
	Name      string     `json:"name"`
	Locales   []string   `json:"locales,omitempty"`
	Tables    []Table    `json:"tables"`
	Relations []Relation `json:"relations,omitempty"`
}

// Table is one table. Rows is 0 for DefaultRows.
type Table struct {
	Name    string   `json:"name"`
	Rows    int      `json:"rows,omitempty"`
	Columns []Column `json:"columns"`
}

// Column is one column. Generator is one of uuid, name, email, phone, address,
// date, datetime, int, float, bool, enum, text, money, lorem, ref:<table.col>,
// template:'...' or weighted:[[value, weight], ...]. Type is optional and one of
// text, int, float, bool, date, datetime, uuid, numeric; it is inferred from the
// generator when empty.
//
// Values feeds enum. Min and Max bound int, float and money. From and To bound
// date and datetime (YYYY-MM-DD or RFC 3339). Pattern is a mask for the text
// generator: # digit, % digit 2-9, ? lowercase letter, @ uppercase letter,
// * lowercase letter or digit, \ escapes the next character.
type Column struct {
	Name      string   `json:"name"`
	Type      string   `json:"type,omitempty"`
	Generator string   `json:"generator,omitempty"`
	Unique    bool     `json:"unique,omitempty"`
	Nullable  bool     `json:"nullable,omitempty"`
	Pattern   string   `json:"pattern,omitempty"`
	Values    []any    `json:"values,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	From      string   `json:"from,omitempty"`
	To        string   `json:"to,omitempty"`
}

// Relation declares a foreign key: From and To are "table.column". It is the
// same as giving the From column the generator ref:<To>.
type Relation struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ParseSchema reads a schema from JSON. Unknown fields are an error, so a typo
// in a schema file is not silently ignored.
func ParseSchema(raw []byte) (Schema, error) {
	var s Schema
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Schema{}, &ValidationError{Issues: []Issue{{Code: CodeSchemaMalformed, Message: err.Error()}}}
	}
	if dec.More() {
		return Schema{}, &ValidationError{Issues: []Issue{{Code: CodeSchemaMalformed, Message: "trailing data after the schema"}}}
	}
	return s, nil
}

// SchemaFromMap converts the loosely typed schema the ports use.
func SchemaFromMap(m map[string]any) (Schema, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return Schema{}, &ValidationError{Issues: []Issue{{Code: CodeSchemaMalformed, Message: err.Error()}}}
	}
	return ParseSchema(raw)
}

// Map returns the schema as the loosely typed map the ports use.
func (s Schema) Map() (map[string]any, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// withDefaults returns a copy with the row count of every table filled in.
func (s Schema) withDefaults(defaultRows int) Schema {
	if defaultRows <= 0 {
		defaultRows = DefaultRows
	}
	out := s
	out.Tables = make([]Table, len(s.Tables))
	for i, t := range s.Tables {
		if t.Rows == 0 {
			t.Rows = defaultRows
		}
		out.Tables[i] = t
	}
	return out
}

// Hash is the SHA-256 of the schema in canonical JSON, with default row counts
// filled in. It changes when anything the generator reads changes.
func (s Schema) Hash() string {
	raw, err := json.Marshal(s.withDefaults(0))
	if err != nil {
		panic(fmt.Sprintf("datasets: schema is not JSON: %v", err))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
