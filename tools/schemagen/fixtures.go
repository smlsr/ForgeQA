package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// samplePatterns gives a matching string for every pattern used in the schemas.
var samplePatterns = map[string]string{
	`^AC-\d+$`:                 "AC-1",
	`^NFR-\d+$`:                "NFR-1",
	`^[0-9a-f]{64}$`:           strings.Repeat("a", 64),
	`^[a-z0-9]+(-[a-z0-9]+)*$`: "sample-key",
	`^\d+\.\d+\.\d+`:           "1.0.0",
	`^[0-9A-D*#]+$`:            "1",
}

// sampler builds the smallest document a schema accepts.
type sampler struct {
	defs map[string]any
	errs []string
}

func (s *sampler) value(node map[string]any) any {
	if ref, ok := node["$ref"].(string); ok {
		return s.value(s.defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any))
	}
	if enum, ok := node["enum"].([]any); ok && len(enum) > 0 {
		return enum[0]
	}
	switch node["type"] {
	case "object":
		out := map[string]any{}
		props, _ := node["properties"].(map[string]any)
		for _, name := range stringList(node["required"]) {
			out[name] = s.value(props[name].(map[string]any))
		}
		return out
	case "array":
		n := 0
		if m, ok := node["minItems"].(int64); ok {
			n = int(m)
		}
		items, _ := node["items"].(map[string]any)
		out := make([]any, n)
		for i := range out {
			out[i] = s.value(items)
		}
		return out
	case "string":
		if p, ok := node["pattern"].(string); ok {
			if v, found := samplePatterns[p]; found {
				return v
			}
			s.errs = append(s.errs, "no sample for pattern "+p)
		}
		if node["format"] == "date-time" {
			return "2026-01-01T00:00:00Z"
		}
		return "x"
	case "integer":
		if m, ok := number(node["minimum"]); ok {
			return int64(m)
		}
		return int64(0)
	case "number":
		if m, ok := number(node["minimum"]); ok {
			return m
		}
		return float64(0)
	case "boolean":
		return false
	}
	return map[string]any{}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func stringList(v any) []string {
	var out []string
	switch l := v.(type) {
	case []string:
		out = l
	case []any:
		for _, x := range l {
			out = append(out, x.(string))
		}
	}
	return out
}

// invalidate breaks a valid sample: drop the first required property, else set
// the first enum property to an undeclared value, else give a property a wrong type.
func invalidate(schema map[string]any, valid any) (any, error) {
	obj, ok := valid.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("root is not an object")
	}
	out := map[string]any{}
	for k, v := range obj {
		out[k] = v
	}
	if req := stringList(schema["required"]); len(req) > 0 {
		delete(out, req[0])
		return out, nil
	}
	props, _ := schema["properties"].(map[string]any)
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if _, ok := props[n].(map[string]any)["enum"]; ok {
			out[n] = "not-a-declared-value"
			return out, nil
		}
	}
	if len(names) > 0 {
		n := names[0]
		if props[n].(map[string]any)["type"] == "string" {
			out[n] = 12345
		} else {
			out[n] = "wrong-type"
		}
		return out, nil
	}
	return nil, fmt.Errorf("no property to break")
}

// WriteFixtures writes <dir>/valid/<file> and <dir>/invalid/<file> for every
// schema that lacks them and returns how many files it created. Existing files,
// including hand-written ones, are never touched.
func WriteFixtures(dir, schemasDir string, specs []common.SchemaSpec) (int, error) {
	created := 0
	for _, spec := range specs {
		raw, err := Generate(spec)
		if err != nil {
			return created, err
		}
		var schema map[string]any
		if err := json.Unmarshal(raw, &schema); err != nil {
			return created, err
		}
		s := &sampler{defs: asMap(schema["$defs"])}
		normalizeNumbers(schema)
		valid := s.value(schema)
		if len(s.errs) > 0 {
			return created, fmt.Errorf("%s: %s", spec.File, strings.Join(s.errs, "; "))
		}
		invalid, err := invalidate(schema, valid)
		if err != nil {
			return created, fmt.Errorf("%s: %w", spec.File, err)
		}
		for name, doc := range map[string]any{"valid": valid, "invalid": invalid} {
			path := filepath.Join(dir, name, spec.File)
			if _, err := os.Stat(path); err == nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return created, err
			}
			body, err := json.MarshalIndent(doc, "", "  ")
			if err != nil {
				return created, err
			}
			if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
				return created, err
			}
			created++
		}
	}
	return created, nil
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// normalizeNumbers converts the float64 numbers json.Unmarshal produced for
// whole-number constraints back to int64 so the sampler can read minItems.
func normalizeNumbers(v any) {
	switch n := v.(type) {
	case map[string]any:
		for k, x := range n {
			if f, ok := x.(float64); ok && f == float64(int64(f)) {
				n[k] = int64(f)
				continue
			}
			normalizeNumbers(x)
		}
	case []any:
		for i, x := range n {
			if f, ok := x.(float64); ok && f == float64(int64(f)) {
				n[i] = int64(f)
				continue
			}
			normalizeNumbers(x)
		}
	}
}
