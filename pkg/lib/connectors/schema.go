package connectors

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// kindSchemas holds <kind>/schema.json for every built-in kind.
//
//go:embed */schema.json
var kindSchemas embed.FS

// kindFS exposes <kind>/schema.json as <kind>.json, the layout the shared
// jsonschema.Validator reads.
type kindFS struct{ fsys fs.FS }

func (k kindFS) Open(name string) (fs.File, error) {
	if base, ok := strings.CutSuffix(name, ".json"); ok && !strings.Contains(base, "/") && base != "." {
		return k.fsys.Open(base + "/schema.json")
	}
	return k.fsys.Open(name)
}

var builtinValidator = jsonschema.New(kindFS{kindSchemas})

// ErrInvalidConfig means a connector config failed its kind schema. The wrapped
// message names the JSON pointer and the broken rule, never a config value.
var ErrInvalidConfig = errors.New("connectors: invalid config")

// ValidateConfig checks config against the schema of kind. A kind without a
// schema (a mock, a kind owned by a later ticket) is valid.
func ValidateConfig(kind string, config []byte) error {
	return validateWith(builtinValidator, kind, config)
}

func validateWith(v *jsonschema.Validator, kind string, config []byte) error {
	if len(config) == 0 {
		config = []byte("{}")
	}
	err := v.Validate(kind, config)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, jsonschema.ErrUnknownSchema):
		return nil
	}
	return fmt.Errorf("%w for %s: %s", ErrInvalidConfig, kind, summarize(err))
}

func summarize(err error) string {
	var ve *jsonschema.ValidationError
	if errors.As(err, &ve) {
		parts := make([]string, len(ve.Violations))
		for i, v := range ve.Violations {
			ptr := v.Pointer
			if ptr == "" {
				ptr = "(root)"
			}
			parts[i] = ptr + ": " + v.Message
		}
		return strings.Join(parts, "; ")
	}
	return err.Error()
}
