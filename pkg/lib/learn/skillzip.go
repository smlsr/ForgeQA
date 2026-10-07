package learn

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	maxReadmeBytes = 4000
	skillDocSystem = "You write SKILL.md for a QA skill. SKILL.md teaches the QA agent when to use the skill, " +
		"how to author a test with it, what evidence it needs and what a pass proves. " +
		"Use the verifier READMEs and usage given. Answer with the Markdown document only."
)

// draftSkill builds the skill folder for a cluster of repeated verifiers, zips
// it and stores the zip. The folder holds skill.yaml (validated against
// schemas/skill.json), SKILL.md (written by qa-planner from the verifiers'
// README and usage), templates/ (the first verifier's files as templates) and
// selftest/ (the fixture that used the verifier). It returns the object key.
func (e *Engine) draftSkill(ctx context.Context, projectID, proposalID, key string, cluster []VerifierSighting) (string, error) {
	if e.d.Models == nil {
		return "", missing("Models")
	}
	seed := cluster[0]
	manifest := skillManifestFor(key, cluster)
	if err := validate("skill", manifest); err != nil {
		return "", err
	}
	skillYAML, err := toYAML(manifest)
	if err != nil {
		return "", err
	}
	resp, err := e.d.Models.Complete(ctx, common.ModelRequest{
		Logical:   PlannerModel,
		System:    skillDocSystem,
		Messages:  []common.ModelMessage{{Role: "user", Content: skillDocPrompt(key, cluster)}},
		MaxTokens: 2000,
	})
	if err != nil {
		return "", fmt.Errorf("learn: write SKILL.md for %s: %w", key, err)
	}
	doc := strings.TrimSpace(resp.Text)
	if doc == "" {
		return "", fmt.Errorf("learn: write SKILL.md for %s: the model returned no text", key)
	}

	files := map[string][]byte{
		"skill.yaml": skillYAML,
		"SKILL.md":   []byte(doc + "\n"),
	}
	dirs := []string{"templates/", "selftest/"}
	for rel, content := range seed.Files {
		if isReadme(rel) || path.Base(rel) == "verifier.json" {
			continue
		}
		files["templates/"+path.Clean(rel)+".tmpl"] = []byte(redact.String(content))
	}
	if len(files) == 2 {
		files["templates/README.md"] = []byte("No verifier files were captured; add the verifier source here as `<file>.tmpl`.\n")
	}
	selftest, err := selftestFiles(key, seed, cluster)
	if err != nil {
		return "", err
	}
	for name, b := range selftest {
		files["selftest/"+name] = b
	}
	data, err := buildZip(dirs, files)
	if err != nil {
		return "", err
	}
	zipKey := fmt.Sprintf("learn/%s/%s/%s.zip", projectID, proposalID, key)
	if _, err := e.d.Objects.Put(ctx, zipKey, bytes.NewReader(data), int64(len(data)), "application/zip"); err != nil {
		return "", fmt.Errorf("learn: store skill zip: %w", err)
	}
	return zipKey, nil
}

func skillManifestFor(key string, cluster []VerifierSighting) common.SkillManifest {
	seed := cluster[0]
	m := seed.Manifest
	timeout := m.TimeoutMinutes
	if timeout <= 0 {
		timeout = 5
	}
	title := strings.TrimSpace(m.Description)
	if title == "" || len(title) > 80 {
		title = key
	}
	words := strings.FieldsFunc(key, func(r rune) bool { return r == '-' })
	signals := []map[string][]string{{"ac.mentions": append([]string{key}, words...)}}
	rules := common.EvidenceRules{Optional: []string{"logs"}}
	for _, o := range m.Outputs {
		if strings.HasSuffix(o, ".xml") {
			rules.Required = []string{"junit"}
		}
	}
	sk := common.SkillManifest{
		Key:           key,
		Version:       "0.1.0",
		Maturity:      common.MaturityProposed,
		Title:         title,
		Summary:       fmt.Sprintf("Custom verifier %s, written by %d runs and proposed as a skill.", key, len(cluster)),
		Proves:        []common.TestKind{common.TestKindCustom},
		Applicability: common.SkillApplicability{Signals: signals, CostClass: common.CostClassLow},
		Execution:     common.SkillExecution{Runner: common.RunnerCustom, Command: m.Command, TimeoutMinutes: timeout},
		EvidenceRules: rules,
		Learning:      &common.SkillLearning{PromoteAfterGreenRuns: 5, DemoteOnFlakeRate: 0.25},
	}
	if seed.Language != "" {
		sk.Languages = []string{seed.Language}
	}
	sk.AssertionVocabulary = slices.Clone(m.Assertions)
	if seed.Fixture != "" {
		sk.SelfTest = &common.SkillSelfTest{Fixture: seed.Fixture, Command: m.Command, Expect: "pass"}
	}
	return sk
}

func skillDocPrompt(key string, cluster []VerifierSighting) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Skill key: %s\nWritten as a custom verifier in %d runs.\n", key, len(cluster))
	seenDoc := map[string]bool{}
	for _, v := range cluster {
		m := v.Manifest
		fmt.Fprintf(&b, "\n## Verifier %s\nDescription: %s\nCommand: %s\nInputs: %s\nOutputs: %s\nAssertions: %s\n",
			m.Name, m.Description, m.Command, strings.Join(m.Inputs, ", "), strings.Join(m.Outputs, ", "), strings.Join(m.Assertions, "; "))
		rels := make([]string, 0, len(v.Files))
		for rel := range v.Files {
			if isReadme(rel) {
				rels = append(rels, rel)
			}
		}
		slices.Sort(rels)
		for _, rel := range rels {
			c := redact.String(v.Files[rel])
			if seenDoc[c] {
				continue
			}
			seenDoc[c] = true
			if len(c) > maxReadmeBytes {
				c = strings.ToValidUTF8(c[:maxReadmeBytes], "")
			}
			fmt.Fprintf(&b, "\n### %s\n%s\n", rel, c)
		}
	}
	return b.String()
}

func isReadme(rel string) bool {
	return strings.HasPrefix(strings.ToLower(path.Base(rel)), "readme")
}

func selftestFiles(key string, seed VerifierSighting, cluster []VerifierSighting) (map[string][]byte, error) {
	runs := make([]string, 0, len(cluster))
	for _, v := range cluster {
		runs = append(runs, v.RunID)
	}
	spec := map[string]any{
		"skill":      key,
		"fixture":    seed.Fixture,
		"command":    seed.Manifest.Command,
		"expect":     "pass",
		"seenInRuns": runs,
	}
	raw, err := yaml.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("learn: encode selftest: %w", err)
	}
	readme := fmt.Sprintf("# Selftest for %s\n\nRun `%s` against fixture `%s`; it must pass.\n", key, seed.Manifest.Command, seed.Fixture)
	if seed.Fixture == "" {
		readme = fmt.Sprintf("# Selftest for %s\n\nNo fixture was recorded for the runs that used this verifier. Name one in `skill.yaml` before approving.\n", key)
	}
	return map[string][]byte{"selftest.yaml": raw, "README.md": []byte(readme)}, nil
}

// toYAML renders v as YAML in the field order of its JSON form.
func toYAML(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("learn: encode skill.yaml: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("learn: encode skill.yaml: %w", err)
	}
	var block func(n *yaml.Node)
	block = func(n *yaml.Node) {
		n.Style = 0
		for _, c := range n.Content {
			block(c)
		}
	}
	block(&doc)
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, fmt.Errorf("learn: encode skill.yaml: %w", err)
	}
	return out, nil
}

var zipEpoch = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// buildZip writes directories and files in sorted order with a fixed
// timestamp, so the same draft is the same bytes.
func buildZip(dirs []string, files map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, d := range dirs {
		if _, err := zw.CreateHeader(&zip.FileHeader{Name: d, Method: zip.Store, Modified: zipEpoch}); err != nil {
			return nil, fmt.Errorf("learn: zip %s: %w", d, err)
		}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: zipEpoch})
		if err != nil {
			return nil, fmt.Errorf("learn: zip %s: %w", n, err)
		}
		if _, err := w.Write(files[n]); err != nil {
			return nil, fmt.Errorf("learn: zip %s: %w", n, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("learn: zip: %w", err)
	}
	return buf.Bytes(), nil
}
