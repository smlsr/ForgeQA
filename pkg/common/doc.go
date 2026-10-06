// Package common holds the shared domain vocabulary of FORGE-QA: the Claims
// carried by an UnpackToken, every closed enum (stage ids, run status, verdict
// outcomes, test kinds, ...) and every struct that crosses a process boundary
// (tickets, runs, stage outputs, verdicts, bundles, skills, voice scenarios).
//
// JSON names are camelCase and match the OpenAPI component names. Enums are
// typed strings that expose Valid, Values and a Parse function and reject
// unknown values when decoded. IDs are ULID strings, money is int64 micros of
// a US dollar (field names end in UsdMicros), and every time is RFC 3339 in UTC.
//
// The package has no HTTP, database or bus dependency. The JSON Schemas under
// schemas/ are generated from these types by tools/schemagen; edit a type,
// run `go run ./tools/schemagen`, and commit the result.
package common
