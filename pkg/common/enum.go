package common

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// enumString constrains the typed-string enums declared in this package.
type enumString interface{ ~string }

// parseEnum returns s as a member of values, or an error naming the type and the allowed set.
func parseEnum[T enumString](s string, values []T) (T, error) {
	v := T(s)
	if slices.Contains(values, v) {
		return v, nil
	}
	var zero T
	return zero, fmt.Errorf("invalid %s %q (allowed: %s)", reflect.TypeFor[T]().Name(), s, joinEnum(values))
}

// unmarshalEnum decodes a JSON string into dst and rejects values outside the set.
// The failure is a *json.UnmarshalTypeError so encoding/json adds the struct and
// field path (for example "Run.status") when the enum sits inside a struct.
func unmarshalEnum[T enumString](data []byte, dst *T, values []T) error {
	typ := reflect.TypeFor[T]()
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return &json.UnmarshalTypeError{Value: "non-string", Type: typ}
	}
	if !slices.Contains(values, T(s)) {
		return &json.UnmarshalTypeError{
			Value: fmt.Sprintf("string %q (allowed: %s)", s, joinEnum(values)),
			Type:  typ,
		}
	}
	*dst = T(s)
	return nil
}

func joinEnum[T enumString](values []T) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = string(v)
	}
	return strings.Join(parts, ", ")
}
