// Package ids creates and checks identifiers for every FORGE-QA row and event.
//
// New returns a monotonic ULID: 26 Crockford base32 characters, sortable by
// creation time, and strictly increasing within one process even inside the
// same millisecond. NewPrefixed adds a type prefix such as run_01H... so an id
// is recognisable in logs. Validate and ValidatePrefixed accept only the
// canonical upper-case form. All functions are safe for concurrent use.
package ids
