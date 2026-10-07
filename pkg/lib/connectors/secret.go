package connectors

import "encoding/json"

// Secret holds a resolved secret value. It prints and marshals as a mask so a
// stray log line or error cannot leak it; Reveal is the only way out.
type Secret struct{ v string }

// NewSecret wraps v.
func NewSecret(v string) Secret { return Secret{v: v} }

// Reveal returns the plaintext. Call it where the header or request is built.
func (s Secret) Reveal() string { return s.v }

// Empty reports whether the secret has no value.
func (s Secret) Empty() bool { return s.v == "" }

// String returns a mask.
func (Secret) String() string { return "***" }

// GoString returns a mask for %#v.
func (Secret) GoString() string { return "connectors.Secret(***)" }

// MarshalJSON returns a mask.
func (Secret) MarshalJSON() ([]byte, error) { return json.Marshal("***") }

// MarshalText returns a mask.
func (Secret) MarshalText() ([]byte, error) { return []byte("***"), nil }
