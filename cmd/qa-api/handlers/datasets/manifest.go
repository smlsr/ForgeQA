package datasets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verifiers"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const (
	maxVerifierFiles = 200
	maxVerifierBytes = 5 << 20
)

var manifestPathRe = regexp.MustCompile(`^tests/tools/([a-z0-9]+(-[a-z0-9]+)*)/verifier\.json$`)

// errInvalidManifest marks a manifest or path the caller can fix; the handler
// answers it with 422.
var errInvalidManifest = errors.New("invalid verifier manifest")

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errInvalidManifest, fmt.Sprintf(format, args...))
}

// readVerifier reads tests/tools/<name>/verifier.json and its folder at ref
// through scm and returns the registered form of the manifest with the
// fingerprint of the folder.
//
// Two manifest shapes are accepted. The authoring shape of pkg/lib/verifiers
// (language and entry) is validated by verifiers.Parse. The shape of the pack
// example (runtime, a command list, object inputs, outputPath, timeoutMs) is
// mapped to the registered form. The result must satisfy
// schemas/verifier-manifest.json either way.
func readVerifier(ctx context.Context, scm ports.Scm, ref, manifestPath string) (common.VerifierManifest, error) {
	m := manifestPathRe.FindStringSubmatch(manifestPath)
	if m == nil {
		return common.VerifierManifest{}, invalidf("path must be tests/tools/<name>/verifier.json with a kebab-case name")
	}
	name := m[1]
	dir := path.Dir(manifestPath)

	files, err := readFolder(ctx, scm, ref, dir)
	if err != nil {
		return common.VerifierManifest{}, err
	}
	raw, ok := files[verifiers.ManifestFile]
	if !ok {
		return common.VerifierManifest{}, fmt.Errorf("%w: %s", ports.ErrNotFound, manifestPath)
	}
	fingerprint, err := verifiers.Fingerprint(files)
	if err != nil {
		return common.VerifierManifest{}, invalidf("%v", err)
	}

	cm, err := registeredForm(raw, files)
	if err != nil {
		return common.VerifierManifest{}, err
	}
	if cm.Name != name {
		return common.VerifierManifest{}, invalidf("name %q must equal its folder name %q", cm.Name, name)
	}
	cm.Fingerprint = fingerprint
	cm.Approved = false
	doc, err := json.Marshal(cm)
	if err != nil {
		return common.VerifierManifest{}, err
	}
	if err := jsonschema.Validate("verifier-manifest", doc); err != nil {
		return common.VerifierManifest{}, invalidf("%v", err)
	}
	return cm, nil
}

// registeredForm converts a manifest file to common.VerifierManifest.
func registeredForm(raw []byte, files map[string][]byte) (common.VerifierManifest, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return common.VerifierManifest{}, invalidf("verifier manifest is not valid JSON")
	}
	_, hasLanguage := probe["language"]
	_, hasEntry := probe["entry"]
	if hasLanguage || hasEntry {
		parsed, err := verifiers.Parse(raw)
		if err != nil {
			return common.VerifierManifest{}, invalidf("%v", err)
		}
		if _, ok := files[parsed.Entry]; !ok {
			return common.VerifierManifest{}, invalidf("entry %q is not in the verifier folder", parsed.Entry)
		}
		return parsed.Common(), nil
	}
	return packForm(raw)
}

type packInput struct {
	Name string `json:"name"`
}

// UnmarshalJSON accepts an input as an object with a name or as a bare name.
func (i *packInput) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		i.Name = s
		return nil
	}
	var o struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return err
	}
	i.Name = o.Name
	return nil
}

type packManifest struct {
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Command        json.RawMessage `json:"command"`
	Inputs         []packInput     `json:"inputs"`
	Outputs        []string        `json:"outputs"`
	OutputPath     string          `json:"outputPath"`
	Assertions     []string        `json:"assertions"`
	TimeoutMinutes int             `json:"timeoutMinutes"`
	TimeoutMs      int             `json:"timeoutMs"`
}

func packForm(raw []byte) (common.VerifierManifest, error) {
	var p packManifest
	if err := json.Unmarshal(raw, &p); err != nil {
		return common.VerifierManifest{}, invalidf("verifier manifest does not match the expected shape")
	}
	command, err := commandLine(p.Command)
	if err != nil {
		return common.VerifierManifest{}, err
	}
	cm := common.VerifierManifest{
		Name:        p.Name,
		Description: p.Description,
		Command:     command,
		Outputs:     p.Outputs,
		Assertions:  p.Assertions,
	}
	for _, in := range p.Inputs {
		if in.Name == "" {
			return common.VerifierManifest{}, invalidf("every input needs a name")
		}
		cm.Inputs = append(cm.Inputs, in.Name)
	}
	if p.OutputPath != "" {
		cm.Outputs = append(cm.Outputs, p.OutputPath)
	}
	switch {
	case p.TimeoutMinutes > 0:
		cm.TimeoutMinutes = p.TimeoutMinutes
	case p.TimeoutMs > 0:
		cm.TimeoutMinutes = (p.TimeoutMs + 59_999) / 60_000
	}
	return cm, nil
}

// commandLine reads command as a list of arguments or as a string.
func commandLine(raw json.RawMessage) (string, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", invalidf("command is required")
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return strings.Join(list, " "), nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	return "", invalidf("command must be a string or a list of strings")
}

// readFolder returns every file under dir at ref, keyed by path relative to dir.
// A top-level out/ folder (results, not code) and .git are skipped.
func readFolder(ctx context.Context, scm ports.Scm, ref, dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	var total int64
	var walk func(p string) error
	walk = func(p string) error {
		entries, err := scm.ListFiles(ctx, ref, p)
		if err != nil {
			return err
		}
		for _, e := range entries {
			rel := strings.TrimPrefix(e.Path, dir+"/")
			base := path.Base(e.Path)
			if e.IsDir {
				if base == ".git" || rel == "out" {
					continue
				}
				if err := walk(e.Path); err != nil {
					return err
				}
				continue
			}
			if len(files) >= maxVerifierFiles {
				return invalidf("verifier folder has more than %d files", maxVerifierFiles)
			}
			content, err := scm.GetFile(ctx, ref, e.Path)
			if err != nil {
				return err
			}
			total += int64(len(content))
			if total > maxVerifierBytes {
				return invalidf("verifier folder is larger than %d bytes", maxVerifierBytes)
			}
			files[rel] = content
		}
		return nil
	}
	if err := walk(dir); err != nil {
		return nil, err
	}
	return files, nil
}
