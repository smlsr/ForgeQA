package models

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"testing/fstest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas"
)

const (
	maxCachedSchemas = 256
	inlineSchemaFile = "request.json"
)

// jsonSchema is a schema a request asked for: inline JSON Schema text, or the
// name of an embedded schemas/<name>.json.
type jsonSchema struct {
	text string // schema document, for prompts and native modes
	// native is true for inline schemas: a named schema may $ref sibling files
	// that a provider cannot see.
	native bool
	check  func(doc []byte) error
}

type schemaCache struct {
	mu sync.Mutex
	m  map[string]*jsonSchema
}

// prepare returns the jsonSchema of raw, compiling an inline schema once.
func (c *schemaCache) prepare(raw string) (*jsonSchema, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: json schema is empty", ErrInvalid)
	}
	if !strings.HasPrefix(trimmed, "{") {
		return namedSchema(trimmed)
	}
	sum := sha256.Sum256([]byte(trimmed))
	key := hex.EncodeToString(sum[:])
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.m[key]; ok {
		return s, nil
	}
	v := jsonschema.New(fstest.MapFS{inlineSchemaFile: &fstest.MapFile{Data: []byte(trimmed)}})
	// Compile now so a broken schema is the caller's ErrInvalid, not a model retry.
	if err := v.Validate(inlineSchemaFile, []byte("null")); err != nil {
		var ve *jsonschema.ValidationError
		if !errors.As(err, &ve) {
			return nil, fmt.Errorf("%w: json schema does not compile: %v", ErrInvalid, err)
		}
	}
	s := &jsonSchema{text: trimmed, native: true, check: func(doc []byte) error { return v.Validate(inlineSchemaFile, doc) }}
	if c.m == nil || len(c.m) >= maxCachedSchemas {
		c.m = map[string]*jsonSchema{}
	}
	c.m[key] = s
	return s, nil
}

func namedSchema(name string) (*jsonSchema, error) {
	file := strings.TrimPrefix(name, "schemas/")
	if !strings.HasSuffix(file, ".json") {
		file += ".json"
	}
	text, err := fs.ReadFile(schemas.FS, file)
	if err != nil {
		return nil, fmt.Errorf("%w: unknown schema %q", ErrInvalid, name)
	}
	return &jsonSchema{
		text:  string(bytes.TrimSpace(text)),
		check: func(doc []byte) error { return jsonschema.Validate(file, doc) },
	}, nil
}

// instruction is appended to the system prompt of a provider with no native
// schema mode.
func (s *jsonSchema) instruction() string {
	return "Reply with one JSON document and nothing else: no prose, no code fence. " +
		"It must validate against this JSON Schema:\n" + s.text
}

// parse extracts the JSON document of a model reply and validates it. The
// error names pointers and rules, never values from the reply.
func (s *jsonSchema) parse(reply string) (json.RawMessage, error) {
	doc := unfence(reply)
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(doc)); err != nil {
		return nil, fmt.Errorf("the reply is not valid JSON: %v", err)
	}
	if err := s.check(buf.Bytes()); err != nil {
		return nil, err
	}
	return json.RawMessage(buf.Bytes()), nil
}

func unfence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}
