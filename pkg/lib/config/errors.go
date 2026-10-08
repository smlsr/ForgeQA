package config

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrInvalid is returned for an unknown kind, a body that is not a JSON
	// object, or an argument that is empty.
	ErrInvalid = errors.New("config: invalid argument")
	// ErrNotFound is returned for an unknown project or revision.
	ErrNotFound = errors.New("config: not found")
	// ErrNoRepo is returned by Sync when the project has no repository to read
	// or write.
	ErrNoRepo = errors.New("config: no repository configured")
)

// Violation is one place where a document breaks its schema.
type Violation struct {
	// Pointer is the RFC 6901 JSON pointer into the document, for example
	// /pipeline/planApproval. Empty is the document root.
	Pointer string `json:"pointer"`
	// Message says what is wrong there.
	Message string `json:"message"`
}

// ValidationError lists every violation of a document. It never carries a
// value from the document, only pointers and rule text.
type ValidationError struct {
	Kind       Kind
	Violations []Violation
}

// Error joins the violations as "<pointer>: <message>" lines.
func (e *ValidationError) Error() string {
	lines := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		ptr := v.Pointer
		if ptr == "" {
			ptr = "(root)"
		}
		lines[i] = ptr + ": " + v.Message
	}
	return fmt.Sprintf("config: %s is invalid: %s", e.Kind, strings.Join(lines, "; "))
}

// Has reports whether a violation sits at exactly pointer.
func (e *ValidationError) Has(pointer string) bool {
	for _, v := range e.Violations {
		if v.Pointer == pointer {
			return true
		}
	}
	return false
}
