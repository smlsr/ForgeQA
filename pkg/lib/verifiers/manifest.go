package verifiers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ManifestFile is the file name of a verifier manifest inside its folder.
const ManifestFile = "verifier.json"

// ToolsDir is where a repository keeps verifier folders. The runner executes a
// verifier from ToolsDir/<name> inside the sandbox workspace, wherever Load
// found it on the host.
const ToolsDir = "tests/tools"

// outDir is the folder a verifier writes to by convention. It is left out of
// the fingerprint because it holds results, not code.
const outDir = "out"

// Languages a verifier entry can be written in.
const (
	LangGo     = "go"
	LangPython = "python"
	LangNode   = "node"
	LangBash   = "bash"
)

// Input kinds.
const (
	InputFile     = "file"
	InputURL      = "url"
	InputEnv      = "env"
	InputArtifact = "artifact"
)

// Output kinds.
const (
	OutputJUnit = "junit"
	OutputJSON  = "json"
	OutputText  = "text"
)

// Assertion operators for an Assert entry.
const (
	OpEq       = "="
	OpEqEq     = "=="
	OpNe       = "!="
	OpLt       = "<"
	OpLe       = "<="
	OpGt       = ">"
	OpGe       = ">="
	OpContains = "contains"
	OpExists   = "exists"
)

const (
	defaultTimeoutSeconds = 60
	maxTimeoutSeconds     = 3600
)

var (
	nameRe  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	identRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
)

// Manifest is tests/tools/<name>/verifier.json: a small tool a project (or the
// QA agent) wrote to check something no skill covers, with the declaration the
// runner needs to execute it safely.
type Manifest struct {
	Name           string   `json:"name"`
	Version        string   `json:"version,omitempty"`
	Description    string   `json:"description,omitempty"`
	Language       string   `json:"language"`
	Entry          string   `json:"entry"`
	Inputs         []Input  `json:"inputs,omitempty"`
	Outputs        []Output `json:"outputs"`
	Assertions     []string `json:"assertions,omitempty"`
	TimeoutSeconds int      `json:"timeoutSeconds,omitempty"`
	Needs          Needs    `json:"needs,omitempty"`

	// Dir is the verifier folder inside the sandbox workspace, for example
	// tests/tools/sip-header-diff. Load sets it to ToolsDir/<name>.
	Dir string `json:"-"`
	// Fingerprint is the SHA-256 of the verifier folder, set by Load.
	Fingerprint string `json:"-"`
}

// Input is one value the verifier reads. A file or artifact input is a path in
// the sandbox workspace, a url input is a URL, an env input is a value passed
// as an environment variable.
type Input struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Required bool   `json:"required,omitempty"`
}

// Output is one file the verifier writes, relative to its folder. A json
// output may carry Assert entries; the runner evaluates them in Go and turns
// each into a TestResult.
type Output struct {
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	Path   string   `json:"path"`
	Assert []Assert `json:"assert,omitempty"`
}

// Assert is one check on a json output: the value at Path (a JSONPath subset:
// $, .key, ['key'], [n]) compared with Expected by Op.
type Assert struct {
	Path     string `json:"path"`
	Op       string `json:"op"`
	Expected any    `json:"expected,omitempty"`
}

// Needs declares what the verifier requires from its environment. Network
// lists the hosts it may reach; the project egress allow-list must contain
// every one of them.
type Needs struct {
	Tools   []string `json:"tools,omitempty"`
	Network []string `json:"network,omitempty"`
}

// Parse decodes and validates a manifest. Unknown keys are ignored so
// manifests may carry authoring metadata; "approved" and "fingerprint" are
// never read from the file.
func Parse(data []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: verifier manifest is not valid json: %v", ports.ErrInvalid, err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks every rule a manifest must meet before it may run.
func (m Manifest) Validate() error {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if !nameRe.MatchString(m.Name) {
		add("name %q must be kebab-case", m.Name)
	}
	switch m.Language {
	case LangGo, LangPython, LangNode, LangBash:
	default:
		add("language %q must be go, python, node or bash", m.Language)
	}
	if err := checkRelPath(m.Entry); err != nil {
		add("entry: %v", err)
	}
	if m.TimeoutSeconds < 0 || m.TimeoutSeconds > maxTimeoutSeconds {
		add("timeoutSeconds %d must be between 1 and %d", m.TimeoutSeconds, maxTimeoutSeconds)
	}

	seen := map[string]bool{}
	for i, in := range m.Inputs {
		switch {
		case !identRe.MatchString(in.Name):
			add("inputs[%d].name %q must be an identifier", i, in.Name)
		case seen["in:"+in.Name]:
			add("inputs[%d].name %q is declared twice", i, in.Name)
		}
		seen["in:"+in.Name] = true
		switch in.Kind {
		case InputFile, InputURL, InputEnv, InputArtifact:
		default:
			add("inputs[%d].kind %q must be file, url, env or artifact", i, in.Kind)
		}
	}

	if len(m.Outputs) == 0 {
		add("outputs must declare at least one output")
	}
	for i, out := range m.Outputs {
		switch {
		case !identRe.MatchString(out.Name):
			add("outputs[%d].name %q must be an identifier", i, out.Name)
		case seen["out:"+out.Name]:
			add("outputs[%d].name %q is declared twice", i, out.Name)
		}
		seen["out:"+out.Name] = true
		switch out.Kind {
		case OutputJUnit, OutputJSON, OutputText:
		default:
			add("outputs[%d].kind %q must be junit, json or text", i, out.Kind)
		}
		if err := checkRelPath(out.Path); err != nil {
			add("outputs[%d].path: %v", i, err)
		}
		if len(out.Assert) > 0 && out.Kind != OutputJSON {
			add("outputs[%d].assert needs a json output, not %q", i, out.Kind)
		}
		for j, a := range out.Assert {
			if err := a.validate(); err != nil {
				add("outputs[%d].assert[%d]: %v", i, j, err)
			}
		}
	}

	for i, t := range m.Needs.Tools {
		if strings.TrimSpace(t) == "" || strings.ContainsAny(t, " \t\n/") {
			add("needs.tools[%d] %q must be a bare tool name", i, t)
		}
	}
	for i, h := range m.Needs.Network {
		if h == "" || strings.ContainsAny(h, " ,/\t\n") {
			add("needs.network[%d] %q must be a host or *.suffix", i, h)
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("%w: verifier manifest %q: %s", ports.ErrInvalid, m.Name, strings.Join(problems, "; "))
	}
	return nil
}

func (a Assert) validate() error {
	if _, err := parseJSONPath(a.Path); err != nil {
		return err
	}
	switch a.Op {
	case OpEq, OpEqEq, OpNe, OpLt, OpLe, OpGt, OpGe, OpContains:
		if a.Expected == nil {
			return fmt.Errorf("op %q needs an expected value", a.Op)
		}
	case OpExists:
	default:
		return fmt.Errorf("op %q must be one of =, ==, !=, <, <=, >, >=, contains, exists", a.Op)
	}
	switch a.Op {
	case OpLt, OpLe, OpGt, OpGe:
		if _, ok := a.Expected.(float64); !ok {
			return fmt.Errorf("op %q compares numbers, expected is %T", a.Op, a.Expected)
		}
	}
	return nil
}

// checkRelPath accepts a clean path that stays inside the verifier folder.
func checkRelPath(p string) error {
	switch {
	case p == "":
		return errors.New("is required")
	case strings.ContainsRune(p, 0):
		return errors.New("contains NUL")
	case strings.HasPrefix(p, "/") || strings.Contains(p, `\`):
		return fmt.Errorf("%q must be a relative slash path", p)
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || c != p {
		return fmt.Errorf("%q must be a clean path inside the verifier folder", p)
	}
	return nil
}

// Command returns the argv that runs the entry in its folder.
func (m Manifest) Command() []string {
	switch m.Language {
	case LangGo:
		return []string{"go", "run", m.Entry}
	case LangPython:
		return []string{"python3", m.Entry}
	case LangNode:
		return []string{"node", m.Entry}
	}
	return []string{"bash", m.Entry}
}

// Timeout is the time limit of one run.
func (m Manifest) Timeout() int {
	if m.TimeoutSeconds > 0 {
		return m.TimeoutSeconds
	}
	return defaultTimeoutSeconds
}

// Common maps the manifest to the registered form, the one stored in
// qa_custom_verifiers and validated by schemas/verifier-manifest.json.
func (m Manifest) Common() common.VerifierManifest {
	cm := common.VerifierManifest{
		Name:        m.Name,
		Description: m.Description,
		Command:     strings.Join(m.Command(), " "),
		Assertions:  append([]string(nil), m.Assertions...),
		Fingerprint: m.Fingerprint,
	}
	if m.TimeoutSeconds > 0 {
		cm.TimeoutMinutes = (m.TimeoutSeconds + 59) / 60
	}
	for _, in := range m.Inputs {
		cm.Inputs = append(cm.Inputs, in.Name)
	}
	for _, out := range m.Outputs {
		cm.Outputs = append(cm.Outputs, out.Path)
	}
	return cm
}

// Load reads and validates the manifest at p (a verifier.json path, or the
// folder that holds it), and fingerprints the folder.
func Load(p string) (Manifest, error) {
	file := p
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		file = filepath.Join(p, ManifestFile)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Manifest{}, fmt.Errorf("%w: verifier manifest %s", ports.ErrNotFound, p)
		}
		return Manifest{}, fmt.Errorf("verifiers: read %s: %w", file, err)
	}
	m, err := Parse(data)
	if err != nil {
		return Manifest{}, err
	}
	dir := filepath.Dir(file)
	if filepath.Base(dir) != m.Name {
		return Manifest{}, fmt.Errorf("%w: verifier manifest name %q must equal its folder name %q", ports.ErrInvalid, m.Name, filepath.Base(dir))
	}
	m.Dir = ToolsDir + "/" + m.Name
	files := map[string][]byte{}
	err = filepath.WalkDir(dir, func(fp string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, rerr := filepath.Rel(dir, fp)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%w: %s is not a regular file", ports.ErrInvalid, rel)
		}
		b, rerr := os.ReadFile(fp)
		if rerr != nil {
			return rerr
		}
		files[rel] = b
		return nil
	})
	if err != nil {
		return Manifest{}, fmt.Errorf("verifiers: fingerprint %s: %w", dir, err)
	}
	if _, ok := files[m.Entry]; !ok {
		return Manifest{}, fmt.Errorf("%w: verifier %q entry %q is not in its folder", ports.ErrInvalid, m.Name, m.Entry)
	}
	if m.Fingerprint, err = Fingerprint(m.sourceFiles(files)); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Fingerprint hashes a verifier folder: relative path and content of every
// file, sorted by path. verifier.json is hashed after its "approved" and
// "fingerprint" keys are removed, so neither can change what an approval
// covers. Files under out/ must not be passed.
func Fingerprint(files map[string][]byte) (string, error) {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		content := files[n]
		if n == ManifestFile {
			c, err := canonicalManifest(content)
			if err != nil {
				return "", err
			}
			content = c
		}
		fmt.Fprintf(h, "%d:%s\n%d\n", len(n), n, len(content))
		h.Write(content)
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func canonicalManifest(data []byte) ([]byte, error) {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: verifier manifest is not valid json: %v", ports.ErrInvalid, err)
	}
	delete(doc, "approved")
	delete(doc, "fingerprint")
	return json.Marshal(doc)
}
