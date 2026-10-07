//go:build integration

package scout_test

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
)

// fixtureWant is what each of the six systems under test must yield.
type fixtureWant struct {
	languages, frameworks, makeTargets []string
	testFrameworks                     map[string][]string
	kinds                              []string
	capabilities                       []string
	openapi                            int
	voice                              bool
	skills, noSkills                   []string
	buildRun, testCommand              string
}

var fixtureWants = map[string]fixtureWant{
	"go-service": {
		languages: []string{"go"}, frameworks: []string{"chi"}, makeTargets: []string{"test", "run", "seed"},
		testFrameworks: map[string][]string{"test/": {"gotest"}}, kinds: []string{"api", "consumer"},
		capabilities: []string{"db", "redis"}, openapi: 1,
		skills: []string{"gotest-unit", "redis-inject", "db-seed-and-query"}, noSkills: []string{"playwright-ui", "twoway-voice-e2e"},
		buildRun: "make run", testCommand: "make test",
	},
	"logger-service": {
		languages: []string{"go"}, makeTargets: []string{"test", "run"},
		testFrameworks: map[string][]string{"test/": {"gotest"}}, kinds: []string{"consumer", "logger"},
		capabilities: []string{"observability"},
		skills:       []string{"gotest-unit", "observability-logs-metrics"}, noSkills: []string{"playwright-ui", "twoway-voice-e2e", "axe-a11y"},
		buildRun: "make run", testCommand: "make test",
	},
	"web-app": {
		languages: []string{"typescript"}, frameworks: []string{"react", "vite"},
		testFrameworks: map[string][]string{"src/": {"vitest"}, "e2e/": {"playwright"}}, kinds: []string{"ui"},
		skills: []string{"vitest-unit", "playwright-ui", "axe-a11y"}, noSkills: []string{"twoway-voice-e2e", "redis-inject"},
		buildRun: "pnpm dev", testCommand: "pnpm test",
	},
	"api-service": {
		languages: []string{"typescript"}, frameworks: []string{"hono"},
		testFrameworks: map[string][]string{"test/": {"vitest"}}, kinds: []string{"api"}, openapi: 1,
		skills: []string{"vitest-unit", "playwright-api", "openapi-schemathesis"}, noSkills: []string{"playwright-ui", "twoway-voice-e2e"},
		buildRun: "npm start", testCommand: "npm test",
	},
	"voice-mock": {
		languages: []string{"python"}, makeTargets: []string{"test", "run"},
		testFrameworks: map[string][]string{"test/": {"pytest"}}, kinds: []string{"voice"}, capabilities: []string{"sip"}, voice: true,
		skills: []string{"pytest-unit", "twoway-voice-e2e"}, noSkills: []string{"playwright-ui"},
		buildRun: "make run", testCommand: "make test",
	},
	"python-service": {
		languages: []string{"python"}, frameworks: []string{"fastapi"}, makeTargets: []string{"test", "run"},
		testFrameworks: map[string][]string{"tests/": {"pytest"}}, kinds: []string{"api"},
		skills: []string{"pytest-unit", "playwright-api"}, noSkills: []string{"playwright-ui", "twoway-voice-e2e"},
		buildRun: "make run", testCommand: "make test",
	},
}

func TestScout_AC5_sixFixtures(t *testing.T) {
	if len(fixtureWants) != len(fixtureNames) {
		t.Fatalf("%d expectations for %d fixtures", len(fixtureWants), len(fixtureNames))
	}
	for _, name := range fixtureNames {
		want := fixtureWants[name]
		t.Run(name, func(t *testing.T) {
			rep := scanFixture(t, name, scout.Options{Mode: scout.ModeSetup})
			if rep.Truncated {
				t.Errorf("truncated: %s", rep.TruncatedWhy)
			}
			for _, l := range want.languages {
				if !contains(rep.Languages, l) {
					t.Errorf("languages %v lack %s", rep.Languages, l)
				}
			}
			if len(rep.Languages) != len(want.languages) {
				t.Errorf("languages %v, want exactly %v", rep.Languages, want.languages)
			}
			for _, f := range want.frameworks {
				if !contains(rep.Frameworks, f) {
					t.Errorf("frameworks %v lack %s", rep.Frameworks, f)
				}
			}
			for _, m := range want.makeTargets {
				if !contains(rep.MakeTargets, m) {
					t.Errorf("makeTargets %v lack %s", rep.MakeTargets, m)
				}
			}
			for root, fws := range want.testFrameworks {
				found := false
				for _, tr := range rep.TestRootDetails {
					if tr.Path == root {
						found = true
						if len(tr.Frameworks) != len(fws) || tr.Frameworks[0] != fws[0] {
							t.Errorf("%s frameworks %v, want %v", root, tr.Frameworks, fws)
						}
					}
				}
				if !found {
					t.Errorf("test root %s missing from %+v", root, rep.TestRootDetails)
				}
			}
			var kinds []string
			for _, s := range rep.Services {
				kinds = append(kinds, s.Kinds...)
			}
			for _, k := range want.kinds {
				if !contains(kinds, k) {
					t.Errorf("service kinds %v lack %s", kinds, k)
				}
			}
			var caps []string
			for _, cs := range rep.ComposeServices {
				caps = append(caps, cs.Capabilities...)
			}
			for _, c := range want.capabilities {
				if !contains(caps, c) {
					t.Errorf("capabilities %v lack %s", caps, c)
				}
			}
			if len(rep.OpenAPIFiles) != want.openapi {
				t.Errorf("openapiFiles %v, want %d", rep.OpenAPIFiles, want.openapi)
			}
			if (len(rep.VoicePaths) > 0) != want.voice {
				t.Errorf("voicePaths %v, voice want %v", rep.VoicePaths, want.voice)
			}
			for _, s := range want.skills {
				if !hasSkill(rep, s) {
					t.Errorf("skill %s not proposed; signals %v", s, rep.Signals)
				}
			}
			for _, s := range want.noSkills {
				if hasSkill(rep, s) {
					t.Errorf("skill %s proposed but must not be", s)
				}
			}
			if _, ok := proposal(rep, "memory", "build_run", want.buildRun); !ok {
				t.Errorf("build_run %q not proposed: %+v", want.buildRun, rep.Proposals)
			}
			if _, ok := proposal(rep, "memory", "test_commands", want.testCommand); !ok {
				t.Errorf("test_commands %q not proposed", want.testCommand)
			}
		})
	}
}

func TestScout_AC5_detectionTables(t *testing.T) {
	tb, err := scout.DefaultTables()
	if err != nil {
		t.Fatalf("embedded tables: %v", err)
	}
	if _, err := scout.ParseTables([]byte("ignoreDirs: [x]\nunknownKey: 1\n")); err == nil {
		t.Error("an unknown table key was accepted")
	}
	if _, err := scout.ParseTables([]byte("testCommandPattern: '('\n")); err == nil {
		t.Error("an invalid regular expression was accepted")
	}
	seen := map[string]bool{}
	for _, r := range tb.Skills {
		if seen[r.Key] {
			t.Errorf("duplicate skill rule %q", r.Key)
		}
		seen[r.Key] = true
		if r.Confidence <= 0 || r.Confidence > 1 || r.Reason == "" {
			t.Errorf("skill rule %+v needs a confidence in (0,1] and a reason", r)
		}
	}

	type probe struct {
		name  string
		files map[string]string
		check func(scout.Report) bool
	}
	probes := []probe{
		{"go.mod chi", map[string]string{"go.mod": "module x.io/a\n\nrequire github.com/go-chi/chi/v5 v5.0.0\n"}, func(r scout.Report) bool { return contains(r.Frameworks, "chi") && contains(r.Languages, "go") }},
		{"package.json react vite", map[string]string{"package.json": `{"dependencies":{"react":"1"},"devDependencies":{"vite":"1"}}`}, func(r scout.Report) bool {
			return contains(r.Frameworks, "react") && contains(r.Frameworks, "vite") && contains(r.Languages, "javascript")
		}},
		{"tsconfig makes typescript", map[string]string{"package.json": `{}`, "tsconfig.json": `{}`}, func(r scout.Report) bool { return contains(r.Languages, "typescript") }},
		{"requirements fastapi", map[string]string{"requirements.txt": "fastapi==0.115\nuvicorn\n"}, func(r scout.Report) bool { return contains(r.Frameworks, "fastapi") }},
		{"pom spring boot", map[string]string{"pom.xml": "<artifactId>spring-boot-starter-web</artifactId>"}, func(r scout.Report) bool {
			return contains(r.Frameworks, "spring-boot") && contains(r.Languages, "java")
		}},
		{"compose images", map[string]string{"compose.yaml": "services:\n  a:\n    image: bitnami/kafka:3\n  b:\n    image: mongo\n  c:\n    image: selenium/standalone-chrome\n  d:\n    build: .\n"}, func(r scout.Report) bool {
			got := map[string][]string{}
			for _, cs := range r.ComposeServices {
				got[cs.Name] = cs.Capabilities
			}
			return contains(got["a"], "kafka") && contains(got["b"], "db") && contains(got["c"], "browser") && len(got["d"]) == 0
		}},
		{"openapi by content", map[string]string{"api/spec.yaml": "openapi: 3.1.0\ninfo: {title: t, version: '1'}\n", "api/other.yaml": "name: not-openapi\n"}, func(r scout.Report) bool { return len(r.OpenAPIFiles) == 1 && r.OpenAPIFiles[0] == "api/spec.yaml" }},
		{"migrations dirs", map[string]string{"db/migrate/001_a.sql": "x", "migrations/empty/.keep": ""}, func(r scout.Report) bool { return contains(r.Migrations, "db/migrate/") }},
		{"voice words", map[string]string{"src/sip/handler.go": "package sip\n", "docs/voice/x.md": "x", "src/server_test.go": "package s\n"}, func(r scout.Report) bool { return len(r.VoicePaths) == 1 && r.VoicePaths[0] == "src/sip/" }},
		{"voice dependency", map[string]string{"go.mod": "module x.io/a\n\nrequire github.com/emiago/sipgo v0.20.0\n"}, func(r scout.Report) bool { return contains(r.VoicePaths, "go.mod") }},
		{"junit tests", map[string]string{"src/test/java/AppTest.java": "class AppTest {}"}, func(r scout.Report) bool {
			return len(r.TestRootDetails) > 0 && contains(r.TestRootDetails[0].Frameworks, "junit")
		}},
	}
	for _, p := range probes {
		if rep := scanMap(t, p.files, scout.Options{}); !p.check(rep) {
			t.Errorf("%s: unexpected report %+v", p.name, rep.ScoutReport)
		}
	}
}

func TestScout_AC5_diffStates(t *testing.T) {
	ex := scout.Existing{
		Memory: []common.MemoryEntry{
			{Section: common.MemorySectionBuildRun, Body: "`make run`", Status: common.MemoryStatusActive},
			{Section: common.MemorySectionTestCommands, Body: "- make test\n- go vet ./...", Status: common.MemoryStatusProposed},
			{Section: common.MemorySectionServices, Body: "go-service (api): go; path .", Status: common.MemoryStatusActive},
			{Section: common.MemorySectionPurpose, Body: "Stale purpose text.", Status: common.MemoryStatusRetired},
			{Section: common.MemorySectionSeed, Body: "make seed", Status: common.MemoryStatusStale},
		},
		Areas:        []string{"Orders"},
		Environments: []string{"local-compose"},
		Skills:       []string{"gotest-unit"},
		TestCommands: []string{"make  test"},
	}
	rep := scanFixture(t, "go-service", scout.Options{Existing: ex})
	type want struct {
		kind, section string
		state         scout.DiffState
	}
	for _, w := range []want{
		{"memory", "build_run", scout.DiffUnchanged},
		{"memory", "test_commands", scout.DiffUnchanged},
		{"memory", "services", scout.DiffConflict},
		{"memory", "purpose", scout.DiffNew},
		{"memory", "seed", scout.DiffNew},
		{"environment", "", scout.DiffUnchanged},
		{"test_command", "", scout.DiffUnchanged},
	} {
		got, ok := diffEntry(rep, w.kind, w.section)
		if !ok || got.State != w.state {
			t.Errorf("%s/%s: %+v, want %s", w.kind, w.section, got, w.state)
		}
	}
	for _, d := range rep.Diff {
		switch {
		case d.Kind == "area" && d.Key == "orders" && d.State != scout.DiffUnchanged:
			t.Errorf("area orders: %+v, want unchanged (case does not matter)", d)
		case d.Kind == "skill" && d.Key == "gotest-unit" && d.State != scout.DiffUnchanged:
			t.Errorf("skill gotest-unit: %+v, want unchanged", d)
		case d.Kind == "skill" && d.Key == "redis-inject" && d.State != scout.DiffNew:
			t.Errorf("skill redis-inject: %+v, want new", d)
		case d.Kind == "memory" && d.Section == "services" && (d.Current == "" || d.Proposed == ""):
			t.Errorf("a conflict must carry both texts: %+v", d)
		}
	}
	for _, p := range rep.Proposals {
		if d, _ := diffEntry(rep, p.Kind, p.Section); p.Kind == "memory" && p.Section == "build_run" && d.State == scout.DiffUnchanged {
			t.Errorf("unchanged build_run still proposed")
		}
	}
	for _, d := range rep.Diff {
		inProposals := false
		for _, p := range rep.Proposals {
			inProposals = inProposals || (p.Kind == d.Kind && p.Section == d.Section && p.Body == d.Proposed)
		}
		if inProposals == (d.State == scout.DiffUnchanged) {
			t.Errorf("diff %+v and proposals disagree (in proposals: %v)", d, inProposals)
		}
	}
}

func TestScout_AC5_nightlyProposeOnly(t *testing.T) {
	// Covered in depth by the engine tests; this one runs it over every fixture
	// and checks that only Propose is ever called on the memory port.
	for _, name := range fixtureNames {
		e, _, _, mem := newEngine(t)
		req := scout.Request{ProjectID: "p-hos", Mode: scout.ModeNightly, Repos: []scout.Repo{fixtureRepo(t, name)}, Config: &common.ScoutConfig{Nightly: true}}
		res, err := e.Run(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, c := range mem.Calls() {
			if c.Method != "Propose" {
				t.Errorf("%s: nightly called %s", name, c.Method)
			}
		}
		for _, entry := range res.Proposed {
			if entry.Status != common.MemoryStatusProposed {
				t.Errorf("%s: entry %+v is not proposed", name, entry)
			}
		}
	}
}

func TestScout_AC5_timeBudgetCases(t *testing.T) {
	cases := []struct {
		name      string
		opts      scout.Options
		step      time.Duration
		truncated bool
	}{
		{"setup default 60 s, one second per read", scout.Options{Mode: scout.ModeSetup}, time.Second, true},
		{"setup explicit 5 s", scout.Options{Mode: scout.ModeSetup, TimeBudget: 5 * time.Second}, time.Second, true},
		{"on demand default 10 min, one second per read", scout.Options{Mode: scout.ModeOnDemand}, time.Second, true},
		{"on demand default with fast reads", scout.Options{Mode: scout.ModeOnDemand}, time.Microsecond, false},
		{"nightly default with fast reads", scout.Options{Mode: scout.ModeNightly}, time.Microsecond, false},
	}
	for _, c := range cases {
		clk := newTickClock(c.step)
		c.opts.Clock = clk
		rep, err := scout.Scan(context.Background(), "p", []scout.Repo{{Name: "big", FS: bigTree(60, 10)}}, c.opts)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if rep.Truncated != c.truncated {
			t.Errorf("%s: truncated=%v (%s), want %v", c.name, rep.Truncated, rep.TruncatedWhy, c.truncated)
		}
	}
}

func TestScout_AC5_dbStoreWritesAValidatedRun(t *testing.T) {
	env := dbtest.New(t)
	e := &scout.Engine{Store: scout.DBStore{DB: env.DB}, NewID: func() string { return "01JSCOUT00000000000000RUN1" }}
	res, err := e.Run(context.Background(), scout.Request{ProjectID: dbtest.ProjectHOS, Mode: scout.ModeOnDemand, Repos: []scout.Repo{fixtureRepo(t, "go-service")}})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	var rows []models.ScoutRun
	err = env.WithTenant(context.Background(), dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Where("id = ?", res.RunID).Find(&rows).Error
	})
	if err != nil || len(rows) != 1 || rows[0].ProjectID != dbtest.ProjectHOS || rows[0].SCM != "local_fs" {
		t.Fatalf("rows %+v err %v", rows, err)
	}
	if len(rows[0].Report) == 0 {
		t.Error("the saved row has no report")
	}
}
