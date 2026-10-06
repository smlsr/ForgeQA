// Package policies embeds the FORGE-QA policy files so the Go engine and the
// standalone rego suite read the same bytes.
package policies

import _ "embed"

// Rego is policies/qa.rego.
//
//go:embed qa.rego
var Rego string

// Data is policies/data.json: the base command, git and glob lists.
//
//go:embed data.json
var Data []byte
