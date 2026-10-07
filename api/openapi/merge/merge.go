// Package merge builds the one OpenAPI document that qa-api serves at
// /openapi.json from the four live files in api/openapi.
//
// The files are merged as raw YAML maps, because the extension files refer to
// components that live in forge-qa.yaml. The merged document is then loaded and
// validated with kin-openapi, so a broken reference, a duplicate operationId or
// an invalid schema fails the build. The normalisation mirrors
// packages/contracts/scripts/spec.mjs, so the Zod contracts and the served
// document come from the same text.
package merge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"gopkg.in/yaml.v3"
)

// Files is the merge order. An operation defined in two files is taken from the
// earlier one; a component defined differently in two files is an error.
var Files = []string{
	"forge-qa.yaml",
	"forge-qa-console.yaml",
	"forge-qa-manual.yaml",
	"forge-qa-ext.yaml",
}

// Methods are the HTTP methods of a path item, lower case.
var Methods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// operationKeys are the fields OpenAPI allows on an operation. The frozen
// extension file carries one operation with a stray key from an unquoted comma;
// like packages/contracts, the merge drops keys that are not in this set.
var operationKeys = map[string]bool{
	"operationId": true, "summary": true, "description": true, "tags": true, "parameters": true,
	"requestBody": true, "responses": true, "security": true, "deprecated": true, "servers": true,
	"callbacks": true, "externalDocs": true,
}

// Source is one input file.
type Source struct {
	Name string
	Data []byte
}

// Result is a merged and validated document.
type Result struct {
	// Doc is the merged document as plain maps, ready for json.Marshal.
	Doc map[string]any
	// JSON is Doc as indented JSON with a trailing newline. Keys are sorted, so
	// the same input always gives the same bytes.
	JSON []byte
	// Shadowed lists the operations that a later file repeated and the merge
	// ignored, as "METHOD /path (file)".
	Shadowed []string
}

// Operation is one method on one path of a merged document.
type Operation struct {
	Method      string
	Path        string
	OperationID string
}

// Sources reads the four files from root. The live file in api/openapi wins; a
// file that is not there yet is read from the frozen design baseline in
// FORGEQA/spec/openapi, as packages/contracts does.
func Sources(root string) ([]Source, error) {
	out := make([]Source, 0, len(Files))
	for _, name := range Files {
		var data []byte
		var err error
		for _, dir := range []string{filepath.Join(root, "api", "openapi"), filepath.Join(root, "FORGEQA", "spec", "openapi")} {
			data, err = os.ReadFile(filepath.Join(dir, name))
			if err == nil {
				break
			}
		}
		if err != nil {
			return nil, fmt.Errorf("openapi source %s: %w", name, err)
		}
		out = append(out, Source{Name: name, Data: data})
	}
	return out, nil
}

// Build merges the four files under root.
func Build(root string) (*Result, error) {
	srcs, err := Sources(root)
	if err != nil {
		return nil, err
	}
	return Merge(srcs)
}

// Merge merges srcs in order and validates the result with kin-openapi.
func Merge(srcs []Source) (*Result, error) {
	if len(srcs) == 0 {
		return nil, errors.New("openapi merge: no sources")
	}
	merged := map[string]any{
		"openapi":    "3.1.0",
		"info":       map[string]any{"title": "FORGE-QA API", "version": "1.0.0"},
		"servers":    []any{map[string]any{"url": "http://localhost:8080"}},
		"paths":      map[string]any{},
		"components": map[string]any{},
	}
	res := &Result{Doc: merged}
	paths := merged["paths"].(map[string]any)
	components := merged["components"].(map[string]any)

	for i, src := range srcs {
		doc, err := parseYAML(src)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			for _, key := range []string{"openapi", "info", "servers", "security"} {
				if v, ok := doc[key]; ok {
					merged[key] = v
				}
			}
		}
		srcPaths, _ := doc["paths"].(map[string]any)
		for route, rawItem := range srcPaths {
			item, _ := rawItem.(map[string]any)
			dst, _ := paths[route].(map[string]any)
			if dst == nil {
				dst = map[string]any{}
				paths[route] = dst
			}
			for key, value := range item {
				if _, exists := dst[key]; exists {
					if isMethod(key) && !reflect.DeepEqual(dst[key], value) {
						res.Shadowed = append(res.Shadowed, fmt.Sprintf("%s %s (%s)", strings.ToUpper(key), route, src.Name))
					}
					continue
				}
				dst[key] = value
			}
		}
		if err := mergeComponents(components, doc["components"], src.Name); err != nil {
			return nil, err
		}
	}
	sort.Strings(res.Shadowed)

	normalise(merged)
	if err := checkOperationIDs(merged); err != nil {
		return nil, err
	}
	if err := validate(merged); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(merged); err != nil {
		return nil, fmt.Errorf("openapi merge: encoding: %w", err)
	}
	res.JSON = buf.Bytes()
	return res, nil
}

// Operations lists every operation of a merged document, ordered by path and method.
func Operations(doc map[string]any) []Operation {
	var ops []Operation
	paths, _ := doc["paths"].(map[string]any)
	for route, rawItem := range paths {
		item, _ := rawItem.(map[string]any)
		for _, method := range Methods {
			op, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			id, _ := op["operationId"].(string)
			ops = append(ops, Operation{Method: strings.ToUpper(method), Path: route, OperationID: id})
		}
	}
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].Path != ops[j].Path {
			return ops[i].Path < ops[j].Path
		}
		return ops[i].Method < ops[j].Method
	})
	return ops
}

// Validate loads data as an OpenAPI document with kin-openapi and validates it.
// The library validates the 3.0 schema dialect, so a 3.1 nullable type
// ("type": [T, "null"]) is rewritten to "type": T with "nullable": true on a
// copy first; the document itself keeps 3.1.
func Validate(data []byte) error {
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("openapi: decode: %w", err)
	}
	legacy, err := json.Marshal(legacyNullable(doc))
	if err != nil {
		return fmt.Errorf("openapi: encode: %w", err)
	}
	loader := openapi3.NewLoader()
	parsed, err := loader.LoadFromData(legacy)
	if err != nil {
		return fmt.Errorf("openapi: load: %w", err)
	}
	if err := parsed.Validate(context.Background()); err != nil {
		return fmt.Errorf("openapi: validate: %w", err)
	}
	return nil
}

func validate(doc map[string]any) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("openapi merge: encoding: %w", err)
	}
	return Validate(data)
}

func isMethod(key string) bool {
	for _, m := range Methods {
		if m == key {
			return true
		}
	}
	return false
}

func parseYAML(src Source) (map[string]any, error) {
	var raw any
	if err := yaml.Unmarshal(src.Data, &raw); err != nil {
		return nil, fmt.Errorf("openapi source %s: %w", src.Name, err)
	}
	doc, ok := toJSONValue(raw).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("openapi source %s: the document is not a mapping", src.Name)
	}
	return doc, nil
}

// toJSONValue turns yaml.v3 output into values encoding/json accepts: mapping
// keys become strings, and an unquoted status code such as 200 stays "200".
func toJSONValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			t[k] = toJSONValue(e)
		}
		return t
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[fmt.Sprint(k)] = toJSONValue(e)
		}
		return out
	case []any:
		for i, e := range t {
			t[i] = toJSONValue(e)
		}
		return t
	default:
		return v
	}
}

func mergeComponents(dst map[string]any, src any, file string) error {
	kinds, _ := src.(map[string]any)
	for kind, rawEntries := range kinds {
		entries, _ := rawEntries.(map[string]any)
		out, _ := dst[kind].(map[string]any)
		if out == nil {
			out = map[string]any{}
			dst[kind] = out
		}
		for name, value := range entries {
			if existing, ok := out[name]; ok && !reflect.DeepEqual(existing, value) {
				return fmt.Errorf("openapi merge: %s: components.%s.%s conflicts with an earlier file", file, kind, name)
			}
			out[name] = value
		}
	}
	return nil
}

// normalise applies what the generators and kin-openapi need: string
// descriptions, items on arrays, an operationId on every operation and a
// declared parameter for every path template variable.
func normalise(doc map[string]any) {
	stringifyDescriptions(doc)
	completeArrays(doc)
	components, _ := doc["components"].(map[string]any)
	paths, _ := doc["paths"].(map[string]any)
	if responses, ok := components["responses"].(map[string]any); ok {
		for name, r := range responses {
			if resp, ok := r.(map[string]any); ok {
				cleanResponse(resp, name)
			}
		}
	}
	for route, rawItem := range paths {
		item, _ := rawItem.(map[string]any)
		for _, method := range Methods {
			op, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			if id, _ := op["operationId"].(string); id == "" {
				op["operationId"] = OperationName(method, route)
			}
			for key := range op {
				if !operationKeys[key] && !strings.HasPrefix(key, "x-") {
					delete(op, key)
				}
			}
			responses, _ := op["responses"].(map[string]any)
			for status, r := range responses {
				if resp, ok := r.(map[string]any); ok {
					cleanResponse(resp, status)
				}
			}
			declared := map[string]bool{}
			params, _ := op["parameters"].([]any)
			for _, p := range append(append([]any{}, asList(item["parameters"])...), params...) {
				if name, in := paramNameIn(p, components); in == "path" {
					declared[name] = true
				}
			}
			for _, name := range pathVars(route) {
				if !declared[name] {
					params = append(params, map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
				}
			}
			if len(params) > 0 {
				op["parameters"] = params
			}
		}
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func paramNameIn(p any, components map[string]any) (name, in string) {
	m, _ := p.(map[string]any)
	if ref, ok := m["$ref"].(string); ok {
		params, _ := components["parameters"].(map[string]any)
		target, _ := params[ref[strings.LastIndex(ref, "/")+1:]].(map[string]any)
		m = target
	}
	name, _ = m["name"].(string)
	in, _ = m["in"].(string)
	return name, in
}

var pathVarRe = regexp.MustCompile(`\{([^}]+)\}`)

func pathVars(route string) []string {
	var out []string
	for _, m := range pathVarRe.FindAllStringSubmatch(route, -1) {
		out = append(out, m[1])
	}
	return out
}

func stringifyDescriptions(node any) {
	switch t := node.(type) {
	case []any:
		for _, e := range t {
			stringifyDescriptions(e)
		}
	case map[string]any:
		if d, ok := t["description"]; ok {
			switch d.(type) {
			case string, map[string]any, []any:
			case nil:
				t["description"] = ""
			default:
				t["description"] = fmt.Sprint(d)
			}
		}
		for _, e := range t {
			stringifyDescriptions(e)
		}
	}
}

func completeArrays(node any) {
	switch t := node.(type) {
	case []any:
		for _, e := range t {
			completeArrays(e)
		}
	case map[string]any:
		if t["type"] == "array" {
			if _, ok := t["items"]; !ok {
				t["items"] = map[string]any{}
			}
		}
		for _, e := range t {
			completeArrays(e)
		}
	}
}

// OperationName is the operationId given to an operation that has none. It is
// the same name packages/contracts generates.
func OperationName(method, route string) string {
	var b strings.Builder
	b.WriteString(method)
	for _, seg := range strings.Split(route, "/") {
		if seg == "" || seg == "v1" {
			continue
		}
		if m := regexp.MustCompile(`^\{(.+)\}$`).FindStringSubmatch(seg); m != nil {
			b.WriteString("By" + pascal(m[1]))
			continue
		}
		b.WriteString(pascal(seg))
	}
	return b.String()
}

func pascal(s string) string {
	var b strings.Builder
	for _, part := range regexp.MustCompile(`[^A-Za-z0-9]+`).Split(s, -1) {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

func checkOperationIDs(doc map[string]any) error {
	seen := map[string]string{}
	var dups []string
	for _, op := range Operations(doc) {
		where := op.Method + " " + op.Path
		if prev, ok := seen[op.OperationID]; ok {
			dups = append(dups, fmt.Sprintf("operationId %s is used by %s and %s", op.OperationID, prev, where))
			continue
		}
		seen[op.OperationID] = where
	}
	if len(dups) > 0 {
		return fmt.Errorf("openapi merge: %s", strings.Join(dups, "; "))
	}
	return nil
}

func legacyNullable(node any) any {
	switch t := node.(type) {
	case []any:
		for i, e := range t {
			t[i] = legacyNullable(e)
		}
	case map[string]any:
		for k, e := range t {
			t[k] = legacyNullable(e)
		}
		if types, ok := t["type"].([]any); ok {
			var rest []any
			nullable := false
			for _, ty := range types {
				if ty == "null" {
					nullable = true
					continue
				}
				rest = append(rest, ty)
			}
			if nullable && len(rest) == 1 {
				t["type"] = rest[0]
				t["nullable"] = true
			}
		}
	}
	return node
}

var responseKeys = map[string]bool{"description": true, "headers": true, "content": true, "links": true, "$ref": true}

// cleanResponse drops the stray keys of a response and gives one without a
// description the status as its description.
func cleanResponse(resp map[string]any, fallback string) {
	for key := range resp {
		if !responseKeys[key] && !strings.HasPrefix(key, "x-") {
			delete(resp, key)
		}
	}
	if _, ref := resp["$ref"]; ref {
		return
	}
	if _, ok := resp["description"]; !ok {
		resp["description"] = fallback
	}
}
