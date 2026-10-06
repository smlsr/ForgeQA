package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const (
	draft2020  = "https://json-schema.org/draft/2020-12/schema"
	idPrefix   = "https://forge-qa.example/schemas/"
	regenerate = "run `go run ./tools/schemagen` (make gen-schemas) and commit schemas/"
)

var (
	timeType      = reflect.TypeFor[time.Time]()
	timestampType = reflect.TypeFor[common.Timestamp]()
	rawType       = reflect.TypeFor[json.RawMessage]()
)

// generator builds one schema document from a Go type by reflection.
type generator struct {
	defs  map[string]any
	names map[string]reflect.Type
	errs  []error
}

// Generate renders the JSON Schema (draft 2020-12) for one spec as indented JSON with a trailing newline.
// Every property must carry a desc struct tag; a missing one is an error naming Type.Field.
func Generate(s common.SchemaSpec) ([]byte, error) {
	g := &generator{defs: map[string]any{}, names: map[string]reflect.Type{}}
	root := g.structSchema(s.Type)
	doc := map[string]any{
		"$schema":     draft2020,
		"$id":         idPrefix + s.File,
		"title":       s.Title,
		"description": s.Description,
	}
	for k, v := range root {
		doc[k] = v
	}
	if len(g.defs) > 0 {
		doc["$defs"] = g.defs
	}
	if len(g.errs) > 0 {
		return nil, fmt.Errorf("%s: %w", s.File, errors.Join(g.errs...))
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (g *generator) fail(format string, args ...any) {
	g.errs = append(g.errs, fmt.Errorf(format, args...))
}

func (g *generator) structSchema(t reflect.Type) map[string]any {
	props := map[string]any{}
	var required []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, omitEmpty, skip := jsonName(f)
		if skip {
			continue
		}
		desc := f.Tag.Get("desc")
		if strings.TrimSpace(desc) == "" {
			g.fail("%s.%s: missing desc tag (every property needs a description)", t.Name(), f.Name)
			continue
		}
		prop := g.typeSchema(f.Type, f)
		prop["description"] = desc
		props[name] = prop
		if !omitEmpty {
			required = append(required, name)
		}
	}
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func jsonName(f reflect.StructField) (name string, omitEmpty, skip bool) {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "", false, true
	}
	parts := strings.Split(tag, ",")
	name = parts[0]
	if name == "" {
		name = f.Name
	}
	return name, slices.Contains(parts[1:], "omitempty"), false
}

func (g *generator) typeSchema(t reflect.Type, f reflect.StructField) map[string]any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	out := g.baseSchema(t, f)
	g.applyConstraints(out, f)
	return out
}

func (g *generator) baseSchema(t reflect.Type, f reflect.StructField) map[string]any {
	switch {
	case t == timeType || t == timestampType:
		return map[string]any{"type": "string", "format": "date-time"}
	case t == rawType:
		return map[string]any{}
	}
	if values, ok := enumValues(t); ok {
		kind := "string"
		if t.Kind() != reflect.String {
			kind = "integer"
		}
		return map[string]any{"type": kind, "enum": values}
	}
	switch t.Kind() {
	case reflect.String:
		out := map[string]any{"type": "string"}
		if e := f.Tag.Get("enum"); e != "" {
			out["enum"] = strings.Split(e, ",")
		}
		return out
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		out := map[string]any{"type": "integer"}
		if e := f.Tag.Get("enum"); e != "" {
			var nums []any
			for _, p := range strings.Split(e, ",") {
				n, err := strconv.ParseInt(p, 10, 64)
				if err != nil {
					g.fail("%s: enum tag %q is not an integer list", f.Name, e)
					break
				}
				nums = append(nums, n)
			}
			out["enum"] = nums
		}
		return out
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Interface:
		return map[string]any{}
	case reflect.Slice, reflect.Array:
		return map[string]any{"type": "array", "items": g.itemSchema(t.Elem(), f)}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": g.itemSchema(t.Elem(), f)}
	case reflect.Struct:
		return map[string]any{"$ref": "#/$defs/" + g.define(t)}
	}
	g.fail("%s: unsupported type %s", f.Name, t)
	return map[string]any{}
}

// itemSchema is the schema of an array element or map value; constraint tags belong to the container.
func (g *generator) itemSchema(t reflect.Type, f reflect.StructField) map[string]any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return g.baseSchema(t, reflect.StructField{Name: f.Name})
}

func (g *generator) define(t reflect.Type) string {
	name := t.Name()
	if prev, ok := g.names[name]; ok {
		if prev != t {
			g.fail("two different types are both named %s", name)
		}
		return name
	}
	g.names[name] = t
	g.defs[name] = nil
	def := g.structSchema(t)
	def["title"] = name
	g.defs[name] = def
	return name
}

func enumValues(t reflect.Type) ([]any, bool) {
	m, ok := t.MethodByName("Values")
	if !ok || m.Type.NumIn() != 1 || m.Type.NumOut() != 1 || m.Type.Out(0).Kind() != reflect.Slice || m.Type.Out(0).Elem() != t {
		return nil, false
	}
	vals := m.Func.Call([]reflect.Value{reflect.Zero(t)})[0]
	out := make([]any, vals.Len())
	for i := range out {
		v := vals.Index(i)
		if v.Kind() == reflect.String {
			out[i] = v.String()
		} else {
			out[i] = v.Int()
		}
	}
	return out, true
}

func (g *generator) applyConstraints(out map[string]any, f reflect.StructField) {
	for _, c := range []struct {
		tag, key string
		number   bool
	}{
		{"pattern", "pattern", false},
		{"minLength", "minLength", true},
		{"maxLength", "maxLength", true},
		{"minItems", "minItems", true},
		{"maxItems", "maxItems", true},
		{"minimum", "minimum", true},
		{"maximum", "maximum", true},
	} {
		v := f.Tag.Get(c.tag)
		if v == "" {
			continue
		}
		if !c.number {
			out[c.key] = v
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			g.fail("%s: %s tag %q is not a number", f.Name, c.tag, v)
			continue
		}
		if n == float64(int64(n)) {
			out[c.key] = int64(n)
		} else {
			out[c.key] = n
		}
	}
}

// Drift compares the files in dir with a fresh generation and returns one line
// per missing, stale or unexpected schema file, each naming the file.
func Drift(dir string, specs []common.SchemaSpec) ([]string, error) {
	var drift []string
	want := map[string]bool{}
	for _, s := range specs {
		want[s.File] = true
		fresh, err := Generate(s)
		if err != nil {
			return nil, err
		}
		have, err := os.ReadFile(filepath.Join(dir, s.File))
		switch {
		case errors.Is(err, os.ErrNotExist):
			drift = append(drift, fmt.Sprintf("%s/%s: missing", filepath.Base(dir), s.File))
		case err != nil:
			return nil, err
		case !bytes.Equal(have, fresh):
			drift = append(drift, fmt.Sprintf("%s/%s: out of date", filepath.Base(dir), s.File))
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" && !want[e.Name()] {
			drift = append(drift, fmt.Sprintf("%s/%s: no Go type generates it", filepath.Base(dir), e.Name()))
		}
	}
	sort.Strings(drift)
	return drift, nil
}

// Write regenerates every schema file in dir.
func Write(dir string, specs []common.SchemaSpec) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, s := range specs {
		body, err := Generate(s)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, s.File), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}
