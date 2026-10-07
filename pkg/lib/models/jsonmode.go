package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing/fstest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const schemaFile = "answer.json"

// schemaValidator validates model answers against one schema text.
type schemaValidator struct{ v *jsonschema.Validator }

// schemaValidator returns the cached validator of a schema text, or an error
// when the schema itself does not compile.
func (r *Router) schemaValidator(schema string) (*schemaValidator, error) {
	if sv, ok := r.validators.Load(schema); ok {
		return sv.(*schemaValidator), nil
	}
	v := jsonschema.New(fstest.MapFS{schemaFile: {Data: []byte(schema)}})
	var ve *jsonschema.ValidationError
	if err := v.Validate(schemaFile, []byte("null")); err != nil && !errors.As(err, &ve) {
		if errors.Is(err, jsonschema.ErrInvalidJSON) {
			return nil, errors.New("json schema is not valid JSON")
		}
		return nil, fmt.Errorf("json schema does not compile: %w", err)
	}
	sv := &schemaValidator{v: v}
	actual, _ := r.validators.LoadOrStore(schema, sv)
	return actual.(*schemaValidator), nil
}

// check validates a model answer. It returns the JSON document and an empty
// string when the answer is valid, else a description of what is wrong that
// quotes only schema pointers and rules, never the answer.
func (s *schemaValidator) check(answer string) (json.RawMessage, string) {
	doc := extractJSON(answer)
	err := s.v.Validate(schemaFile, []byte(doc))
	if err == nil {
		return json.RawMessage(doc), ""
	}
	var ve *jsonschema.ValidationError
	if errors.As(err, &ve) {
		return nil, ve.Error()
	}
	return nil, "the reply is not valid JSON"
}

// extractJSON strips whitespace and a surrounding Markdown code fence, which
// models add even when told not to.
func extractJSON(answer string) string {
	s := strings.TrimSpace(answer)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[nl+1:]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}
