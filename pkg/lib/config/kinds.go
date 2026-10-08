package config

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas"
	configschemas "bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas/config"
)

// Kind names one configuration document of a project.
type Kind string

// Declared kinds. Each is a value of qa_config_revisions.kind and the file
// name, with .yaml, under .forge/qa/ in the repository.
const (
	KindQA           Kind = "qa"
	KindThresholds   Kind = "thresholds"
	KindEnvironments Kind = "environments"
	KindAreas        Kind = "areas"
	KindTemplate     Kind = "template"
	KindVoice        Kind = "voice"
	KindStrategy     Kind = "strategy"
	KindMemory       Kind = "memory"
)

// Kinds lists every kind in a stable order.
var Kinds = []Kind{KindQA, KindThresholds, KindEnvironments, KindAreas, KindTemplate, KindVoice, KindStrategy, KindMemory}

// ParseKind converts s to a Kind or returns an ErrInvalid that lists the allowed values.
func ParseKind(s string) (Kind, error) {
	k := Kind(s)
	if !slices.Contains(Kinds, k) {
		return "", fmt.Errorf("%w: unknown kind %q, want one of %v", ErrInvalid, s, Kinds)
	}
	return k, nil
}

// RepoDir is the folder of the repository that holds the optional files.
const RepoDir = ".forge/qa"

// RepoPath is the repository path of the file of kind.
func (k Kind) RepoPath() string { return RepoDir + "/" + string(k) + ".yaml" }

//go:embed defaults/*.json
var defaultsFS embed.FS

var (
	rootValidator   = jsonschema.New(schemas.FS)
	configValidator = jsonschema.New(configschemas.FS)
)

// schemaOf returns the validator and the schema name of kind. qa and
// thresholds use the generated schemas in schemas/; the others use the
// hand-written ones in schemas/config.
func schemaOf(k Kind) (*jsonschema.Validator, string) {
	switch k {
	case KindQA:
		return rootValidator, "project-config"
	case KindThresholds:
		return rootValidator, "thresholds"
	default:
		return configValidator, string(k)
	}
}

// Validate checks body, a complete document of kind, against its schema. It
// returns nil, a *ValidationError, or an error wrapping ErrInvalid when body
// is not a JSON object.
func Validate(kind Kind, body []byte) error {
	if !slices.Contains(Kinds, kind) {
		return fmt.Errorf("%w: unknown kind %q", ErrInvalid, kind)
	}
	if b := bytes.TrimSpace(body); len(b) == 0 || b[0] != '{' {
		return fmt.Errorf("%w: a %s document must be a JSON object", ErrInvalid, kind)
	}
	v, name := schemaOf(kind)
	err := v.Validate(name, body)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	switch {
	case errors.As(err, &ve):
		out := &ValidationError{Kind: kind, Violations: make([]Violation, len(ve.Violations))}
		for i, x := range ve.Violations {
			out.Violations[i] = Violation{Pointer: x.Pointer, Message: x.Message}
		}
		return out
	case errors.Is(err, jsonschema.ErrInvalidJSON):
		return fmt.Errorf("%w: %s document is not valid JSON", ErrInvalid, kind)
	default:
		return err
	}
}

// Defaults returns a fresh copy of the built-in defaults of kind.
func Defaults(kind Kind) Doc {
	raw, err := defaultsFS.ReadFile("defaults/" + string(kind) + ".json")
	if err != nil {
		return Doc{}
	}
	var d Doc
	if err := json.Unmarshal(raw, &d); err != nil {
		return Doc{}
	}
	return d
}
