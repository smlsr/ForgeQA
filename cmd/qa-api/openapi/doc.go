// Package openapi serves the merged OpenAPI document of qa-api (GET
// /openapi.json), the API reference page (GET /docs) and GET /v1/version, and
// holds the route coverage check that keeps the router, the OpenAPI files and
// the role table in pkg/lib/auth in step.
//
// openapi_gen.json is the merge of the four files in api/openapi, written by
// `go generate` and embedded at build time. A test compares it with a fresh
// merge, so a changed YAML file without regeneration fails.
package openapi

//go:generate go run ../../../api/openapi/merge/cmd/openapi-merge -root ../../..
