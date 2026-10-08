package datasets

import (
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

// Limits of the verifier folder read for the fingerprint.
const (
	maxFolderFiles = 200
	maxFolderBytes = 4 << 20
	maxFolderDepth = 8
)

var manifestPathRe = regexp.MustCompile(`^tests/tools/([a-z0-9]+(-[a-z0-9]+)*)/verifier\.json$`)

// folderOf checks that p is tests/tools/<name>/verifier.json and returns the
// folder and the name.
func folderOf(p string) (dir, name string, err error) {
	m := manifestPathRe.FindStringSubmatch(p)
	if m == nil {
		return "", "", unprocessable(CodeInvalidPath, "path must be tests/tools/<name>/verifier.json with a kebab-case name")
	}
	return path.Dir(p), m[1], nil
}

// rawManifest is the union of the two shapes a verifier.json comes in: the one
// pkg/lib/verifiers runs (language, entry, object inputs and outputs) and the
// authoring shape of the examples (command as an argv, outputPath, timeoutMs).
// Keys it does not read, such as authoredBy and acIds, are ignored.
type rawManifest struct {
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Command        json.RawMessage   `json:"command"`
	Language       string            `json:"language"`
	Entry          string            `json:"entry"`
	TimeoutMinutes int               `json:"timeoutMinutes"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	TimeoutMs      int               `json:"timeoutMs"`
	Inputs         []json.RawMessage `json:"inputs"`
	Outputs        []json.RawMessage `json:"outputs"`
	OutputPath     string            `json:"outputPath"`
	Assertions     []string          `json:"assertions"`
}

// readManifest converts verifier.json to the registered form and checks it
// against schemas/verifier-manifest.json. The manifest name must equal the
// folder name.
func readManifest(raw []byte, folderName string) (common.VerifierManifest, error) {
	var rm rawManifest
	if err := json.Unmarshal(raw, &rm); err != nil {
		return common.VerifierManifest{}, unprocessable(CodeInvalidManifest, "verifier.json is not valid JSON")
	}
	if rm.Name != folderName {
		return common.VerifierManifest{}, unprocessable(CodeInvalidManifest, fmt.Sprintf("name %q must equal its folder name %q", rm.Name, folderName))
	}
	cm := common.VerifierManifest{Name: rm.Name, Description: rm.Description, Assertions: rm.Assertions}
	cmd, err := commandOf(rm)
	if err != nil {
		return cm, err
	}
	cm.Command = cmd
	if cm.TimeoutMinutes, err = timeoutOf(rm); err != nil {
		return cm, err
	}
	for i, in := range rm.Inputs {
		n, err := nameOf(in, "name")
		if err != nil {
			return cm, unprocessable(CodeInvalidManifest, fmt.Sprintf("inputs[%d]: %v", i, err))
		}
		cm.Inputs = append(cm.Inputs, n)
	}
	for i, out := range rm.Outputs {
		n, err := nameOf(out, "path", "name")
		if err != nil {
			return cm, unprocessable(CodeInvalidManifest, fmt.Sprintf("outputs[%d]: %v", i, err))
		}
		cm.Outputs = append(cm.Outputs, n)
	}
	if rm.OutputPath != "" {
		cm.Outputs = append(cm.Outputs, rm.OutputPath)
	}
	body, err := json.Marshal(cm)
	if err != nil {
		return cm, err
	}
	if err := jsonschema.Validate("verifier-manifest", body); err != nil {
		return cm, unprocessable(CodeInvalidManifest, err.Error())
	}
	return cm, nil
}

func commandOf(rm rawManifest) (string, error) {
	if len(rm.Command) > 0 && string(rm.Command) != "null" {
		var s string
		if json.Unmarshal(rm.Command, &s) == nil && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s), nil
		}
		var argv []string
		if json.Unmarshal(rm.Command, &argv) == nil && len(argv) > 0 {
			return strings.Join(argv, " "), nil
		}
		return "", unprocessable(CodeInvalidManifest, "command must be a string or a list of strings")
	}
	if rm.Language != "" && rm.Entry != "" {
		return strings.Join(verifiers.Manifest{Language: rm.Language, Entry: rm.Entry}.Command(), " "), nil
	}
	return "", unprocessable(CodeInvalidManifest, "command is required")
}

func timeoutOf(rm rawManifest) (int, error) {
	if rm.TimeoutMinutes < 0 || rm.TimeoutSeconds < 0 || rm.TimeoutMs < 0 {
		return 0, unprocessable(CodeInvalidManifest, "a timeout cannot be negative")
	}
	switch {
	case rm.TimeoutMinutes > 0:
		return rm.TimeoutMinutes, nil
	case rm.TimeoutSeconds > 0:
		return (rm.TimeoutSeconds + 59) / 60, nil
	case rm.TimeoutMs > 0:
		return (rm.TimeoutMs + 59999) / 60000, nil
	}
	return 0, nil
}

// nameOf reads a list entry that is a string or an object; for an object it
// returns the first of keys that is set.
func nameOf(raw json.RawMessage, keys ...string) (string, error) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if strings.TrimSpace(s) == "" {
			return "", errors.New("is empty")
		}
		return s, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", errors.New("must be a string or an object")
	}
	for _, k := range keys {
		if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
			return v, nil
		}
	}
	return "", fmt.Errorf("needs %s", strings.Join(keys, " or "))
}

// fingerprintOf reads the folder of the verifier from the repository and hashes
// it the way the runner does: every file except what a run produces.
func (a *api) fingerprintOf(ctx context.Context, ref, dir string, manifest []byte, cm common.VerifierManifest) (string, error) {
	files := map[string][]byte{verifiers.ManifestFile: manifest}
	var total int64
	var walk func(rel string, depth int) error
	walk = func(rel string, depth int) error {
		if depth > maxFolderDepth {
			return unprocessable(CodeInvalidManifest, "verifier folder is nested too deeply")
		}
		full := dir
		if rel != "" {
			full = dir + "/" + rel
		}
		entries, err := a.Scm.ListFiles(ctx, ref, full)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := path.Base(e.Path)
			child := name
			if rel != "" {
				child = rel + "/" + name
			}
			switch {
			case e.IsDir && (name == ".git" || name == "__pycache__" || (rel == "" && name == "out")):
			case e.IsDir:
				if err := walk(child, depth+1); err != nil {
					return err
				}
			case child == verifiers.ManifestFile || skippedFile(child, cm):
			default:
				if len(files) >= maxFolderFiles {
					return unprocessable(CodeInvalidManifest, fmt.Sprintf("verifier folder has more than %d files", maxFolderFiles))
				}
				content, err := a.Scm.GetFile(ctx, ref, dir+"/"+child)
				if err != nil {
					return err
				}
				if total += int64(len(content)); total > maxFolderBytes {
					return unprocessable(CodeInvalidManifest, fmt.Sprintf("verifier folder is larger than %d bytes", maxFolderBytes))
				}
				files[child] = content
			}
		}
		return nil
	}
	if err := walk("", 0); err != nil && !errors.Is(err, ports.ErrNotFound) {
		return "", err
	}
	return verifiers.Fingerprint(files)
}

func skippedFile(rel string, cm common.VerifierManifest) bool {
	if strings.HasSuffix(rel, ".pyc") {
		return true
	}
	for _, o := range cm.Outputs {
		if o == rel {
			return true
		}
	}
	return false
}
