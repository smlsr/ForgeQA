package models

import (
	"errors"
	"fmt"

	"gorm.io/datatypes"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// ErrJSONRequired is returned when a NOT NULL JSONB column without a database
// default is empty.
var ErrJSONRequired = errors.New("json document is required")

// jsonCheck names one JSONB column and the schema its documents must satisfy.
type jsonCheck struct {
	table    string
	column   string
	schema   string
	doc      datatypes.JSON
	required bool
}

// validateJSON checks every column in order and returns the first failure. The
// error wraps *jsonschema.ValidationError (or jsonschema.ErrUnknownSchema,
// ErrInvalidJSON, ErrJSONRequired) so callers can use errors.As and errors.Is;
// its text names the column, the schema and each JSON pointer, never a value.
func validateJSON(checks ...jsonCheck) error {
	for _, c := range checks {
		if len(c.doc) == 0 {
			if c.required {
				return fmt.Errorf("%s.%s: %w", c.table, c.column, ErrJSONRequired)
			}
			continue
		}
		if err := jsonschema.Validate(c.schema, c.doc); err != nil {
			return fmt.Errorf("%s.%s: %w", c.table, c.column, err)
		}
	}
	return nil
}
