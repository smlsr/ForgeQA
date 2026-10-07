package learn

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	zipContentType = "application/zip"
	draftVersion   = "0.1.0"
)

var zipEpoch = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

// skillKeyOrder is the order skill.yaml lists its top-level keys in.
var skillKeyOrder = []string{
	"key", "version", "maturity", "title", "summary", "proves", "languages", "applicability", "requires",
	"outputPaths", "execution", "evidenceRules", "assertionVocabulary", "mcpTools", "memorySections", "selfTest", "learning",
}

// verifierDraft turns a family of near-identical custom verifiers into a skill
// folder (skill.yaml, SKILL.md, CHANGELOG.md, templates/, examples/, selftest/),
// checks skill.yaml against schemas/skill.json, zips the folder and stores it.
func (e *Engine) verifierDraft(ctx context.Context, projectID, key string, exemplar VerifierUse, members []VerifierUse, runs int) (Draft, error) {
	if e.deps.Objects == nil {
		return Draft{}, notConfigured("Objects")
	}
	manifest := e.skillManifest(key, exemplar, members)
	skillYAML, err := marshalSkillYAML(manifest)
	if err != nil {
		return Draft{}, err
	}
	doc, err := e.skillDoc(ctx, key, members)
	if err != nil {
		return Draft{}, err
	}
	files := map[string]string{
		"skill.yaml":   string(skillYAML),
		"SKILL.md":     doc,
		"CHANGELOG.md": fmt.Sprintf("# Changelog\n\n## %s\n\n- Drafted by the learner from %d custom verifiers in %d runs.\n", draftVersion, len(members), runs),
	}
	addTemplates(files, exemplar)
	addSelftest(files, key, exemplar.Manifest.Name, manifest.SelfTest)

	zipBytes, err := zipFolder(files)
	if err != nil {
		return Draft{}, err
	}
	sum := sha256.Sum256(zipBytes)
	objKey := fmt.Sprintf("learn/%s/%s-%s.zip", projectID, key, hex.EncodeToString(sum[:])[:12])
	if _, err := e.deps.Objects.Put(ctx, objKey, bytes.NewReader(zipBytes), int64(len(zipBytes)), zipContentType); err != nil {
		return Draft{}, fmt.Errorf("learn: store skill draft %s: %w", objKey, err)
	}
	return Draft{
		Summary:     fmt.Sprintf("Turn %d similar custom verifiers from %d runs into the skill %s.", len(members), runs, key),
		SkillKey:    key,
		SkillZipKey: objKey,
		Facts:       map[string]string{"verifiers": fmt.Sprint(len(members)), "runs": fmt.Sprint(runs)},
	}, nil
}

func (e *Engine) skillManifest(key string, exemplar VerifierUse, members []VerifierUse) common.SkillManifest {
	langs := verifierLanguages(exemplar)
	outputs := map[string][]string{}
	for _, l := range langs {
		outputs[l] = []string{"tests/tools/**"}
	}
	timeout := exemplar.Manifest.TimeoutMinutes
	if timeout <= 0 {
		timeout = 5
	}
	tool := "python3"
	if f := strings.Fields(exemplar.Manifest.Command); len(f) > 0 {
		tool = f[0]
	}
	m := common.SkillManifest{
		Key:       key,
		Version:   draftVersion,
		Maturity:  common.MaturityProposed,
		Title:     "Verifier: " + strings.ReplaceAll(key, "-", " "),
		Summary:   firstSentence(exemplar.Manifest.Description, "Project-authored verifier learned from repeated use."),
		Proves:    []common.TestKind{common.TestKindCustom},
		Languages: langs,
		Applicability: common.SkillApplicability{
			Signals:   []map[string][]string{{"ac.mentions": keywords(key)}},
			CostClass: common.CostClassLow,
		},
		Requires:    common.SkillRequires{Tools: []string{tool}},
		OutputPaths: outputs,
		Execution: common.SkillExecution{
			Runner: common.RunnerCustom, Image: imageFor(langs), Command: "forge-qa verifier run tests/tools/{name}",
			TimeoutMinutes: timeout, Parallelism: 1,
		},
		EvidenceRules:       common.EvidenceRules{Required: []string{"junit"}, Optional: []string{"json", "logs"}},
		AssertionVocabulary: assertions(members),
		MemorySections:      []common.MemorySection{common.MemorySectionDataAndFixtures, common.MemorySectionEnvironments},
		Learning: &common.SkillLearning{
			PromoteAfterGreenRuns: e.opts.PromoteAfterGreen, DemoteOnFlakeRate: e.opts.DemoteOnFlakeRate,
		},
	}
	if fx := commonFixture(exemplar, members); fx != "" {
		m.SelfTest = &common.SkillSelfTest{Fixture: fx, Command: "bash selftest/run.sh", Expect: "pass"}
	}
	return m
}

// commonFixture is the fixture that most members ran against; the exemplar's wins a tie.
func commonFixture(exemplar VerifierUse, members []VerifierUse) string {
	counts := map[string]int{}
	for _, u := range members {
		if u.Fixture != "" {
			counts[u.Fixture]++
		}
	}
	best := exemplar.Fixture
	for fx, n := range counts {
		if best == "" || n > counts[best] || (n == counts[best] && fx < best && fx != exemplar.Fixture) {
			best = fx
		}
	}
	return best
}

func verifierLanguages(u VerifierUse) []string {
	seen := map[string]bool{}
	var out []string
	for p := range u.Files {
		var l string
		switch path.Ext(p) {
		case ".py":
			l = "python"
		case ".go":
			l = "go"
		case ".js", ".mjs", ".cjs":
			l = "node"
		case ".sh":
			l = "bash"
		}
		if l != "" && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		out = []string{"python"}
	}
	return out
}

func imageFor(langs []string) string {
	switch langs[0] {
	case "go":
		return "skill-go"
	case "node":
		return "skill-node"
	}
	return "skill-python"
}

func firstSentence(s, fallback string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return fallback
	}
	if i := strings.Index(s, ". "); i > 0 {
		s = s[:i+1]
	}
	return s
}

func keywords(key string) []string {
	var out []string
	for _, t := range strings.Split(key, "-") {
		if len(t) >= 3 && !reVersionToken.MatchString(t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = []string{key}
	}
	return out
}

func assertions(members []VerifierUse) []string {
	seen := map[string]bool{}
	var out []string
	for _, u := range members {
		for _, a := range u.Manifest.Assertions {
			if a = strings.TrimSpace(a); a != "" && !seen[a] && len(out) < 8 {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}

// skillDoc asks the planner to write SKILL.md from the verifiers' own usage
// text. The prompt carries README text only, redacted, and is never logged.
func (e *Engine) skillDoc(ctx context.Context, key string, members []VerifierUse) (string, error) {
	if e.deps.Models == nil {
		return "", notConfigured("Models")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Write SKILL.md for the skill %q. Sections: when to use it, how to author, what to assert, anti-patterns. Base it only on the verifiers below.\n", key)
	for i, u := range members {
		fmt.Fprintf(&b, "\n## Verifier %d: %s\nDescription: %s\nCommand: %s\nInputs: %s\nOutputs: %s\nAssertions: %s\nUsage:\n%s\n",
			i+1, u.Manifest.Name, u.Manifest.Description, u.Manifest.Command,
			strings.Join(u.Manifest.Inputs, ", "), strings.Join(u.Manifest.Outputs, ", "),
			strings.Join(u.Manifest.Assertions, "; "), u.Usage)
	}
	resp, err := e.deps.Models.Complete(ctx, common.ModelRequest{
		Logical: PlannerModel,
		System:  "You write SKILL.md files for QA skills. Plain markdown, no preamble.",
		Messages: []common.ModelMessage{
			{Role: "user", Content: redact.String(b.String())},
		},
		MaxTokens: 2000,
	})
	if err != nil {
		return "", fmt.Errorf("learn: draft SKILL.md for %s: %w", key, err)
	}
	text := strings.TrimSpace(resp.Text)
	if text == "" {
		return "", invalid("the planner returned an empty SKILL.md for %s", key)
	}
	return text + "\n", nil
}

// addTemplates turns the exemplar's verifier folder into templates and keeps the folder itself as the example.
func addTemplates(files map[string]string, u VerifierUse) {
	name := u.Manifest.Name
	manifest := u.Manifest
	manifest.Fingerprint, manifest.Approved = "", false
	if raw, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		files["templates/verifier.json.tmpl"] = strings.ReplaceAll(string(raw), name, "{{.Name}}") + "\n"
		files[path.Join("examples", name, "verifier.json")] = string(raw) + "\n"
	}
	for p, content := range u.Files {
		clean := path.Clean(p)
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
			continue
		}
		files[path.Join("templates", clean+".tmpl")] = strings.ReplaceAll(content, name, "{{.Name}}")
		files[path.Join("examples", name, clean)] = content
	}
}

func addSelftest(files map[string]string, key, name string, st *common.SkillSelfTest) {
	fixture := "no fixture recorded"
	if st != nil {
		fixture = st.Fixture
	}
	files["selftest/README.md"] = fmt.Sprintf("# Self-test of %s\n\nRuns the example verifier `%s` against the fixture `%s` and expects a pass.\n", key, name, fixture)
	files["selftest/run.sh"] = fmt.Sprintf("#!/usr/bin/env bash\nset -euo pipefail\nforge-qa verifier run \"examples/%s\"\n", name)
}

// marshalSkillYAML writes the manifest as skill.yaml with the spec's key order
// and proves the text parses back into a document schemas/skill.json accepts.
func marshalSkillYAML(m common.SkillManifest) ([]byte, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("learn: encode skill manifest: %w", err)
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, fmt.Errorf("learn: encode skill manifest: %w", err)
	}
	var node yaml.Node
	if err := node.Encode(generic); err != nil {
		return nil, fmt.Errorf("learn: encode skill.yaml: %w", err)
	}
	orderTopLevel(&node)
	out, err := yaml.Marshal(&node)
	if err != nil {
		return nil, fmt.Errorf("learn: encode skill.yaml: %w", err)
	}
	if err := ValidateSkillYAML(out); err != nil {
		return nil, fmt.Errorf("learn: drafted skill.yaml of %s: %w", m.Key, err)
	}
	return out, nil
}

func orderTopLevel(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return
	}
	type pair struct{ k, v *yaml.Node }
	pairs := make([]pair, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		pairs = append(pairs, pair{n.Content[i], n.Content[i+1]})
	}
	rank := func(k string) int {
		for i, o := range skillKeyOrder {
			if o == k {
				return i
			}
		}
		return len(skillKeyOrder)
	}
	sort.SliceStable(pairs, func(i, j int) bool { return rank(pairs[i].k.Value) < rank(pairs[j].k.Value) })
	n.Content = n.Content[:0]
	for _, p := range pairs {
		n.Content = append(n.Content, p.k, p.v)
	}
}

// ValidateSkillYAML checks the text of a skill.yaml against schemas/skill.json.
func ValidateSkillYAML(doc []byte) error {
	var generic map[string]any
	if err := yaml.Unmarshal(doc, &generic); err != nil {
		return fmt.Errorf("skill.yaml is not valid YAML: %w", err)
	}
	raw, err := json.Marshal(generic)
	if err != nil {
		return fmt.Errorf("skill.yaml is not representable as JSON: %w", err)
	}
	return jsonschema.Validate("skill", raw)
}

// zipFolder writes files in name order with a fixed timestamp, so the same draft is the same bytes.
func zipFolder(files map[string]string) ([]byte, error) {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: zipEpoch})
		if err != nil {
			return nil, fmt.Errorf("learn: zip %s: %w", n, err)
		}
		if _, err := w.Write([]byte(files[n])); err != nil {
			return nil, fmt.Errorf("learn: zip %s: %w", n, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("learn: zip skill draft: %w", err)
	}
	return buf.Bytes(), nil
}
