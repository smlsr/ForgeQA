package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const (
	skillYAMLFile = "skill.yaml"
	skillMDFile   = "SKILL.md"
	skillSchema   = "skill.json"
)

// FieldError is one reason a skill folder is refused. Pointer is an RFC 6901
// JSON pointer into skill.yaml, for example /execution/runner; it is empty
// when the problem is the folder, not a field.
type FieldError struct {
	Pointer string `json:"pointer"`
	Message string `json:"message"`
}

// InvalidError is returned by a Validator when the folder is not a valid skill.
type InvalidError struct {
	Errors []FieldError
}

// Error joins the pointers and messages.
func (e *InvalidError) Error() string {
	msg := "invalid skill"
	for _, f := range e.Errors {
		msg += fmt.Sprintf("; %s: %s", f.Pointer, f.Message)
	}
	return msg
}

// Validator checks a skill folder, given as relative path to content, and
// returns the catalog row it would create. An invalid folder returns an
// *InvalidError. K-001's Registry.Validate satisfies it.
type Validator interface {
	Validate(files map[string][]byte) (CatalogEntry, error)
}

// SchemaValidator validates skill.yaml against schemas/skill.json and requires
// SKILL.md. An import always lands as maturity proposed, so a missing
// maturity is filled in before validation and a stated one is replaced.
type SchemaValidator struct{}

var _ Validator = SchemaValidator{}

// Validate implements Validator.
func (SchemaValidator) Validate(files map[string][]byte) (CatalogEntry, error) {
	var problems []FieldError
	if _, ok := files[skillMDFile]; !ok {
		problems = append(problems, FieldError{Message: skillMDFile + " is required"})
	}
	raw, ok := files[skillYAMLFile]
	if !ok {
		problems = append(problems, FieldError{Message: skillYAMLFile + " is required"})
		return CatalogEntry{}, &InvalidError{Errors: problems}
	}

	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil || doc == nil {
		problems = append(problems, FieldError{Message: skillYAMLFile + " is not a valid YAML mapping"})
		return CatalogEntry{}, &InvalidError{Errors: problems}
	}
	if _, present := doc["maturity"]; !present {
		doc["maturity"] = string(common.MaturityProposed)
	}
	asJSON, err := json.Marshal(doc)
	if err != nil {
		problems = append(problems, FieldError{Message: skillYAMLFile + " holds a value JSON cannot carry"})
		return CatalogEntry{}, &InvalidError{Errors: problems}
	}
	if err := jsonschema.Validate(skillSchema, asJSON); err != nil {
		var ve *jsonschema.ValidationError
		if !errors.As(err, &ve) {
			return CatalogEntry{}, fmt.Errorf("validate skill manifest: %w", err)
		}
		for _, v := range ve.Violations {
			problems = append(problems, fieldErrors(v)...)
		}
	}
	if len(problems) > 0 {
		return CatalogEntry{}, &InvalidError{Errors: problems}
	}

	var m common.SkillManifest
	if err := json.Unmarshal(asJSON, &m); err != nil {
		return CatalogEntry{}, &InvalidError{Errors: []FieldError{{Message: skillYAMLFile + " does not match the manifest shape"}}}
	}
	m.Maturity = common.MaturityProposed
	return CatalogEntry{
		Key:          m.Key,
		Version:      m.Version,
		Maturity:     m.Maturity,
		Title:        m.Title,
		Proves:       m.Proves,
		Origin:       OriginImported,
		SourceDigest: digest(files),
		Manifest:     m,
		SkillYAML:    string(raw),
		SkillMD:      string(files[skillMDFile]),
	}, nil
}

var missingProps = regexp.MustCompile(`^missing propert(?:y|ies) (.+)$`)
var quoted = regexp.MustCompile(`'([^']+)'`)

// fieldErrors turns a schema violation into field errors. The schema reports a
// required property at its parent object; the API names the missing property
// itself, so /execution/runner and not /execution.
func fieldErrors(v jsonschema.Violation) []FieldError {
	m := missingProps.FindStringSubmatch(v.Message)
	if m == nil {
		return []FieldError{{Pointer: v.Pointer, Message: v.Message}}
	}
	var out []FieldError
	for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
		out = append(out, FieldError{Pointer: v.Pointer + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(q[1]), Message: "required property is missing"})
	}
	if len(out) == 0 {
		return []FieldError{{Pointer: v.Pointer, Message: v.Message}}
	}
	return out
}

// digest is the sha256 of the folder: every path and the hash of its content,
// in path order, so the same files give the same digest in any archive order.
func digest(files map[string][]byte) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		sum := sha256.Sum256(files[p])
		fmt.Fprintf(h, "%s\x00%x\n", p, sum)
	}
	return hex.EncodeToString(h.Sum(nil))
}
