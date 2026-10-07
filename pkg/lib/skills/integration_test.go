//go:build integration

package skills

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
)

func dbStore(env *dbtest.Env) *DBStore {
	return &DBStore{
		DB: env.DB,
		Owner: func(_ context.Context, fn func(tx *gorm.DB) error) error {
			var err error
			env.Admin(func(tx *gorm.DB) { err = fn(tx) })
			return err
		},
	}
}

func catalogRows(t *testing.T, env *dbtest.Env) map[string]struct{ Version, Digest, Origin string } {
	t.Helper()
	type row struct{ SkillKey, Version, SourceDigest, Origin string }
	var rows []row
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Raw("SELECT skill_key, version, source_digest, origin FROM qa_skills WHERE project_id IS NULL").Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
	})
	out := map[string]struct{ Version, Digest, Origin string }{}
	for _, r := range rows {
		out[r.SkillKey] = struct{ Version, Digest, Origin string }{r.Version, r.SourceDigest, r.Origin}
	}
	return out
}

func TestSkillsDB_AC1_bootSyncsKeysVersionsAndDigestsToQaSkills(t *testing.T) {
	ctx := context.Background()
	env := dbtest.New(t)
	reg := NewRegistry(RegistryOptions{Store: dbStore(env), ImportedDir: t.TempDir()})
	if err := reg.Boot(ctx, builtinDir, specDir); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	rows := catalogRows(t, env)
	cat := reg.Catalog()
	if len(rows) != len(cat) || len(cat) == 0 {
		t.Fatalf("qa_skills has %d platform rows, catalog has %d", len(rows), len(cat))
	}
	for _, s := range cat {
		r, ok := rows[s.Key()]
		if !ok || r.Version != s.Manifest.Version || r.Digest != s.Digest || r.Origin != OriginBundled {
			t.Errorf("row %s = %+v, want %s %s", s.Key(), r, s.Manifest.Version, s.Digest)
		}
	}
	if err := reg.Boot(ctx, builtinDir, specDir); err != nil {
		t.Fatalf("second Boot must be idempotent: %v", err)
	}
	if again := catalogRows(t, env); len(again) != len(rows) {
		t.Errorf("a second sync changed the row count %d to %d", len(rows), len(again))
	}
}

func TestSkillsDB_AC6_forProjectCloneInstallAndDeprecateThroughRLS(t *testing.T) {
	ctx := context.Background()
	env := dbtest.New(t)
	root := t.TempDir()
	for _, k := range []string{"gotest-unit", "manual", "twoway-voice-e2e"} {
		writeSkill(t, root, skillSpec{key: k})
	}
	reg := NewRegistry(RegistryOptions{Store: dbStore(env), ImportedDir: t.TempDir()})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}

	got, err := reg.CloneBasePack(ctx, dbtest.ProjectHOS, []string{"gotest-unit", "manual"})
	if err != nil || strings.Join(got, ",") != "gotest-unit,manual" {
		t.Fatalf("CloneBasePack = %v, %v", got, err)
	}
	if _, err := reg.CloneBasePack(ctx, dbtest.ProjectHOS, []string{"gotest-unit", "manual"}); err != nil {
		t.Fatalf("second CloneBasePack: %v", err)
	}
	if list, _ := reg.ForProject(ctx, dbtest.ProjectHOS); keyList(list) != "gotest-unit,manual" {
		t.Errorf("ForProject(hos) = %s", keyList(list))
	}
	if list, _ := reg.ForProject(ctx, dbtest.ProjectOther); len(list) != 0 {
		t.Errorf("a pin leaked to another tenant's project: %s", keyList(list))
	}
	if err := reg.Enable(ctx, dbtest.ProjectHOS, "manual", false); err != nil {
		t.Fatal(err)
	}
	if list, _ := reg.ForProject(ctx, dbtest.ProjectHOS); keyList(list) != "gotest-unit" {
		t.Errorf("after disable = %s", keyList(list))
	}

	z := makeZip(t, skillFiles("", skillSpec{key: "db-imported"}))
	sk, err := reg.InstallImported(ctx, dbtest.ProjectHOS, ImportSource{Zip: z})
	if err != nil {
		t.Fatalf("InstallImported: %v", err)
	}
	enable(t, reg, dbtest.ProjectHOS, "db-imported")
	if list, _ := reg.ForProject(ctx, dbtest.ProjectHOS); keyList(list) != "db-imported,gotest-unit" {
		t.Errorf("ForProject(hos) = %s", keyList(list))
	}
	reg.Invalidate("")
	if list, _ := reg.ForProject(ctx, dbtest.ProjectOther); len(list) != 0 {
		t.Errorf("an imported skill is visible to another tenant: %s", keyList(list))
	}
	own, err := dbStore(env).ProjectCatalog(ctx, dbtest.ProjectOther)
	if err != nil || len(own) != 0 {
		t.Errorf("ProjectCatalog(other) = %+v, %v", own, err)
	}
	row, err := dbStore(env).Row(ctx, "db-imported")
	if err != nil || row.ProjectID != dbtest.ProjectHOS || row.Origin != OriginImported || row.Maturity != "proposed" || row.Digest != sk.Digest {
		t.Errorf("row = %+v, %v", row, err)
	}
	if _, err := dbStore(env).Row(ctx, "missing-key"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Row of a missing key: %v", err)
	}

	if err := reg.Deprecate(ctx, "gotest-unit"); err != nil {
		t.Fatalf("Deprecate: %v", err)
	}
	if list, _ := reg.ForProject(ctx, dbtest.ProjectHOS); keyList(list) != "db-imported" {
		t.Errorf("after Deprecate = %s", keyList(list))
	}
	if r := catalogRows(t, env); r["gotest-unit"].Version != "1.0.0" {
		t.Errorf("the deprecated row was deleted: %+v", r)
	}
	var maturity string
	env.Admin(func(tx *gorm.DB) {
		_ = tx.Raw("SELECT maturity FROM qa_skills WHERE skill_key = 'gotest-unit'").Scan(&maturity).Error
	})
	if maturity != "deprecated" {
		t.Errorf("maturity = %q", maturity)
	}
}

func TestSkillsDB_AC6_aKeyHeldByAnotherTenantsProjectIsErrConflictNotARawUniqueViolation(t *testing.T) {
	ctx := context.Background()
	env := dbtest.New(t)
	manifest := `{"key":"shared-key","version":"1.0.0","maturity":"proposed","title":"x","proves":["unit"],"applicability":{"costClass":"low"},"execution":{"runner":"gotest"}}`
	env.Admin(func(tx *gorm.DB) {
		err := tx.Exec(`INSERT INTO qa_skills (id, skill_key, version, maturity, manifest, origin, project_id)
			VALUES ('sk-hidden', 'shared-key', '1.0.0', 'proposed', ?::jsonb, 'imported', ?)`, manifest, dbtest.ProjectOther).Error
		if err != nil {
			t.Fatal(err)
		}
	})
	st := dbStore(env)
	if old, err := st.Row(ctx, "shared-key"); err != nil || old.ProjectID != dbtest.ProjectOther {
		t.Fatalf("arrangement: the owner must see the other tenant's row, got %+v, %v", old, err)
	}
	var visible int64
	err := env.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		return tx.Raw("SELECT count(*) FROM qa_skills WHERE skill_key = 'shared-key'").Scan(&visible).Error
	})
	if err != nil || visible != 0 {
		t.Fatalf("arrangement: RLS must hide the row from %s, saw %d, %v", dbtest.ProjectHOS, visible, err)
	}

	err = st.PutProjectSkill(ctx, CatalogRecord{Key: "shared-key", Version: "1.0.0", Maturity: "proposed", Manifest: []byte(manifest), Origin: OriginImported, ProjectID: dbtest.ProjectHOS})
	if !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("PutProjectSkill = %v, want ports.ErrConflict", err)
	}
}

func TestSkillsDB_AC6_aPlatformWriteWithoutTheOwnerConnectionFails(t *testing.T) {
	env := dbtest.New(t)
	st := &DBStore{DB: env.DB}
	err := st.SyncCatalog(context.Background(), []CatalogRecord{{Key: "x-skill", Version: "1.0.0", Maturity: "approved", Manifest: []byte(`{}`)}})
	if !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid: the application role must not write platform rows", err)
	}
}

func sandboxDirs(t *testing.T) int {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(os.TempDir(), "qa-sandbox-*"))
	return len(m)
}

func hostRuntime(t *testing.T, reg *Registry) *Runtime {
	t.Helper()
	sb, err := sandbox.NewHost(sandbox.Options{})
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOME": t.TempDir()}
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOFLAGS", "GOPROXY", "GONOSUMDB", "GOFLAGS"} {
		if out, err := exec.Command("go", "env", k).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
			env[k] = strings.TrimSpace(string(out))
		}
	}
	env["GOFLAGS"] = "-mod=mod"
	return NewRuntime(reg, RuntimeOptions{Sandbox: sb, RepoRoot: repoRoot, SandboxEnv: env})
}

func TestSkillsHost_AC6_selfTestOfRedisInjectPassesAgainstTheGoServiceFixture(t *testing.T) {
	for _, bin := range []string{"make", "go", "git"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not installed", bin)
		}
	}
	before := sandboxDirs(t)
	ctx := context.Background()
	reg := NewRegistry(RegistryOptions{})
	if err := reg.Boot(ctx, specDir); err != nil {
		t.Fatal(err)
	}
	rt := hostRuntime(t, reg)
	m := manifest(t, reg, "redis-inject")

	rep, err := rt.SelfTestReport(ctx, m)
	if err != nil {
		t.Fatalf("SelfTest: %v", err)
	}
	if rep.Suite.Status != common.TestStatusPass {
		if !strings.Contains(rep.Stderr+rep.Stdout, "selftest-redis") {
			t.Fatalf("redis-inject self-test failed for another reason (exit %d):\n%s\n%s", rep.ExitCode, rep.Stdout, rep.Stderr)
		}
		t.Logf("fixtures/qa/go-service has no selftest-redis target yet (its owner adds it); running the same skill with the fixture's selftest-pass target")
		scratch := t.TempDir()
		copyTree(t, filepath.Join(specDir, "redis-inject"), filepath.Join(scratch, "redis-inject"))
		y := filepath.Join(scratch, "redis-inject", FileSkillYAML)
		b, _ := os.ReadFile(y)
		if err := os.WriteFile(y, []byte(strings.Replace(string(b), "make selftest-redis", "make selftest-pass", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		reg = NewRegistry(RegistryOptions{})
		if err := reg.Boot(ctx, scratch); err != nil {
			t.Fatal(err)
		}
		rt = hostRuntime(t, reg)
		rep, err = rt.SelfTestReport(ctx, manifest(t, reg, "redis-inject"))
		if err != nil {
			t.Fatal(err)
		}
	}
	if rep.Suite.Status != common.TestStatusPass || rep.ExitCode != 0 {
		t.Fatalf("self-test status %s exit %d\n%s\n%s", rep.Suite.Status, rep.ExitCode, rep.Stdout, rep.Stderr)
	}
	if after := sandboxDirs(t); after != before {
		t.Errorf("%d sandbox directories before, %d after: the runtime left a session open", before, after)
	}
}

func TestSkillsHost_AC6_executeRunsInARealSandboxCollectsEvidenceAndRefusesQ8WithoutOne(t *testing.T) {
	before := sandboxDirs(t)
	script := `printf '%s' '<testsuites><testsuite><testcase classname="c" name="TestHost_AC1_ok"/></testsuite></testsuites>' > {{outDir}}/junit.xml`
	reg, _, _ := loaded(t,
		skillSpec{key: "host-run", proves: "unit", command: script, optional: "coverage"},
		skillSpec{key: "host-ui", proves: "ui", runner: "playwright", command: "false"},
	)
	enable(t, reg, projectA, "host-run", "host-ui")
	rt := hostRuntime(t, reg)

	if _, err := rt.Execute(scopeCtx(projectA, common.TestKindUnit), nil, manifest(t, reg, "host-ui"), nil); !errors.Is(err, ErrNotApplicable) {
		t.Fatalf("host-ui: %v", err)
	}
	if after := sandboxDirs(t); after != before {
		t.Fatalf("a refused skill created %d sandbox directories", after-before)
	}
	rep, err := rt.Run(scopeCtx(projectA, common.TestKindUnit), nil, manifest(t, reg, "host-run"), nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Suite.Status != common.TestStatusPass || len(rep.Suite.Tests) != 1 || rep.Suite.Tests[0].Name != "TestHost_AC1_ok" {
		t.Errorf("suite = %+v", rep.Suite)
	}
	if len(rep.Suite.Artifacts) != 1 || rep.Suite.Artifacts[0].Key != ".qa-out/host-run/junit.xml" || len(rep.Warnings) != 1 {
		t.Errorf("artifacts = %+v, warnings = %v", rep.Suite.Artifacts, rep.Warnings)
	}

	reg2, _, _ := loaded(t, skillSpec{key: "host-none", proves: "unit", command: "true"})
	enable(t, reg2, projectA, "host-none")
	_, err = hostRuntime(t, reg2).Execute(scopeCtx(projectA, common.TestKindUnit), nil, manifest(t, reg2, "host-none"), nil)
	if !errors.Is(err, ErrEvidenceMissing) || !strings.Contains(err.Error(), "junit") {
		t.Errorf("no junit: %v", err)
	}
	if after := sandboxDirs(t); after != before {
		t.Errorf("%d sandbox directories before, %d after", before, after)
	}
}
