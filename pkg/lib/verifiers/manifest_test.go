package verifiers

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const goodManifest = `{
  "name": "sip-header-diff", "version": "0.1.0", "language": "python", "entry": "check.py",
  "inputs": [{"name": "expected", "kind": "file", "required": true}],
  "outputs": [{"name": "diff", "kind": "json", "path": "out/diff.json", "assert": [{"path": "$.mismatches", "op": "=", "expected": 0}]}],
  "timeoutSeconds": 30, "needs": {"tools": ["python3"], "network": ["*.example.test"]}
}`

func TestVerifiers_AC5_manifestValidation(t *testing.T) {
	if _, err := Parse([]byte(goodManifest)); err != nil {
		t.Fatalf("Parse(good) = %v", err)
	}
	mutate := func(from, to string) string { return strings.Replace(goodManifest, from, to, 1) }
	bad := []struct{ name, doc, want string }{
		{"not json", `{`, "not valid json"},
		{"name not kebab", mutate(`"sip-header-diff"`, `"Sip_Header"`), "kebab-case"},
		{"unknown language", mutate(`"python"`, `"cobol"`), "language"},
		{"entry escapes the folder", mutate(`"check.py"`, `"../check.py"`), "entry"},
		{"entry is absolute", mutate(`"check.py"`, `"/bin/sh"`), "entry"},
		{"timeout too long", mutate(`30`, `99999`), "timeoutSeconds"},
		{"negative timeout", mutate(`30`, `-1`), "timeoutSeconds"},
		{"input kind unknown", mutate(`"file"`, `"socket"`), "inputs[0].kind"},
		{"input name not an identifier", mutate(`"expected"`, `"1x"`), "inputs[0].name"},
		{"no outputs", strings.Replace(goodManifest, `"outputs": [{"name": "diff", "kind": "json", "path": "out/diff.json", "assert": [{"path": "$.mismatches", "op": "=", "expected": 0}]}],`, `"outputs": [],`, 1), "at least one output"},
		{"output kind unknown", mutate(`"kind": "json"`, `"kind": "binary"`), "outputs[0].kind"},
		{"output path escapes", mutate(`out/diff.json`, `../diff.json`), "outputs[0].path"},
		{"output path not clean", mutate(`out/diff.json`, `out//diff.json`), "outputs[0].path"},
		{"assert on a junit output", mutate(`"kind": "json"`, `"kind": "junit"`), "assert needs a json output"},
		{"assert op unknown", mutate(`"op": "="`, `"op": "~"`), "assert[0]"},
		{"assert path without $", mutate(`$.mismatches`, `mismatches`), "must start with $"},
		{"assert without expected", mutate(`, "expected": 0`, ``), "needs an expected value"},
		{"numeric op on a string", strings.Replace(mutate(`"op": "="`, `"op": "<"`), `"expected": 0`, `"expected": "x"`, 1), "compares numbers"},
		{"tool with a path", mutate(`"python3"`, `"/usr/bin/python3"`), "needs.tools[0]"},
		{"network entry with a scheme", mutate(`*.example.test`, `https://example.test`), "needs.network[0]"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.doc))
			if !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Parse = %v, want ErrInvalid mentioning %q", err, c.want)
			}
		})
	}

	t.Run("duplicate names are refused", func(t *testing.T) {
		doc := mutate(`"inputs": [{"name": "expected", "kind": "file", "required": true}]`, `"inputs": [{"name": "a", "kind": "file"}, {"name": "a", "kind": "env"}]`)
		if _, err := Parse([]byte(doc)); !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "declared twice") {
			t.Fatalf("Parse = %v, want ErrInvalid declared twice", err)
		}
	})
}

func TestVerifiers_AC5_loadFingerprintAndRegisteredForm(t *testing.T) {
	m, dir := makeTool(t, "fp-demo", bashManifest("fp-demo", `"outputs":[{"name":"r","kind":"text","path":"results/r.txt"}]`),
		map[string]string{"run.sh": "echo hi\n", "lib/helper.sh": "true\n"})
	if m.Dir != "tests/tools/fp-demo" || len(m.Fingerprint) != 64 {
		t.Fatalf("Dir %q fingerprint %q", m.Dir, m.Fingerprint)
	}
	again, err := Load(filepath.Join(dir, ManifestFile))
	if err != nil || again.Fingerprint != m.Fingerprint {
		t.Fatalf("Load by file = %v, fingerprint equal: %v", err, again.Fingerprint == m.Fingerprint)
	}

	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"out/old.txt", "results/r.txt", "__pycache__/x.pyc", "lib/__pycache__/y.pyc"} {
		write(rel, "run output")
	}
	if got, _ := Load(dir); got.Fingerprint != m.Fingerprint {
		t.Errorf("results, out/ and caches changed the fingerprint")
	}

	write(ManifestFile, strings.Replace(bashManifest("fp-demo", `"outputs":[{"name":"r","kind":"text","path":"results/r.txt"}]`), "{", `{"approved":true,"fingerprint":"claimed",`, 1))
	if got, err := Load(dir); err != nil || got.Fingerprint != m.Fingerprint {
		t.Errorf("self-declared approved/fingerprint changed what an approval covers (%v)", err)
	}
	write("lib/helper.sh", "false\n")
	if got, _ := Load(dir); got.Fingerprint == m.Fingerprint {
		t.Errorf("editing a helper did not change the fingerprint")
	}

	cm := m.Common()
	body, _ := json.Marshal(cm)
	if err := jsonschema.Validate("verifier-manifest", body); err != nil {
		t.Errorf("registered form fails schemas/verifier-manifest.json: %v\n%s", err, body)
	}
	if cm.Command != "bash run.sh" || cm.Fingerprint != m.Fingerprint || cm.Approved || len(cm.Outputs) != 1 || cm.Outputs[0] != "results/r.txt" {
		t.Errorf("Common() = %+v", cm)
	}
}

func TestVerifiers_AC5_loadErrors(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "none")); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Load(missing) = %v, want ErrNotFound", err)
	}
	dir := filepath.Join(t.TempDir(), "folder-name")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := bashManifest("other-name", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`)
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "folder name") {
		t.Errorf("name/folder mismatch = %v, want ErrInvalid", err)
	}
	named := filepath.Join(t.TempDir(), "other-name")
	if err := os.MkdirAll(named, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(named, ManifestFile), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(named); !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "entry") {
		t.Errorf("missing entry file = %v, want ErrInvalid", err)
	}
}

func TestVerifiers_AC5_commandPerLanguage(t *testing.T) {
	want := map[string]string{LangGo: "go run main.go", LangPython: "python3 main.go", LangNode: "node main.go", LangBash: "bash main.go"}
	for lang, cmd := range want {
		if got := strings.Join(Manifest{Language: lang, Entry: "main.go"}.Command(), " "); got != cmd {
			t.Errorf("%s command = %q, want %q", lang, got, cmd)
		}
	}
	if (Manifest{}).Timeout() != defaultTimeoutSeconds || (Manifest{TimeoutSeconds: 5}).Timeout() != 5 {
		t.Errorf("Timeout defaults wrong")
	}
	if got := (Manifest{TimeoutSeconds: 61}).Common().TimeoutMinutes; got != 2 {
		t.Errorf("61s rounds to %d minutes, want 2", got)
	}
}
