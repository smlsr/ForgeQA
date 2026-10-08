package skills

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func makeZip(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func skillFiles(prefix string, s skillSpec) map[string]string {
	return map[string]string{
		prefix + FileSkillYAML:              s.yaml(),
		prefix + FileSkillMD:                fmt.Sprintf(goodGuide, s.key),
		prefix + "templates/a_test.go.tmpl": "package {{ .Package }}",
	}
}

type installFixture struct {
	reg     *Registry
	store   *MemStore
	objects *fakes.ObjectStore
	bus     *bus.FakeBus
	dir     string
}

func newInstallFixture(t *testing.T) installFixture {
	t.Helper()
	f := installFixture{store: NewMemStore(), objects: fakes.NewObjectStore(), bus: bus.NewFakeBus("qa-api"), dir: t.TempDir()}
	f.reg = NewRegistry(RegistryOptions{Store: f.store, Objects: f.objects, Bus: f.bus, ImportedDir: f.dir, AllowFileGit: true})
	root := t.TempDir()
	writeSkill(t, root, skillSpec{key: "bundled-one"})
	if err := f.reg.Boot(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSkills_AC6_installImportedZipWritesTheVolumeAndAProjectScopedProposedRow(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	z := makeZip(t, skillFiles("imp-skill/", skillSpec{key: "imp-skill", maturity: "approved"}))
	sk, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: z})
	if err != nil {
		t.Fatalf("InstallImported: %v", err)
	}
	wantDir := filepath.Join(f.dir, projectA, "imp-skill")
	if sk.Dir != wantDir || sk.Origin != OriginImported || sk.ProjectID != projectA || sk.Manifest.Maturity != common.MaturityProposed {
		t.Errorf("skill = %+v", sk)
	}
	if _, err := os.Stat(filepath.Join(wantDir, FileSkillYAML)); err != nil {
		t.Errorf("the volume has no skill.yaml: %v", err)
	}
	if d, _ := DigestDir(wantDir); d != sk.Digest {
		t.Error("digest does not match the folder")
	}
	row, err := f.store.Row(ctx, "imp-skill")
	if err != nil || row.ProjectID != projectA || row.Origin != OriginImported || row.Maturity != "proposed" || row.Digest != sk.Digest {
		t.Fatalf("row = %+v, %v", row, err)
	}
	if !strings.Contains(string(row.Manifest), `"proposed"`) {
		t.Errorf("the row's manifest keeps the uploaded maturity: %s", row.Manifest)
	}
	if got, _ := f.reg.ForProject(ctx, projectA); len(got) != 0 {
		t.Errorf("an imported skill was enabled without an explicit Enable: %s", keyList(got))
	}
	enable(t, f.reg, projectA, "imp-skill")
	if got, _ := f.reg.ForProject(ctx, projectA); keyList(got) != "imp-skill" || got[0].Maturity != common.MaturityProposed {
		t.Errorf("ForProject(A) = %+v", got)
	}
	if err := f.reg.Enable(ctx, projectB, "imp-skill", true); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("project B enabling project A's skill: %v, want ErrNotFound", err)
	}
	if got, _ := f.reg.ForProject(ctx, projectB); len(got) != 0 {
		t.Errorf("an imported skill leaked to project B: %s", keyList(got))
	}
	if n := len(f.bus.EventsOfType(bus.TypeSkillChanged)); n != 2 {
		t.Errorf("skill.changed events = %d, want import and enable", n)
	}
	page, _ := f.objects.List(ctx, "skills-imported/"+projectA+"/imp-skill/", "")
	if len(page.Items) != 1 {
		t.Errorf("the zip was not kept in the object store: %+v", page)
	}
}

func TestSkills_AC6_aRootLevelZipAndAReimportWork(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, skillFiles("", skillSpec{key: "flat-skill"}))}); err != nil {
		t.Fatalf("root-level zip: %v", err)
	}
	second := skillFiles("", skillSpec{key: "flat-skill", version: "1.1.0"})
	second["extra.txt"] = "x"
	sk, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, second)})
	if err != nil {
		t.Fatalf("reimport: %v", err)
	}
	if sk.Manifest.Version != "1.1.0" {
		t.Errorf("version = %s", sk.Manifest.Version)
	}
	if _, err := os.Stat(filepath.Join(sk.Dir, "extra.txt")); err != nil {
		t.Error("the reimport did not replace the folder")
	}
	if row, _ := f.store.Row(ctx, "flat-skill"); row.Version != "1.1.0" {
		t.Errorf("row version = %s", row.Version)
	}
	left, _ := filepath.Glob(filepath.Join(f.dir, projectA, ".staging-*"))
	if len(left) != 0 {
		t.Errorf("staging folders left behind: %v", left)
	}
}

func TestSkills_AC6_anInvalidImportIsNotWrittenAndNotRecorded(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	for name, files := range map[string]map[string]string{
		"unknown runner":  skillFiles("bad/", skillSpec{key: "bad-skill", runner: "magic"}),
		"no skill.yaml":   {"readme.md": "x"},
		"two folders":     {"a/" + FileSkillYAML: "x", "b/" + FileSkillYAML: "y"},
		"missing section": {"s/" + FileSkillYAML: skillSpec{key: "s"}.yaml(), "s/" + FileSkillMD: "# s\n\nUse when x.\n"},
	} {
		_, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, files)})
		if err == nil || !errors.Is(err, ErrInvalidSkill) {
			t.Errorf("%s: error = %v, want ErrInvalidSkill", name, err)
		}
	}
	if rows := f.store.Rows(); len(rows) != 1 || rows[0].Key != "bundled-one" {
		t.Errorf("rows = %+v: a failed import left a row", rows)
	}
	if entries, _ := os.ReadDir(filepath.Join(f.dir, projectA)); len(entries) != 0 {
		t.Errorf("a failed import left %d entries on the volume", len(entries))
	}
}

func TestSkills_AC6_zipImportRefusesAttacksAndOversizeArchives(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	good := skillFiles("g/", skillSpec{key: "g-skill"})
	cases := map[string]map[string]string{
		"parent path":   {"../escape.txt": "x"},
		"deep parent":   {"g/../../escape.txt": "x"},
		"absolute path": {"/etc/passwd": "x"},
		"backslash":     {`..\escape.txt`: "x"},
	}
	for name, extra := range cases {
		files := map[string]string{}
		for k, v := range good {
			files[k] = v
		}
		for k, v := range extra {
			files[k] = v
		}
		if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, files)}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(f.dir, "escape.txt")); err == nil {
		t.Error("an archive entry escaped the staging folder")
	}

	var link bytes.Buffer
	zw := zip.NewWriter(&link)
	h := &zip.FileHeader{Name: "g/link"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = zw.Close()
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: link.Bytes()}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("symlink: %v", err)
	}
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: []byte("not a zip")}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("not a zip: %v", err)
	}

	many := map[string]string{}
	for i := 0; i <= maxZipFiles; i++ {
		many[fmt.Sprintf("f%d", i)] = ""
	}
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, many)}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("too many files: %v", err)
	}
	big := map[string]string{"big.bin": strings.Repeat("a", maxZipFileBytes+1)}
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, big)}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a file over the limit: %v", err)
	}
}

func TestSkills_AC6_importArgumentsAreChecked(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	z := makeZip(t, skillFiles("", skillSpec{key: "arg-skill"}))
	for name, tc := range map[string]struct {
		project string
		src     ImportSource
	}{
		"no project":   {"", ImportSource{Zip: z}},
		"no source":    {projectA, ImportSource{}},
		"two sources":  {projectA, ImportSource{Zip: z, GitURL: "https://x.test/r.git"}},
		"bundled key":  {projectA, ImportSource{Zip: makeZip(t, skillFiles("", skillSpec{key: "bundled-one"}))}},
		"escaping dir": {projectA, ImportSource{GitURL: "https://x.test/r.git", SubDir: "../x"}},
	} {
		if _, err := f.reg.InstallImported(ctx, tc.project, tc.src); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, skillFiles("", skillSpec{key: "bundled-one"}))}); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("a key of the platform catalog: %v, want ErrConflict", err)
	}
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: z}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reg.InstallImported(ctx, projectB, ImportSource{Zip: z}); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("project B taking project A's key: %v, want ErrConflict", err)
	}
}

func TestSkills_AC6_gitImportRefusesUnsafeURLs(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	strict := NewRegistry(RegistryOptions{ImportedDir: t.TempDir()})
	for name, tc := range map[string]struct {
		r   *Registry
		src ImportSource
	}{
		"ssh":              {f.reg, ImportSource{GitURL: "ssh://git@x.test/r.git"}},
		"ext transport":    {f.reg, ImportSource{GitURL: "ext::sh -c id"}},
		"option injection": {f.reg, ImportSource{GitURL: "--upload-pack=id"}},
		"plain http":       {f.reg, ImportSource{GitURL: "http://x.test/r.git"}},
		"password":         {f.reg, ImportSource{GitURL: "https://u:pw@x.test/r.git"}},
		"file in prod":     {strict, ImportSource{GitURL: "file:///tmp/r"}},
		"bad ref":          {f.reg, ImportSource{GitURL: "https://x.test/r.git", Ref: "--x"}},
		"dotdot ref":       {f.reg, ImportSource{GitURL: "https://x.test/r.git", Ref: "a..b"}},
	} {
		if _, err := tc.r.InstallImported(ctx, projectA, tc.src); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestSkills_AC6_installImportedFromGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	ctx := context.Background()
	f := newInstallFixture(t)
	repo := t.TempDir()
	for name, body := range skillFiles("pack/inner/", skillSpec{key: "git-skill"}) {
		writeFile(t, filepath.Join(repo, name), body)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@x.test", "commit", "-qm", "skill"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	sk, err := f.reg.InstallImported(ctx, projectA, ImportSource{GitURL: "file://" + repo, Ref: "main", SubDir: "pack/inner"})
	if err != nil {
		t.Fatalf("git import: %v", err)
	}
	if sk.Key() != "git-skill" || sk.Origin != OriginImported {
		t.Errorf("skill = %+v", sk)
	}
	if _, err := os.Stat(filepath.Join(sk.Dir, ".git")); err == nil {
		t.Error("the clone's .git folder was kept")
	}
	page, _ := f.objects.List(ctx, "skills-imported/"+projectA+"/git-skill/", "")
	if len(page.Items) != 1 {
		t.Errorf("a zip of the clone was not stored: %+v", page)
	}
	if _, err := f.reg.InstallImported(ctx, projectA, ImportSource{GitURL: "file://" + filepath.Join(repo, "missing")}); err == nil {
		t.Error("cloning a missing repository succeeded")
	}
}

func TestSkills_AC6_installExperimentalReadsTheZipFromTheObjectStore(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	z := makeZip(t, skillFiles("", skillSpec{key: "learn-skill", maturity: "approved"}))
	if _, err := f.objects.Put(ctx, "learned/p-alpha/learn-skill.zip", bytes.NewReader(z), int64(len(z)), "application/zip"); err != nil {
		t.Fatal(err)
	}
	sk, err := f.reg.InstallExperimental(ctx, projectA, "learned/p-alpha/learn-skill.zip")
	if err != nil {
		t.Fatal(err)
	}
	row, _ := f.store.Row(ctx, "learn-skill")
	if sk.Origin != OriginLearned || row.Origin != OriginLearned || row.Maturity != "experimental" || row.ProjectID != projectA {
		t.Errorf("skill = %+v, row = %+v", sk, row)
	}
	if _, err := f.reg.InstallExperimental(ctx, projectA, "missing.zip"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a missing key: %v", err)
	}
	if _, err := f.reg.InstallExperimental(ctx, projectA, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("an empty key: %v", err)
	}
	if _, err := NewRegistry(RegistryOptions{}).InstallExperimental(ctx, projectA, "k"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no object store: %v", err)
	}
}

func TestSkills_AC6_anImportedSkillRunsForItsProjectAndIsDigestChecked(t *testing.T) {
	ctx := context.Background()
	f := newInstallFixture(t)
	z := makeZip(t, skillFiles("", skillSpec{key: "run-imported", proves: "unit"}))
	sk, err := f.reg.InstallImported(ctx, projectA, ImportSource{Zip: z})
	if err != nil {
		t.Fatal(err)
	}
	enable(t, f.reg, projectA, "run-imported")
	sb := fakes.NewSandbox().WithBaseFiles(map[string]string{"junit.xml": junitPass})
	rt := NewRuntime(f.reg, RuntimeOptions{Sandbox: sb})
	runCtx := scopeCtx(projectA, common.TestKindUnit)
	if _, err := rt.Execute(runCtx, nil, sk.Manifest, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	mat, err := rt.Author(runCtx, sk.Manifest, common.TestCase{ID: "c", ACIDs: []string{"AC-1"}, Path: "pkg/x"}, "go")
	if err != nil || len(mat.TemplatesRendered) != 1 || mat.TemplatesRendered[0].Content != "package x" {
		t.Errorf("Author = %+v, %v", mat, err)
	}
	if _, err := rt.Execute(scopeCtx(projectB, common.TestKindUnit), nil, sk.Manifest, nil); !errors.Is(err, ErrNotApplicable) {
		t.Errorf("another project ran it: %v", err)
	}
	writeFile(t, filepath.Join(sk.Dir, "templates", "x.tmpl"), "tamper")
	if _, err := rt.Execute(runCtx, nil, sk.Manifest, nil); !errors.Is(err, ErrDigestMismatch) {
		t.Errorf("tampered imported skill: %v, want ErrDigestMismatch", err)
	}
}

type failingPutStore struct {
	*MemStore
	err error
}

func (s *failingPutStore) PutProjectSkill(ctx context.Context, rec CatalogRecord) error {
	if s.err != nil {
		return s.err
	}
	return s.MemStore.PutProjectSkill(ctx, rec)
}

func TestSkills_AC6_aFailedReimportKeepsThePreviousInstallFolder(t *testing.T) {
	ctx := context.Background()
	mem := NewMemStore()
	store := &failingPutStore{MemStore: mem}
	dir := t.TempDir()
	reg := NewRegistry(RegistryOptions{Store: store, Objects: fakes.NewObjectStore(), Bus: bus.NewFakeBus("qa-api"), ImportedDir: dir})
	root := t.TempDir()
	writeSkill(t, root, skillSpec{key: "bundled-one"})
	if err := reg.Boot(ctx, root); err != nil {
		t.Fatal(err)
	}
	first, err := reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, skillFiles("", skillSpec{key: "keep-skill"}))})
	if err != nil {
		t.Fatalf("first install: %v", err)
	}
	before, _ := DigestDir(first.Dir)

	store.err = errors.New("database is down")
	second := skillFiles("", skillSpec{key: "keep-skill", version: "1.1.0"})
	second["extra.txt"] = "x"
	if _, err := reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, second)}); err == nil {
		t.Fatal("reimport succeeded with the store down")
	}
	if after, err := DigestDir(first.Dir); err != nil || after != before {
		t.Fatalf("the previous install folder changed: digest %s, %v, want %s", after, err, before)
	}
	if _, err := os.Stat(filepath.Join(first.Dir, "extra.txt")); err == nil {
		t.Error("the failed reimport's files are in the install folder")
	}
	if row, _ := mem.Row(ctx, "keep-skill"); row.Version != first.Manifest.Version || row.Digest != first.Digest {
		t.Errorf("row = %+v, want the first install", row)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, projectA))
	if len(entries) != 1 || entries[0].Name() != "keep-skill" {
		t.Errorf("volume entries = %v, want only keep-skill", entries)
	}

	store.err = nil
	if sk, err := reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, second)}); err != nil || sk.Manifest.Version != "1.1.0" {
		t.Fatalf("reimport after recovery: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, projectA)); len(entries) != 1 {
		t.Errorf("a successful reimport left %d entries on the volume", len(entries))
	}
}

func TestSkills_AC6_aFailedFirstInstallLeavesNoFolder(t *testing.T) {
	ctx := context.Background()
	store := &failingPutStore{MemStore: NewMemStore(), err: errors.New("database is down")}
	dir := t.TempDir()
	reg := NewRegistry(RegistryOptions{Store: store, Bus: bus.NewFakeBus("qa-api"), ImportedDir: dir})
	if _, err := reg.InstallImported(ctx, projectA, ImportSource{Zip: makeZip(t, skillFiles("", skillSpec{key: "fresh-skill"}))}); err == nil {
		t.Fatal("install succeeded with the store down")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, projectA)); len(entries) != 0 {
		t.Errorf("a failed first install left %v on the volume", entries)
	}
}
