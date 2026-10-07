package common

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

// Timestamp is a time.Time that always marshals as RFC 3339 in UTC with
// nanosecond precision trimmed of trailing zeros, and always unmarshals to UTC.
type Timestamp struct{ time.Time }

// Now returns the current instant as a Timestamp in UTC.
func Now() Timestamp { return Timestamp{time.Now().UTC()} }

// NewTimestamp wraps t, converting it to UTC.
func NewTimestamp(t time.Time) Timestamp { return Timestamp{t.UTC()} }

// MarshalJSON writes the instant as an RFC 3339 UTC string.
func (t Timestamp) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.UTC().Format(time.RFC3339Nano))
}

// UnmarshalJSON reads an RFC 3339 string with any offset and stores it in UTC.
func (t *Timestamp) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return &json.UnmarshalTypeError{Value: "non-string", Type: reflect.TypeFor[Timestamp]()}
	}
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return fmt.Errorf("invalid timestamp %q: expected RFC 3339", s)
	}
	t.Time = parsed.UTC()
	return nil
}
