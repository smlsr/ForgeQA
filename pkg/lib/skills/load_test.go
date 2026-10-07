package skills

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkills_AC1_loadValidatesBuiltInsAndRedisInjectAndSyncsTheCatalog(t *testing.T) {
	store := NewMemStore()
	reg := NewRegistry(RegistryOptions{Store: store})
	if err := reg.Boot(context.Background(), builtinDir, specDir); err != nil {
		t.Fatalf("Boot over skills/ and FORGEQA/spec/skills: %v", err)
	}
	cat := reg.Catalog()
	if _, ok := reg.Get("redis-inject"); !ok {
		t.Fatalf("redis-inject is not in the catalog: %v", keysOf(cat))
	}
	entries, err := os.ReadDir(builtinDir)
	if err != nil {
		t.Fatal(err)
	}
	want := 1
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(builtinDir, e.Name(), FileSkillYAML)); err == nil {
			want++
		}
	}
	if len(cat) != want {
		t.Fatalf("catalog has %d skills, want %d (every skills/*/skill.yaml and redis-inject): %v", len(cat), want, keysOf(cat))
	}
	rows := store.Rows()
	if len(rows) != want {
		t.Fatalf("qa_skills has %d rows, want %d", len(rows), want)
	}
	for _, row := range rows {
		s, _ := reg.Get(row.Key)
		if row.Version != s.Manifest.Version || row.Digest != s.Digest || !strings.HasPrefix(row.Digest, "sha256:") || row.Origin != OriginBundled || row.ProjectID != "" {
			t.Errorf("row %s = %+v, want version %s digest %s bundled platform", row.Key, row, s.Manifest.Version, s.Digest)
		}
	}
}

func TestSkills_AC1_duplicateKeyFailsNamingBothPaths(t *testing.T) {
	scratch := t.TempDir()
	copyTree(t, filepath.Join(specDir, "redis-inject"), filepath.Join(scratch, "redis-inject"))
	reg := NewRegistry(RegistryOptions{})
	err := reg.Load(specDir, scratch)
	var dup *DuplicateKeyError
	if !errors.As(err, &dup) || !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("Load error = %v, want *DuplicateKeyError", err)
	}
	for _, p := range []string{filepath.Join(specDir, "redis-inject"), filepath.Join(scratch, "redis-inject")} {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error does not name %s: %v", p, err)
		}
	}
	if len(reg.Catalog()) != 0 {
		t.Errorf("a failed Load registered %d skills", len(reg.Catalog()))
	}
}

func TestSkills_AC2_unknownRunnerFailsWithTheJSONPointer(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, skillSpec{key: "good-one"})
	writeSkill(t, root, skillSpec{key: "bad-runner", runner: "magic"})
	reg := NewRegistry(RegistryOptions{})
	err := reg.Load(root)
	if err == nil || !strings.Contains(err.Error(), "/execution/runner") || !strings.Contains(err.Error(), "bad-runner") {
		t.Fatalf("Load error = %v, want it to name /execution/runner and the skill", err)
	}
	if !errors.Is(err, ErrInvalidSkill) {
		t.Errorf("error does not match ErrInvalidSkill: %v", err)
	}
	if _, ok := reg.Get("bad-runner"); ok {
		t.Error("the skill with runner 'magic' was registered")
	}
	if len(reg.Catalog()) != 0 {
		t.Error("a failed Load left skills registered")
	}
}

func TestSkills_AC2_missingAntiPatternsSectionFailsNamingTheSection(t *testing.T) {
	root := t.TempDir()
	guide := strings.Replace(goodGuide, "## Anti-patterns\nSleeping without polling.\n\n", "", 1)
	writeSkill(t, root, skillSpec{key: "no-anti", guide: strings.Replace(guide, "%s", "no-anti", 1)})
	reg := NewRegistry(RegistryOptions{})
	err := reg.Load(root)
	var pe *ProblemError
	if !errors.As(err, &pe) || pe.Section != "Anti-patterns" {
		t.Fatalf("Load error = %v, want a problem for section Anti-patterns", err)
	}
	if !strings.Contains(err.Error(), `"Anti-patterns"`) || !strings.Contains(err.Error(), "SKILL.md") {
		t.Errorf("error text = %v", err)
	}
	if _, ok := reg.Get("no-anti"); ok {
		t.Error("the skill without Anti-patterns was registered")
	}
}

func TestSkills_AC2_everyRequiredSectionIsChecked(t *testing.T) {
	for _, tc := range []struct{ section, heading string }{
		{"Setup", "## Setup\nStart the service.\n\n"},
		{"Pattern", "## Pattern\nInject, then poll.\n\n"},
		{"What to assert", "## What to assert\nCounts match.\n\n"},
		{"Example", "## Example\nSee examples/.\n"},
	} {
		t.Run(tc.section, func(t *testing.T) {
			root := t.TempDir()
			guide := strings.Replace(strings.Replace(goodGuide, tc.heading, "", 1), "%s", "sec-test", 1)
			writeSkill(t, root, skillSpec{key: "sec-test", guide: guide})
			err := NewRegistry(RegistryOptions{}).Load(root)
			if err == nil || !strings.Contains(err.Error(), `"`+tc.section+`"`) {
				t.Fatalf("Load error = %v, want section %q named", err, tc.section)
			}
		})
	}
	t.Run("When to use", func(t *testing.T) {
		root := t.TempDir()
		guide := "# Skill: when\n\nThis is a skill.\n\n## Setup\nA\n\n## Pattern\nB\n\n## What to assert\nC\n\n## Anti-patterns\nD\n\n## Example\nE\n"
		writeSkill(t, root, skillSpec{key: "when", guide: guide})
		err := NewRegistry(RegistryOptions{}).Load(root)
		if err == nil || !strings.Contains(err.Error(), `"When to use"`) {
			t.Fatalf("Load error = %v", err)
		}
	})
	t.Run("an empty section does not count", func(t *testing.T) {
		root := t.TempDir()
		guide := strings.Replace(strings.Replace(goodGuide, "Sleeping without polling.", "", 1), "%s", "empty-sec", 1)
		writeSkill(t, root, skillSpec{key: "empty-sec", guide: guide})
		if err := NewRegistry(RegistryOptions{}).Load(root); err == nil || !strings.Contains(err.Error(), `"Anti-patterns"`) {
			t.Fatalf("Load error = %v", err)
		}
	})
	t.Run("a heading inside a code fence is not a section", func(t *testing.T) {
		root := t.TempDir()
		guide := strings.Replace(goodGuide, "## Anti-patterns\nSleeping without polling.\n\n", "```\n## Anti-patterns\nx\n```\n\n", 1)
		writeSkill(t, root, skillSpec{key: "fenced", guide: strings.Replace(guide, "%s", "fenced", 1)})
		if err := NewRegistry(RegistryOptions{}).Load(root); err == nil || !strings.Contains(err.Error(), `"Anti-patterns"`) {
			t.Fatalf("Load error = %v", err)
		}
	})
}

func TestSkills_AC2_keyMustEqualTheFolderNameAndManifestFieldsAreStrict(t *testing.T) {
	root := t.TempDir()
	dir := writeSkill(t, root, skillSpec{key: "alpha-one"})
	if err := os.Rename(dir, filepath.Join(root, "other-name")); err != nil {
		t.Fatal(err)
	}
	err := NewRegistry(RegistryOptions{}).Load(root)
	if err == nil || !strings.Contains(err.Error(), "/key") || !strings.Contains(err.Error(), "other-name") {
		t.Fatalf("Load error = %v, want /key and the folder name", err)
	}

	root = t.TempDir()
	writeSkill(t, root, skillSpec{key: "typo", extra: "bogusField: 1\n"})
	err = NewRegistry(RegistryOptions{}).Load(root)
	if err == nil || !errors.Is(err, ErrInvalidSkill) {
		t.Fatalf("a manifest with an unknown field loaded: %v", err)
	}

	root = t.TempDir()
	writeFile(t, filepath.Join(root, "broken", FileSkillYAML), "key: [unclosed\n")
	if err := NewRegistry(RegistryOptions{}).Load(root); err == nil || !strings.Contains(err.Error(), "YAML") {
		t.Fatalf("broken YAML: %v", err)
	}
}

func TestSkills_AC2_aFolderWithoutSkillYamlIsNotASkill(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "roles", "qa", "prompt.md"), "x")
	writeFile(t, filepath.Join(root, "README.md"), "x")
	writeSkill(t, root, skillSpec{key: "real-one"})
	reg := NewRegistry(RegistryOptions{})
	if err := reg.Load(root); err != nil {
		t.Fatal(err)
	}
	if got := keysOf(reg.Catalog()); len(got) != 1 || got[0] != "real-one" {
		t.Fatalf("catalog = %v", got)
	}
	if err := reg.Load(filepath.Join(root, "missing")); err == nil {
		t.Error("a missing skills folder loaded")
	}
}

func TestSkills_AC1_digestCoversEveryFileAndIgnoresVCSAndCaches(t *testing.T) {
	root := t.TempDir()
	dir := writeSkill(t, root, skillSpec{key: "dig-test"})
	d1, err := DigestDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, ".git", "HEAD"), "x")
	writeFile(t, filepath.Join(dir, "node_modules", "x.js"), "x")
	if d2, _ := DigestDir(dir); d2 != d1 {
		t.Error("VCS metadata and dependency caches changed the digest")
	}
	writeFile(t, filepath.Join(dir, "templates", "t.tmpl"), "x")
	d3, _ := DigestDir(dir)
	if d3 == d1 {
		t.Error("a new file did not change the digest")
	}
	writeFile(t, filepath.Join(dir, "templates", "t.tmpl"), "y")
	if d4, _ := DigestDir(dir); d4 == d3 {
		t.Error("an edited file did not change the digest")
	}
}

func TestSkills_AC1_syncKeepsRuntimeMaturityAtTheSameVersionAndTakesANewVersion(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeSkill(t, root, skillSpec{key: "mat-test", maturity: "experimental"})
	store := NewMemStore()
	reg := NewRegistry(RegistryOptions{Store: store})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMaturity(ctx, "mat-test", "approved", nil); err != nil {
		t.Fatal(err)
	}
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	if got := manifest(t, reg, "mat-test").Maturity; got != "approved" {
		t.Fatalf("same version: maturity = %s, want the catalog's approved", got)
	}
	writeSkill(t, root, skillSpec{key: "mat-test", maturity: "experimental", version: "1.1.0"})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	if got := manifest(t, reg, "mat-test").Maturity; got != "experimental" {
		t.Fatalf("new version: maturity = %s, want the manifest's experimental", got)
	}
	if err := reg.Deprecate(ctx, "mat-test"); err != nil {
		t.Fatal(err)
	}
	writeSkill(t, root, skillSpec{key: "mat-test", maturity: "approved", version: "1.2.0"})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	if got := manifest(t, reg, "mat-test").Maturity; got != "deprecated" {
		t.Fatalf("deprecated skill came back as %s after a sync", got)
	}
}

func keysOf(sk []*Skill) []string {
	out := make([]string, len(sk))
	for i, s := range sk {
		out[i] = s.Key()
	}
	return out
}

func copyTree(t testing.TB, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
