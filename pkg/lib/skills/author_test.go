package skills

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func redisRuntime(t testing.TB) (*Runtime, *Registry) {
	t.Helper()
	reg := NewRegistry(RegistryOptions{})
	if err := reg.Boot(context.Background(), specDir); err != nil {
		t.Fatal(err)
	}
	return NewRuntime(reg, RuntimeOptions{Sandbox: fakes.NewSandbox()}), reg
}

func TestSkills_AC3_authorRendersTheRedisTemplateWithTheACName(t *testing.T) {
	rt, reg := redisRuntime(t)
	m := manifest(t, reg, "redis-inject")
	c := common.TestCase{
		ID: "case-1", ACIDs: []string{"AC-1"}, Kind: common.TestKindIntegration,
		Target: "retention job", Expected: []string{"entries older than 7 days are trimmed"},
	}
	mat, err := rt.Author(context.Background(), m, c, "go")
	if err != nil {
		t.Fatalf("Author: %v", err)
	}
	if len(mat.TemplatesRendered) != 1 || mat.TemplatesRendered[0].Name != "templates/redis_inject_test.go" {
		t.Fatalf("templatesRendered = %+v, want the one rendered redis_inject_test.go", mat.TemplatesRendered)
	}
	body := mat.TemplatesRendered[0].Content
	if !strings.Contains(body, "func TestRedis_AC1_EntriesOlderThan7Days") {
		t.Errorf("rendered test does not carry the AC name TestRedis_AC1_…:\n%s", body)
	}
	if !strings.Contains(body, "// @ac AC-1") || !strings.Contains(body, "entries older than 7 days are trimmed") {
		t.Errorf("rendered test lost the AC id or the expected text:\n%s", body)
	}
	if strings.Contains(body, "{{") {
		t.Errorf("an action was left unrendered:\n%s", body)
	}
	if want := m.OutputPaths["go"]; strings.Join(mat.OutputPaths, "|") != strings.Join(want, "|") || len(want) == 0 {
		t.Errorf("outputPaths = %v, want the go globs %v", mat.OutputPaths, want)
	}
	md, _ := os.ReadFile(filepath.Join(specDir, "redis-inject", "SKILL.md"))
	if mat.SkillMD != string(md) {
		t.Error("skillMd is not the SKILL.md text")
	}
	if mat.Language != "go" || mat.SkillKey != "redis-inject" {
		t.Errorf("material = %s/%s", mat.SkillKey, mat.Language)
	}
	if strings.Join(mat.MemorySections, ",") != "build_run,services,data_and_fixtures,environments" {
		t.Errorf("memorySections = %v", mat.MemorySections)
	}
	if mat.MCPTools == nil {
		t.Error("mcpTools is nil: it must be an empty list for JSON")
	}
}

func TestSkills_AC3_fieldsWithoutDataBecomePlaceholdersAndExtraDataFillsThem(t *testing.T) {
	rt, reg := redisRuntime(t)
	m := manifest(t, reg, "redis-inject")
	c := common.TestCase{ID: "c", ACIDs: []string{"AC-2"}, Expected: []string{"malformed entry is skipped"}}
	mat, err := rt.Author(context.Background(), m, c, "go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mat.TemplatesRendered[0].Content, "<ConsumerCmd>") || !strings.Contains(mat.TemplatesRendered[0].Content, "<Stream>") {
		t.Errorf("unset fields should render as <Name>:\n%s", mat.TemplatesRendered[0].Content)
	}
	mat, err = rt.AuthorWith(context.Background(), m, c, "go", AuthorOptions{Data: map[string]any{"Stream": "events", "ConsumerCmd": "go run ./cmd/worker"}})
	if err != nil {
		t.Fatal(err)
	}
	body := mat.TemplatesRendered[0].Content
	if !strings.Contains(body, `"qa-`) || !strings.Contains(body, "-events") || !strings.Contains(body, "go run ./cmd/worker") || strings.Contains(body, "<Stream>") {
		t.Errorf("extra data was not used:\n%s", body)
	}
}

func TestSkills_AC3_languageFiltersTemplatesAndExamples(t *testing.T) {
	root := t.TempDir()
	dir := writeSkill(t, root, skillSpec{key: "lang-test", extra: ""})
	writeFile(t, filepath.Join(dir, "templates", "a_test.go.tmpl"), "package {{ .Package }} // {{ .CaseName }}")
	writeFile(t, filepath.Join(dir, "templates", "a.test.ts.tmpl"), "// ts")
	writeFile(t, filepath.Join(dir, "templates", "plain.txt.tmpl"), "{{ .SkillKey }} {{ upper (snake .Target) }} {{ pascal .Target }} {{ acName .AcId }}")
	writeFile(t, filepath.Join(dir, "examples", "one.go"), "package x")
	writeFile(t, filepath.Join(dir, "examples", "one.py"), "x = 1")
	writeFile(t, filepath.Join(dir, "examples", "bin.dat"), "a\x00b")
	reg := NewRegistry(RegistryOptions{})
	if err := reg.Boot(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(reg, RuntimeOptions{})
	c := common.TestCase{ID: "c", ACIDs: []string{"ac 12"}, Target: "retention job", Path: "pkg/lib/ret"}
	mat, err := rt.Author(context.Background(), manifest(t, reg, "lang-test"), c, "go")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range mat.TemplatesRendered {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "templates/a_test.go,templates/plain.txt" {
		t.Errorf("templates = %v, want the go and the language-neutral one", names)
	}
	if got := mat.TemplatesRendered[0].Content; got != "package ret // Lang_AC12_RetentionJob" {
		t.Errorf("rendered = %q", got)
	}
	if got := mat.TemplatesRendered[1].Content; got != "lang-test RETENTION_JOB RetentionJob AC12" {
		t.Errorf("helpers rendered = %q", got)
	}
	if len(mat.Examples) != 1 || mat.Examples[0].Name != "examples/one.go" {
		t.Errorf("examples = %+v, want only the go text example", mat.Examples)
	}
	if _, err := rt.Author(context.Background(), manifest(t, reg, "lang-test"), c, "rust"); err == nil {
		t.Error("an unsupported language was accepted")
	}
}

func TestSkills_AC3_aBrokenTemplateIsAProblemNamingTheFile(t *testing.T) {
	root := t.TempDir()
	dir := writeSkill(t, root, skillSpec{key: "tpl-bad"})
	writeFile(t, filepath.Join(dir, "templates", "bad.go.tmpl"), "{{ .Oops ")
	reg := NewRegistry(RegistryOptions{})
	if err := reg.Boot(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	_, err := NewRuntime(reg, RuntimeOptions{}).Author(context.Background(), manifest(t, reg, "tpl-bad"), common.TestCase{ID: "c", ACIDs: []string{"AC-1"}}, "go")
	if err == nil || !strings.Contains(err.Error(), "bad.go.tmpl") {
		t.Fatalf("Author error = %v", err)
	}
}

func TestSkills_AC3_templateHelpers(t *testing.T) {
	for in, want := range map[string]string{"AC-1": "AC1", "ac 12": "AC12", "ÄC-3": "C3", "": ""} {
		if got := acName(in); got != want {
			t.Errorf("acName(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"redisInject": "redis_inject", "Redis Inject-Now": "redis_inject_now", "A1": "a1", "": ""} {
		if got := snake(in); got != want {
			t.Errorf("snake(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"redis-inject": "RedisInject", "AC1 ok": "AC1Ok", "xADD stream": "XADDStream", "": ""} {
		if got := pascal(in); got != want {
			t.Errorf("pascal(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"pkg/lib/ret/x_test.go": "ret", "pkg/lib/ret": "ret", "": "qa", ".": "qa", "9lives/a.go": "p9lives",
		"internal/type/a.go": "typepkg", "my-pkg_v2": "mypkgv2", "/": "qa", "tests/__/a.go": "qa",
	} {
		if got := goPackageFor(in); got != want {
			t.Errorf("goPackageFor(%q) = %q, want %q", in, got, want)
		}
	}
}
