// Package jsonschema validates JSON documents against the generated schemas in
// schemas/ (draft 2020-12). Every JSONB write path calls Validate with the name
// of the schema that column is documented to carry. Compiled schemas are cached
// per Validator, so the cost of compiling is paid once per process.
package jsonschema

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"

	jsv "github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas"
)

const baseURL = "https://forge-qa.example/schemas/"

// ErrUnknownSchema is returned when no schema file has the requested name.
var ErrUnknownSchema = errors.New("unknown schema")

// ErrInvalidJSON is returned when the document is not syntactically valid JSON.
var ErrInvalidJSON = errors.New("document is not valid JSON")

// Violation is one place where a document breaks a schema.
type Violation struct {
	Pointer string // RFC 6901 JSON pointer into the document, for example /acceptanceCriteria/0/kind. Empty is the root.
	Message string // What is wrong at that pointer.
}

// ValidationError lists every violation found in a document.
type ValidationError struct {
	Schema     string      // Schema file name, for example ticket.json.
	Violations []Violation // Sorted by pointer.
}

// Error joins the violations as "<schema>: <pointer>: <message>" lines. It never
// includes values from the document, only pointers and rule text.
func (e *ValidationError) Error() string {
	lines := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		ptr := v.Pointer
		if ptr == "" {
			ptr = "(root)"
		}
		lines[i] = fmt.Sprintf("%s: %s: %s", e.Schema, ptr, v.Message)
	}
	return strings.Join(lines, "\n")
}

// Has reports whether any violation is at exactly the given JSON pointer.
func (e *ValidationError) Has(pointer string) bool {
	for _, v := range e.Violations {
		if v.Pointer == pointer {
			return true
		}
	}
	return false
}

// Validator compiles schemas from an fs.FS and caches the result.
type Validator struct {
	fsys  fs.FS
	mu    sync.Mutex
	cache map[string]*jsv.Schema
}

// New returns a Validator that reads schema files from fsys.
func New(fsys fs.FS) *Validator {
	return &Validator{fsys: fsys, cache: map[string]*jsv.Schema{}}
}

var defaultValidator = New(schemas.FS)

// Validate checks data against the embedded schema called name. The name may be
// "ticket", "ticket.json" or "schemas/ticket.json". It returns nil, a
// *ValidationError, ErrInvalidJSON or an error wrapping ErrUnknownSchema.
func Validate(name string, data []byte) error { return defaultValidator.Validate(name, data) }

// Names lists the embedded schema file names.
func Names() []string { return defaultValidator.Names() }

// Names lists the schema file names in the Validator's file system.
func (v *Validator) Names() []string {
	entries, err := fs.ReadDir(v.fsys, ".")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// Validate checks data against the schema called name.
func (v *Validator) Validate(name string, data []byte) error {
	file := normalize(name)
	schema, err := v.compiled(file)
	if err != nil {
		return err
	}
	inst, err := jsv.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	verr := schema.Validate(inst)
	if verr == nil {
		return nil
	}
	var ve *jsv.ValidationError
	if !errors.As(verr, &ve) {
		return verr
	}
	return &ValidationError{Schema: file, Violations: violations(ve)}
}

func normalize(name string) string {
	name = strings.TrimPrefix(name, "schemas/")
	if !strings.HasSuffix(name, ".json") {
		name += ".json"
	}
	return name
}

func (v *Validator) compiled(file string) (*jsv.Schema, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if s, ok := v.cache[file]; ok {
		return s, nil
	}
	raw, err := fs.ReadFile(v.fsys, file)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownSchema, file)
	}
	doc, err := jsv.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("schema %s is not valid JSON: %w", file, err)
	}
	c := jsv.NewCompiler()
	c.DefaultDraft(jsv.Draft2020)
	url := baseURL + file
	if err := c.AddResource(url, doc); err != nil {
		return nil, fmt.Errorf("schema %s: %w", file, err)
	}
	s, err := c.Compile(url)
	if err != nil {
		return nil, fmt.Errorf("schema %s: %w", file, err)
	}
	v.cache[file] = s
	return s, nil
}

var printer = message.NewPrinter(language.English)

// violations flattens the cause tree of a validation error into its leaves, one per failed keyword.
func violations(ve *jsv.ValidationError) []Violation {
	seen := map[Violation]bool{}
	var out []Violation
	var walk func(e *jsv.ValidationError)
	walk = func(e *jsv.ValidationError) {
		if len(e.Causes) == 0 {
			viol := Violation{Pointer: pointer(e.InstanceLocation), Message: e.ErrorKind.LocalizedString(printer)}
			if !seen[viol] {
				seen[viol] = true
				out = append(out, viol)
			}
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pointer < out[j].Pointer })
	return out
}

var pointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")

func pointer(tokens []string) string {
	var sb strings.Builder
	for _, t := range tokens {
		sb.WriteByte('/')
		sb.WriteString(pointerEscaper.Replace(t))
	}
	return sb.String()
}
