package scout_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/datatypes"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
)

func TestScout_AC1_goServiceReport(t *testing.T) {
	rep := scanFixture(t, "go-service", scout.Options{})

	if !contains(rep.Languages, "go") || !contains(rep.Frameworks, "chi") {
		t.Errorf("languages %v frameworks %v, want go and chi", rep.Languages, rep.Frameworks)
	}
	for _, target := range []string{"test", "run", "seed"} {
		if !contains(rep.MakeTargets, target) {
			t.Errorf("makeTargets %v lack %q", rep.MakeTargets, target)
		}
	}
	caps := map[string][]string{}
	for _, cs := range rep.ComposeServices {
		caps[cs.Name] = cs.Capabilities
	}
	if !contains(caps["postgres"], "db") || !contains(caps["redis"], "redis") {
		t.Errorf("compose capabilities %v, want postgres=db and redis=redis", caps)
	}
	if len(rep.OpenAPIFiles) != 1 || rep.OpenAPIFiles[0] != "api/openapi.yaml" {
		t.Errorf("openapiFiles %v, want exactly api/openapi.yaml", rep.OpenAPIFiles)
	}
	if len(rep.TestRootDetails) != 1 || rep.TestRootDetails[0].Path != "test/" || !contains(rep.TestRootDetails[0].Frameworks, "gotest") {
		t.Errorf("test roots %+v, want test/ with gotest", rep.TestRootDetails)
	}
	if !contains(rep.TestRoots, "test/") {
		t.Errorf("testRoots %v lack test/", rep.TestRoots)
	}
	if len(rep.Services) != 1 || !contains(rep.Services[0].Kinds, "api") || !contains(rep.Services[0].Kinds, "consumer") {
		t.Errorf("services %+v, want one service of kinds api+consumer", rep.Services)
	}

	if _, ok := proposal(rep, "memory", "build_run", "make run"); !ok {
		t.Errorf("no memory build_run 'make run' in %+v", rep.Proposals)
	}
	if _, ok := proposal(rep, "memory", "test_commands", "make test"); !ok {
		t.Errorf("no memory test_commands 'make test'")
	}
	if _, ok := proposal(rep, "test_command", "", "make test"); !ok {
		t.Errorf("no test_command 'make test'")
	}
	if !proposalWithPrefix(rep, "environment", "local-compose") {
		t.Errorf("no environment proposal local-compose")
	}
	for _, key := range []string{"gotest-unit", "redis-inject"} {
		if !hasSkill(rep, key) {
			t.Errorf("no skill proposal %q", key)
		}
	}
	if rep.Truncated {
		t.Errorf("a small fixture was truncated: %s", rep.TruncatedWhy)
	}
	if rep.SCM != common.ScmLocalFs {
		t.Errorf("scm %q, want local_fs", rep.SCM)
	}
}

func TestScout_AC2_loggerServiceHasNoBrowserOrVoiceSkills(t *testing.T) {
	rep := scanFixture(t, "logger-service", scout.Options{})

	for _, key := range []string{"playwright-ui", "twoway-voice-e2e"} {
		if hasSkill(rep, key) {
			t.Errorf("logger-service got skill proposal %q", key)
		}
	}
	if len(rep.VoicePaths) != 0 {
		t.Errorf("voicePaths %v, want none", rep.VoicePaths)
	}
	for _, p := range rep.Proposals {
		if p.Kind == "skill" && (strings.Contains(p.Body, "playwright") || strings.Contains(p.Body, "twoway") || strings.Contains(p.Body, "axe")) {
			t.Errorf("browser or voice skill proposed: %+v", p)
		}
	}
	if len(rep.Services) != 1 || !contains(rep.Services[0].Kinds, "logger") || contains(rep.Services[0].Kinds, "ui") {
		t.Errorf("services %+v, want a logger without ui", rep.Services)
	}
}

func TestScout_AC3_unchangedAndConflict(t *testing.T) {
	existing := func(body string) scout.Options {
		return scout.Options{Existing: scout.Existing{Memory: []common.MemoryEntry{
			{ID: "m1", Section: common.MemorySectionBuildRun, Body: body, Status: common.MemoryStatusActive},
		}}}
	}

	same := scanFixture(t, "go-service", existing("make run"))
	d, ok := diffEntry(same, "memory", "build_run")
	if !ok || d.State != scout.DiffUnchanged {
		t.Fatalf("build_run diff %+v, want unchanged", d)
	}
	if _, reproposed := proposal(same, "memory", "build_run", "make run"); reproposed {
		t.Errorf("an unchanged build_run was proposed again")
	}

	differs := scanFixture(t, "go-service", existing("make start"))
	d, ok = diffEntry(differs, "memory", "build_run")
	if !ok || d.State != scout.DiffConflict || d.Proposed != "make run" || d.Current != "make start" {
		t.Fatalf("build_run diff %+v, want conflict between 'make run' and 'make start'", d)
	}
	if _, kept := proposal(differs, "memory", "build_run", "make run"); !kept {
		t.Errorf("a conflicting build_run must stay in proposals so a person can choose")
	}

	fresh := scanFixture(t, "go-service", scout.Options{})
	if d, _ := diffEntry(fresh, "memory", "build_run"); d.State != scout.DiffNew {
		t.Errorf("without memory the build_run state is %q, want new", d.State)
	}
}

func TestScout_AC4_timeBudgetTruncates(t *testing.T) {
	t.Run("setup mode default of 60 s counted on a fake clock", func(t *testing.T) {
		clk := newTickClock(time.Second)
		repo := scout.Repo{Name: "big", FS: bigTree(300, 20)}
		rep, err := scout.Scan(context.Background(), "p-test", []scout.Repo{repo}, scout.Options{Mode: scout.ModeSetup, Clock: clk})
		if err != nil {
			t.Fatalf("scan: %v", err)
		}
		if !rep.Truncated || rep.TruncatedWhy != "time_budget" {
			t.Fatalf("truncated=%v reason=%q, want a time_budget truncation", rep.Truncated, rep.TruncatedWhy)
		}
		if rep.FilesListed >= 300*20 {
			t.Errorf("listed %d files, the budget should have stopped the walk", rep.FilesListed)
		}
		if rep.SCM == "" || rep.CreatedAt == nil {
			t.Errorf("a partial report must still be complete enough to persist: %+v", rep.ScoutReport)
		}
		if got := clk.elapsed(); got > 60*time.Second+10*time.Second {
			t.Errorf("scan read the clock for %s, want it to stop within the 60 s budget", got)
		}
	})

	t.Run("explicit budget on the real clock", func(t *testing.T) {
		repo := scout.Repo{Name: "big", FS: slowFS{FS: bigTree(400, 1), delay: 5 * time.Millisecond}}
		budget := 200 * time.Millisecond
		start := time.Now()
		rep, err := scout.Scan(context.Background(), "p-test", []scout.Repo{repo}, scout.Options{Mode: scout.ModeSetup, TimeBudget: budget})
		took := time.Since(start)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}
		if !rep.Truncated {
			t.Errorf("a 2 s listing under a 200 ms budget was not truncated")
		}
		if took > budget+time.Second {
			t.Errorf("scan took %s for a %s budget", took, budget)
		}
	})

	t.Run("a scan inside the budget is complete", func(t *testing.T) {
		rep := scanFixture(t, "go-service", scout.Options{Mode: scout.ModeSetup})
		if rep.Truncated {
			t.Errorf("truncated within 60 s: %s", rep.TruncatedWhy)
		}
	})
}

func TestScout_FileLimitTruncatesUnlessFull(t *testing.T) {
	repo := scout.Repo{Name: "big", FS: bigTree(60, 200)}
	rep, err := scout.Scan(context.Background(), "p", []scout.Repo{repo}, scout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Truncated || rep.TruncatedWhy != "file_limit" {
		t.Errorf("truncated=%v reason=%q, want file_limit at 10000 files", rep.Truncated, rep.TruncatedWhy)
	}
	full, err := scout.Scan(context.Background(), "p", []scout.Repo{repo}, scout.Options{Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if full.Truncated || full.FilesListed != 60*200+1 {
		t.Errorf("full scan truncated=%v listed=%d, want every file", full.Truncated, full.FilesListed)
	}
}

func TestScout_DepthLimitTruncatesUnlessFull(t *testing.T) {
	deep := strings.Repeat("d/", 14) + "x.txt"
	files := map[string]string{"go.mod": "module example.com/x\n", deep: "x"}
	if rep := scanMap(t, files, scout.Options{}); !rep.Truncated || rep.TruncatedWhy != "depth" {
		t.Errorf("default scan truncated=%v reason=%q, want depth", rep.Truncated, rep.TruncatedWhy)
	}
	if rep := scanMap(t, files, scout.Options{Full: true}); rep.Truncated {
		t.Errorf("full scan truncated at %q", rep.TruncatedWhy)
	}
}

func TestScout_CancelledContextReturnsError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := scout.Scan(ctx, "p", []scout.Repo{fixtureRepo(t, "go-service")}, scout.Options{})
	if err == nil {
		t.Fatal("a cancelled scan returned no error")
	}
}

func TestScout_InvalidInput(t *testing.T) {
	if _, err := scout.Scan(context.Background(), "p", nil, scout.Options{}); err == nil {
		t.Error("no repos: want ErrNoRepos")
	}
	if _, err := scout.Scan(context.Background(), "p", []scout.Repo{{Name: "x"}}, scout.Options{}); err == nil {
		t.Error("repo without a file system: want ErrInvalidRepo")
	}
}

func TestScout_TestFrameworkRootsAndYield(t *testing.T) {
	rep := scanFixture(t, "web-app", scout.Options{})
	got := map[string][]string{}
	for _, tr := range rep.TestRootDetails {
		got[tr.Path] = tr.Frameworks
	}
	if len(got["e2e/"]) != 1 || got["e2e/"][0] != "playwright" {
		t.Errorf("e2e/ frameworks %v, want only playwright (a spec file in a Playwright project is not a Vitest test)", got["e2e/"])
	}
	if len(got["src/"]) != 1 || got["src/"][0] != "vitest" {
		t.Errorf("src/ frameworks %v, want vitest", got["src/"])
	}
}

func TestScout_RunCommandNeverInvented(t *testing.T) {
	rep := scanMap(t, map[string]string{"main.py": "print('x')\n"}, scout.Options{})
	for _, p := range rep.Proposals {
		if p.Section == "build_run" || p.Section == "test_commands" || p.Kind == "test_command" {
			t.Errorf("scout invented %+v for a repository with no commands", p)
		}
	}
}

func TestScout_RunCommandOrder(t *testing.T) {
	compose := "services:\n  db:\n    image: postgres:16\n"
	rep := scanMap(t, map[string]string{"docker-compose.yml": compose}, scout.Options{})
	if _, ok := proposal(rep, "memory", "build_run", "docker compose up"); !ok {
		t.Errorf("compose alone should propose 'docker compose up': %+v", rep.Proposals)
	}
	rep = scanMap(t, map[string]string{"README.md": "# x\n\n## Run\n\n```sh\nnpm install\n./start.sh\n```\n"}, scout.Options{})
	if _, ok := proposal(rep, "memory", "build_run", "./start.sh"); !ok {
		t.Errorf("an install line must not become build_run: %+v", rep.Proposals)
	}
}

func TestScout_TestCommandSources(t *testing.T) {
	ci := "jobs:\n  t:\n    steps:\n      - run: |\n          go vet ./...\n          go test -race ./... \\\n            -count=1\n"
	rep := scanMap(t, map[string]string{".github/workflows/ci.yml": ci, "go.mod": "module example.com/x\n"}, scout.Options{})
	if _, ok := proposal(rep, "memory", "test_commands", "go test -race ./... -count=1"); !ok {
		t.Errorf("CI step not proposed: %+v steps=%+v", rep.Proposals, rep.CITestSteps)
	}
	if len(rep.CITestSteps) != 1 {
		t.Errorf("ciTestSteps %+v, want exactly the go test line", rep.CITestSteps)
	}

	rep = scanMap(t, map[string]string{"README.md": "# x\n\n## Testing\n\n```\n$ pytest -q\nnot a command line\n```\n"}, scout.Options{})
	if _, ok := proposal(rep, "memory", "test_commands", "pytest -q"); !ok {
		t.Errorf("README test command not proposed: %+v", rep.Proposals)
	}
	for _, p := range rep.Proposals {
		if strings.Contains(p.Body, "not a command") {
			t.Errorf("prose in an unlabelled block became a command: %+v", p)
		}
	}

	rep = scanMap(t, map[string]string{"Makefile": "test:\n\tgo test ./...\n", ".github/workflows/ci.yml": ci}, scout.Options{})
	for _, p := range rep.Proposals {
		if p.Kind == "test_command" && p.Body != "make test" {
			t.Errorf("a Makefile test target outranks CI steps, got %+v", p)
		}
	}
}

func TestScout_CIFlavours(t *testing.T) {
	cases := map[string]struct{ file, body string }{
		"gitlab":    {".gitlab-ci.yml", "test:\n  script:\n    - pytest tests\n"},
		"bitbucket": {"bitbucket-pipelines.yml", "pipelines:\n  default:\n    - step:\n        script:\n          - npm test\n"},
		"jenkins":   {"Jenkinsfile", "pipeline { stages { stage('t') { steps { sh 'make test' } } } }\n"},
	}
	for name, c := range cases {
		rep := scanMap(t, map[string]string{c.file: c.body}, scout.Options{})
		if !contains(rep.CIFiles, c.file) || len(rep.CITestSteps) != 1 {
			t.Errorf("%s: ciFiles %v steps %+v", name, rep.CIFiles, rep.CITestSteps)
		}
	}
}

func TestScout_EnvExampleNamesNeverValues(t *testing.T) {
	rep := scanMap(t, map[string]string{".env.example": "API_KEY=value-that-must-not-leak\nexport DB_URL=postgres://u:pw-must-not-leak@h/db\n# NOTE=x\nlower=1\n"}, scout.Options{})
	if len(rep.EnvKeys) != 2 || rep.EnvKeys[0] != "API_KEY" || rep.EnvKeys[1] != "DB_URL" {
		t.Errorf("envKeys %v, want API_KEY and DB_URL", rep.EnvKeys)
	}
	raw := strings.Join(append(rep.EnvKeys, rep.EnvExamples...), " ")
	for _, p := range rep.Proposals {
		raw += " " + p.Body
	}
	if strings.Contains(raw, "must-not-leak") {
		t.Errorf("an env value reached the report: %s", raw)
	}
}

func TestScout_IgnoredDirsAreNotScanned(t *testing.T) {
	rep := scanMap(t, map[string]string{
		"node_modules/x/package.json": `{"dependencies":{"express":"1"}}`,
		"vendor/y/go.mod":             "module example.com/y\n",
		".git/config":                 "[remote]",
		"go.mod":                      "module example.com/ok\n",
	}, scout.Options{})
	if len(rep.Languages) != 1 || rep.Languages[0] != "go" || len(rep.Frameworks) != 0 {
		t.Errorf("languages %v frameworks %v: ignored directories were read", rep.Languages, rep.Frameworks)
	}
	if rep.FilesListed != 1 {
		t.Errorf("listed %d files, want 1", rep.FilesListed)
	}
}

func TestScout_ConnectorsFromRemotesAndCommits(t *testing.T) {
	repo := fixtureRepo(t, "go-service")
	repo.Remotes = []string{"git@github.com:acme/orders.git"}
	repo.CommitSubjects = []string{"FQA-12 fix", "FQA-13: more", "ABC-1 other", "bump UTF-8 handling", "SHA-256 sums"}
	rep, err := scout.Scan(context.Background(), "p", []scout.Repo{repo}, scout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := proposal(rep, "connector", "", "scm: github"); !ok {
		t.Errorf("no scm connector in %+v", rep.Proposals)
	}
	if _, ok := proposal(rep, "connector", "", "jira: FQA"); !ok {
		t.Errorf("no jira connector (UTF and SHA must not count) in %+v", rep.Proposals)
	}

	existing := scout.Existing{Connectors: []string{"scm: bitbucket", "jira: FQA"}}
	repo2 := repo
	rep, _ = scout.Scan(context.Background(), "p", []scout.Repo{repo2}, scout.Options{Existing: existing})
	if d, _ := diffEntry(rep, "connector", ""); d.State != scout.DiffConflict || d.Current != "scm: bitbucket" {
		t.Errorf("scm diff %+v, want conflict with scm: bitbucket", d)
	}
}

func TestScout_MultipleReposPrefixPaths(t *testing.T) {
	rep, err := scout.Scan(context.Background(), "p", []scout.Repo{fixtureRepo(t, "go-service"), fixtureRepo(t, "python-service")}, scout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(rep.OpenAPIFiles, "go-service/api/openapi.yaml") || !contains(rep.TestRoots, "python-service/tests/") {
		t.Errorf("paths not prefixed by repository: %v %v", rep.OpenAPIFiles, rep.TestRoots)
	}
	if !contains(rep.Repos, "go-service") || !contains(rep.Repos, "python-service") {
		t.Errorf("repos %v", rep.Repos)
	}
	if _, ok := proposal(rep, "memory", "build_run", "make -C go-service run"); !ok {
		t.Errorf("build_run must name its repository: %+v", rep.Proposals)
	}
}

func TestScout_ServiceUnitsUnderServices(t *testing.T) {
	rep := scanMap(t, map[string]string{
		"services/web/package.json": `{"dependencies":{"react":"19"}}`,
		"services/web/index.html":   "<html>",
		"services/api/go.mod":       "module example.com/api\n\nrequire github.com/go-chi/chi/v5 v5.0.0\n",
	}, scout.Options{})
	kinds := map[string][]string{}
	for _, s := range rep.Services {
		kinds[s.Name] = s.Kinds
	}
	if !contains(kinds["web"], "ui") || !contains(kinds["api"], "api") || contains(kinds["api"], "ui") {
		t.Errorf("service kinds %v", kinds)
	}
}

func TestScout_ScmFSScansAHostedRepository(t *testing.T) {
	scm := fakes.NewScm()
	scm.SetFile("main", "go.mod", []byte("module example.com/h\n\nrequire github.com/go-chi/chi/v5 v5.0.0\n"))
	scm.SetFile("main", "Makefile", []byte("run:\n\tgo run .\n\ntest:\n\tgo test ./...\n"))
	scm.SetFile("main", "test/a_test.go", []byte("package test\n"))
	repo := scout.Repo{Name: "hosted", SCM: common.ScmGithub, FS: scout.ScmFS(context.Background(), scm, "main")}
	rep, err := scout.Scan(context.Background(), "p", []scout.Repo{repo}, scout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.SCM != common.ScmGithub || !contains(rep.Frameworks, "chi") || !contains(rep.TestRoots, "test/") {
		t.Errorf("hosted scan: scm %q frameworks %v testRoots %v", rep.SCM, rep.Frameworks, rep.TestRoots)
	}
	if _, ok := proposal(rep, "memory", "build_run", "make run"); !ok {
		t.Errorf("no build_run from a hosted repository: %+v", rep.Proposals)
	}
}

func TestScout_ReportStaysSchemaValid(t *testing.T) {
	for _, name := range fixtureNames {
		raw, err := json.Marshal(scanFixture(t, name, scout.Options{}))
		if err != nil {
			t.Fatal(err)
		}
		row := models.ScoutRun{Report: datatypes.JSON(raw)}
		if err := row.BeforeSave(nil); err != nil {
			t.Errorf("%s: report does not validate against schemas/scout-report.json: %v", name, err)
		}
	}
}

func TestScout_GoModIndirectDependenciesAreNotFrameworks(t *testing.T) {
	mod := "module example.com/x\n\nrequire (\n\tgithub.com/go-chi/chi/v5 v5.0.0\n\tgoogle.golang.org/grpc v1.69.4 // indirect\n)\n"
	rep := scanMap(t, map[string]string{"go.mod": mod}, scout.Options{})
	if len(rep.Frameworks) != 1 || rep.Frameworks[0] != "chi" {
		t.Errorf("frameworks %v, want only chi", rep.Frameworks)
	}
}

func TestScout_ServiceKindEvidence(t *testing.T) {
	kindsOf := func(files map[string]string) []string {
		rep := scanMap(t, files, scout.Options{})
		var all []string
		for _, s := range rep.Services {
			all = append(all, s.Kinds...)
		}
		return all
	}
	noBroker := map[string]string{"go.mod": "module example.com/x\n", "internal/consumer/c.go": "package consumer\n"}
	if k := kindsOf(noBroker); contains(k, "consumer") {
		t.Errorf("a package named consumer without a broker is not a consumer: %v", k)
	}
	withBroker := map[string]string{"go.mod": "module example.com/x\n\nrequire github.com/redis/go-redis/v9 v9.0.0\n", "internal/consumer/c.go": "package consumer\n"}
	if k := kindsOf(withBroker); !contains(k, "consumer") {
		t.Errorf("a consumer package with a redis client must be a consumer: %v", k)
	}
	utilityFile := map[string]string{"package.json": `{"dependencies":{"react":"19"}}`, "src/logger.ts": "export {}", "index.html": "<html>"}
	if k := kindsOf(utilityFile); contains(k, "logger") || !contains(k, "ui") {
		t.Errorf("a logger.ts helper in a web app is not a logger service: %v", k)
	}
	loggerDir := map[string]string{"go.mod": "module example.com/x\n", "cmd/logger/main.go": "package main\n"}
	if k := kindsOf(loggerDir); !contains(k, "logger") {
		t.Errorf("a cmd/logger directory is a logger: %v", k)
	}
	testPathsDoNotCount := map[string]string{"go.mod": "module example.com/x\n", "test/voice/v_test.go": "package v\n", "docs/sip/readme.txt": "x"}
	if rep := scanMap(t, testPathsDoNotCount, scout.Options{}); len(rep.VoicePaths) != 0 {
		t.Errorf("voice paths in test and docs trees counted: %v", rep.VoicePaths)
	}
}

func TestScout_SymlinksAreNotFollowed(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "README.md"), []byte("# x\n\n## Run\n\n```sh\nmake secret-outside\n```\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "README.md"), filepath.Join(repo, "README.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "linked")); err != nil {
		t.Fatal(err)
	}
	rep, err := scout.Scan(context.Background(), "p", []scout.Repo{{Name: "r", FS: os.DirFS(repo)}}, scout.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.RunCommands) != 0 || rep.FilesListed != 1 {
		t.Errorf("a symlink was followed: commands %v, files listed %d", rep.RunCommands, rep.FilesListed)
	}
}
