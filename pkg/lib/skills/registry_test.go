package skills

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func keyList(ms []common.SkillManifest) string {
	k := make([]string, len(ms))
	for i, m := range ms {
		k[i] = m.Key
	}
	return strings.Join(k, ",")
}

func TestSkills_AC6_forProjectIsCatalogIntersectEnabledAtThePinnedVersion(t *testing.T) {
	ctx := context.Background()
	reg, store, root := loaded(t,
		skillSpec{key: "alpha-skill"}, skillSpec{key: "beta-skill"}, skillSpec{key: "gamma-skill"})
	enable(t, reg, projectA, "alpha-skill", "beta-skill")
	enable(t, reg, projectB, "gamma-skill")
	if err := store.SetPin(ctx, Pin{ProjectID: projectA, Key: "ghost-skill", Version: "1.0.0", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	got, err := reg.ForProject(ctx, projectA)
	if err != nil || keyList(got) != "alpha-skill,beta-skill" {
		t.Fatalf("ForProject(A) = %s, %v", keyList(got), err)
	}
	if got, _ := reg.ForProject(ctx, projectB); keyList(got) != "gamma-skill" {
		t.Errorf("ForProject(B) = %s", keyList(got))
	}
	if ok, _ := reg.Enabled(ctx, projectA, "gamma-skill"); ok {
		t.Error("gamma-skill is enabled for project A")
	}
	if ok, err := reg.Enabled(ctx, projectA, "never-heard-of"); ok || err != nil {
		t.Errorf("an unknown key: %v, %v, want false and no error", ok, err)
	}

	if err := reg.Enable(ctx, projectA, "beta-skill", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := reg.ForProject(ctx, projectA); keyList(got) != "alpha-skill" {
		t.Errorf("after disable: %s", keyList(got))
	}

	writeSkill(t, root, skillSpec{key: "alpha-skill", version: "2.0.0"})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	if got, _ := reg.ForProject(ctx, projectA); keyList(got) != "" {
		t.Errorf("a pin at 1.0.0 must not see catalog 2.0.0: %s", keyList(got))
	}
	enable(t, reg, projectA, "alpha-skill")
	if got, _ := reg.ForProject(ctx, projectA); keyList(got) != "alpha-skill" || got[0].Version != "2.0.0" {
		t.Errorf("after re-pin: %+v", got)
	}
	if _, err := reg.ForProject(ctx, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty project: %v", err)
	}
	if err := reg.Enable(ctx, projectA, "nope", true); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Enable of an unknown skill: %v", err)
	}
}

func TestSkills_AC6_forProjectCachesFor30SecondsAndSkillChangedInvalidates(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeSkill(t, root, skillSpec{key: "cache-test"})
	store := NewMemStore()
	clk := newClock()
	fb := bus.NewFakeBus("qa-worker")
	reg := NewRegistry(RegistryOptions{Store: store, Clock: clk, Bus: fb})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	if err := reg.Subscribe(fb, "qa-worker"); err != nil {
		t.Fatal(err)
	}
	if got, _ := reg.ForProject(ctx, projectA); len(got) != 0 {
		t.Fatalf("nothing enabled yet: %v", got)
	}
	if err := store.SetPin(ctx, Pin{ProjectID: projectA, Key: "cache-test", Version: "1.0.0", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	clk.Advance(29 * time.Second)
	if got, _ := reg.ForProject(ctx, projectA); len(got) != 0 {
		t.Fatalf("a change behind the registry's back must stay hidden for 30 s, saw %v", got)
	}
	clk.Advance(2 * time.Second)
	if got, _ := reg.ForProject(ctx, projectA); keyList(got) != "cache-test" {
		t.Fatalf("after 31 s the cache must refresh: %v", got)
	}

	if err := store.SetPin(ctx, Pin{ProjectID: projectA, Key: "cache-test", Version: "1.0.0", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if got, _ := reg.ForProject(ctx, projectA); len(got) != 1 {
		t.Fatal("the cache refreshed without an invalidation")
	}
	if err := fb.Publish(ctx, bus.Event{Type: bus.TypeSkillChanged, Subject: "cache-test", Data: map[string]any{"projectId": projectA, "skillKey": "cache-test", "action": "enable"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := reg.ForProject(ctx, projectA); len(got) != 0 {
		t.Fatalf("skill.changed did not invalidate the cache: %v", got)
	}
}

func TestSkills_AC6_invalidateOfOneProjectKeepsTheOthers(t *testing.T) {
	ctx := context.Background()
	reg, store, _ := loaded(t, skillSpec{key: "inv-test"})
	enable(t, reg, projectA, "inv-test")
	enable(t, reg, projectB, "inv-test")
	_, _ = reg.ForProject(ctx, projectA)
	_, _ = reg.ForProject(ctx, projectB)
	_ = store.SetPin(ctx, Pin{ProjectID: projectA, Key: "inv-test", Version: "1.0.0", Enabled: false})
	_ = store.SetPin(ctx, Pin{ProjectID: projectB, Key: "inv-test", Version: "1.0.0", Enabled: false})
	reg.Invalidate(projectA)
	if got, _ := reg.ForProject(ctx, projectA); len(got) != 0 {
		t.Error("project A was not refreshed")
	}
	if got, _ := reg.ForProject(ctx, projectB); len(got) != 1 {
		t.Error("project B lost its cache")
	}
	reg.Invalidate("")
	if got, _ := reg.ForProject(ctx, projectB); len(got) != 0 {
		t.Error("Invalidate(\"\") kept a cache")
	}
}

func TestSkills_AC6_cloneBasePackEnablesTheNamedSkillsOnceAndPublishesChanges(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	for _, k := range []string{"gotest-unit", "vitest-unit", "twoway-voice-e2e", "manual"} {
		writeSkill(t, root, skillSpec{key: k})
	}
	fb := bus.NewFakeBus("qa-api")
	reg := NewRegistry(RegistryOptions{Bus: fb})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	got, err := reg.CloneBasePack(ctx, projectA, []string{"gotest-unit", "manual", "gotest-unit"})
	if err != nil || strings.Join(got, ",") != "gotest-unit,manual" {
		t.Fatalf("CloneBasePack = %v, %v", got, err)
	}
	if list, _ := reg.ForProject(ctx, projectA); keyList(list) != "gotest-unit,manual" {
		t.Errorf("enabled = %s", keyList(list))
	}
	if n := len(fb.EventsOfType(bus.TypeSkillChanged)); n != 2 {
		t.Errorf("skill.changed events = %d, want one per skill", n)
	}
	if _, err := reg.CloneBasePack(ctx, projectA, []string{"gotest-unit", "manual"}); err != nil {
		t.Errorf("second clone: %v", err)
	}
	if list, _ := reg.ForProject(ctx, projectA); len(list) != 2 {
		t.Errorf("a repeat clone changed the set: %s", keyList(list))
	}
	if _, err := reg.CloneBasePack(ctx, projectA, []string{"twoway-voice-e2e"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("twoway-voice-e2e in the base pack: %v, want ErrInvalid", err)
	}
	if _, err := reg.CloneBasePack(ctx, projectA, []string{"not-there"}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("an unknown explicit key: %v, want ErrNotFound", err)
	}
	if _, err := reg.CloneBasePack(ctx, "", nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no project: %v", err)
	}
	def, err := reg.CloneBasePack(ctx, projectB, nil)
	if err != nil || strings.Join(def, ",") != "gotest-unit,vitest-unit,manual" {
		t.Errorf("default base pack = %v, %v: it must skip what the catalog lacks and never add twoway", def, err)
	}
}

func TestSkills_AC6_cloneBasePackRefusesADeprecatedExplicitSkillAndSkipsItByDefault(t *testing.T) {
	ctx := context.Background()
	reg, _, _ := loaded(t, skillSpec{key: "gotest-unit"})
	if err := reg.Deprecate(ctx, "gotest-unit"); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.CloneBasePack(ctx, projectA, []string{"gotest-unit"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("explicit: %v", err)
	}
	if got, err := reg.CloneBasePack(ctx, projectA, nil); err != nil || len(got) != 0 {
		t.Errorf("default: %v, %v", got, err)
	}
	if err := reg.Enable(ctx, projectA, "gotest-unit", true); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Enable of a deprecated skill: %v", err)
	}
}

func TestSkills_AC6_deprecateRemovesTheSkillFromEveryProjectButKeepsTheRow(t *testing.T) {
	ctx := context.Background()
	reg, store, _ := loaded(t, skillSpec{key: "dep-test"}, skillSpec{key: "keep-test"})
	enable(t, reg, projectA, "dep-test", "keep-test")
	enable(t, reg, projectB, "dep-test")
	_, _ = reg.ForProject(ctx, projectA)
	if err := reg.Deprecate(ctx, "dep-test"); err != nil {
		t.Fatal(err)
	}
	if got, _ := reg.ForProject(ctx, projectA); keyList(got) != "keep-test" {
		t.Errorf("A = %s", keyList(got))
	}
	if got, _ := reg.ForProject(ctx, projectB); len(got) != 0 {
		t.Errorf("B = %s", keyList(got))
	}
	row, err := store.Row(ctx, "dep-test")
	if err != nil || row.Maturity != "deprecated" || !strings.Contains(string(row.Manifest), `"deprecated"`) {
		t.Errorf("row = %+v, %v: the row must stay, marked deprecated, with the manifest saying so", row, err)
	}
	if err := reg.Deprecate(ctx, "ghost"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Deprecate of an unknown skill: %v", err)
	}
}

func TestSkills_AC6_aBundledKeyCannotShadowAProjectSkill(t *testing.T) {
	ctx := context.Background()
	store := NewMemStore()
	if err := store.PutProjectSkill(ctx, CatalogRecord{Key: "taken-key", Version: "1.0.0", Maturity: "proposed", Manifest: []byte(`{}`), Origin: OriginImported, ProjectID: projectA}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeSkill(t, root, skillSpec{key: "taken-key"})
	reg := NewRegistry(RegistryOptions{Store: store})
	if err := reg.Boot(ctx, root); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("Boot error = %v, want ErrDuplicateKey", err)
	}
	if err := store.PutProjectSkill(ctx, CatalogRecord{Key: "taken-key", ProjectID: projectB}); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("another project took the key: %v", err)
	}
	if err := store.PutProjectSkill(ctx, CatalogRecord{Key: "x"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a project skill without a project: %v", err)
	}
}

func TestSkills_AC6_dirsFromEnvAndDefaults(t *testing.T) {
	env := map[string]string{EnvSkillsDir: "/srv/skills"}
	s, i := DirsFromEnv(func(k string) string { return env[k] })
	if s != "/srv/skills" || i != DefaultImportedDir {
		t.Errorf("dirs = %s, %s", s, i)
	}
	env[EnvImportedDir] = "/vol/imported"
	if s, i = DirsFromEnv(func(k string) string { return env[k] }); i != "/vol/imported" {
		t.Errorf("dirs = %s, %s", s, i)
	}
	if s, i = DirsFromEnv(func(string) string { return "" }); s != DefaultSkillsDir || i != DefaultImportedDir {
		t.Errorf("defaults = %s, %s", s, i)
	}
}

func TestSkills_AC6_memStoreRoundTrips(t *testing.T) {
	ctx := context.Background()
	st := NewMemStore()
	if _, err := st.Row(ctx, "x"); !errors.Is(err, ports.ErrNotFound) {
		t.Error("missing row")
	}
	if err := st.SetMaturity(ctx, "x", "approved", nil); !errors.Is(err, ports.ErrNotFound) {
		t.Error("SetMaturity of a missing row")
	}
	if err := st.SyncCatalog(ctx, []CatalogRecord{{Key: "x", Version: "1.0.0", Maturity: "proposed", Manifest: []byte(`{"a":1}`)}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMaturity(ctx, "x", "approved", []byte(`{"a":2}`)); err != nil {
		t.Fatal(err)
	}
	r, _ := st.Row(ctx, "x")
	if r.Maturity != "approved" || string(r.Manifest) != `{"a":2}` || st.Syncs() != 1 {
		t.Errorf("row = %+v", r)
	}
	if pc, _ := st.ProjectCatalog(ctx, ""); len(pc) != 0 {
		t.Error("platform rows leaked into the empty project's catalog")
	}
}
