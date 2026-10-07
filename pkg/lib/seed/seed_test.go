package seed_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

func TestSeed_BasePackNeverHoldsTheVoiceSkill(t *testing.T) {
	if slices.Contains(seed.DefaultBasePack, "twoway-voice-e2e") {
		t.Fatal("twoway-voice-e2e must never be in the base pack")
	}
	if len(seed.DefaultBasePack) != 13 {
		t.Fatalf("base pack has %d skills, want the 13 of SKILLS.md", len(seed.DefaultBasePack))
	}
}

func TestSeed_BasePackFromQAYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "qa.yaml")
	if err := os.WriteFile(path, []byte("skills:\n  basePack: [gotest-unit, manual]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := seed.BasePackFromQAYAML(path)
	if err != nil || !slices.Equal(got, []string{"gotest-unit", "manual"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if err := os.WriteFile(path, []byte("configSync: both\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = seed.BasePackFromQAYAML(path)
	if err != nil || !slices.Equal(got, seed.DefaultBasePack) {
		t.Fatalf("a qa.yaml without the key must give the default pack: %v, %v", got, err)
	}
}

func TestSeed_FindFixturesDirFindsTheRepositoryCopy(t *testing.T) {
	dir, err := seed.FindFixturesDir("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tokens.json")); err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	if _, err := seed.FindFixturesDir(t.TempDir()); err == nil {
		t.Fatal("a directory without seed-projects.json must be refused")
	}
}
