package s09execute_test

import (
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
)

// runnerRow is what the table expects of one runner in SKILLS.md.
type runnerRow struct {
	argv     string
	env      map[string]string
	isolated string
}

var runnerTable = map[common.Runner]runnerRow{
	common.RunnerGotest:       {argv: "go test ./pkg/a ./pkg/b -json -count=1 -coverprofile=.qa/out/coverage.out", isolated: "go test -json -count=1 -run ^TestX$ ./pkg/a"},
	common.RunnerVitest:       {argv: "npx vitest run web/a.test.ts web/b.test.ts --reporter=junit --outputFile=.qa/out/junit.xml --coverage.enabled=true --coverage.reporter=lcov --coverage.reportsDirectory=.qa/out/coverage", isolated: "npx vitest run --reporter=junit --outputFile=.qa/out/retry-2/junit.xml -t TestX ./pkg/a"},
	common.RunnerJest:         {argv: "npx jest --ci web/a.test.ts web/b.test.ts --reporters=default --reporters=jest-junit --coverage --coverageReporters=lcov --coverageDirectory=.qa/out/coverage", env: map[string]string{"JEST_JUNIT_OUTPUT_FILE": ".qa/out/junit.xml"}, isolated: "npx jest --ci --reporters=jest-junit -t TestX ./pkg/a"},
	common.RunnerPytest:       {argv: "python -m pytest tests/a.py tests/b.py --junitxml=.qa/out/junit.xml --cov --cov-report=xml:.qa/out/coverage.xml", isolated: "python -m pytest --junitxml=.qa/out/retry-2/junit.xml -k TestX ./pkg/a"},
	common.RunnerJunit:        {argv: "mvn -B test", isolated: "mvn -B test -Dtest=./pkg/a#TestX"},
	common.RunnerPlaywright:   {argv: "npx playwright test e2e/a.spec.ts e2e/b.spec.ts --reporter=junit --output=.qa/out/pw", env: map[string]string{"PLAYWRIGHT_BASE_URL": "http://env.test", "PLAYWRIGHT_JUNIT_OUTPUT_NAME": ".qa/out/junit.xml"}, isolated: "npx playwright test --reporter=junit --output=.qa/out/retry-2/pw --grep TestX ./pkg/a"},
	common.RunnerSchemathesis: {argv: "schemathesis run api/a.yaml api/b.yaml --base-url=http://env.test --checks=all --junit-xml=.qa/out/junit.xml"},
	common.RunnerSpectral:     {argv: "spectral lint api/a.yaml api/b.yaml --format=junit --output=.qa/out/junit.xml"},
	common.RunnerOasdiff:      {argv: "oasdiff breaking api/a.yaml api/b.yaml --format=junit"},
	common.RunnerPact:         {argv: "pact-run --flag"},
	common.RunnerK6:           {argv: "k6 run perf/a.js perf/b.js --summary-export=.qa/out/k6-summary.json"},
	common.RunnerZap:          {argv: "zap-baseline.py -t http://env.test -J .qa/out/zap.json -r .qa/out/zap.html -I"},
	common.RunnerAxe:          {argv: "npx axe api/a.yaml api/b.yaml --save .qa/out/axe.json"},
	common.RunnerLostpixel:    {argv: "npx lost-pixel"},
	common.RunnerPromptfoo:    {argv: "npx promptfoo eval evals/a.yaml evals/b.yaml -o .qa/out/promptfoo.json"},
	common.RunnerTwoway:       {argv: "twoway run voice/a.yaml voice/b.yaml"},
	common.RunnerCli:          {argv: "mytool --flag"},
	common.RunnerHttp:         {argv: "mytool --flag"},
	common.RunnerCustom:       {argv: "mytool --flag"},
}

// TestS09Execute_AC7_everyRunnerInSkillsMdIsParameterized checks the argv,
// environment and isolated re-run of every runner a skill manifest may name.
func TestS09Execute_AC7_everyRunnerInSkillsMdIsParameterized(t *testing.T) {
	for _, r := range common.Runner("").Values() {
		row, ok := runnerTable[r]
		if !ok {
			t.Errorf("runner %s has no row in the table: add its expectations", r)
			continue
		}
		t.Run(string(r), func(t *testing.T) {
			spec, ok := runners.For(r)
			if !ok {
				t.Fatalf("runners has no spec for %s", r)
			}
			targets := []string{"./pkg/a", "./pkg/b"}
			switch r {
			case common.RunnerVitest, common.RunnerJest:
				targets = []string{"web/a.test.ts", "web/b.test.ts"}
			case common.RunnerPytest:
				targets = []string{"tests/a.py", "tests/b.py"}
			case common.RunnerPlaywright:
				targets = []string{"e2e/a.spec.ts", "e2e/b.spec.ts"}
			case common.RunnerSchemathesis, common.RunnerSpectral, common.RunnerOasdiff, common.RunnerAxe:
				targets = []string{"api/a.yaml", "api/b.yaml"}
			case common.RunnerK6:
				targets = []string{"perf/a.js", "perf/b.js"}
			case common.RunnerPromptfoo:
				targets = []string{"evals/a.yaml", "evals/b.yaml"}
			case common.RunnerTwoway:
				targets = []string{"voice/a.yaml", "voice/b.yaml"}
			}
			cmd := ""
			if spec.DefaultCommand == "" {
				cmd = "mytool --flag"
				if r == common.RunnerPact {
					cmd = "pact-run --flag"
				}
			}
			p := runners.Params{Command: cmd, Targets: targets, BaseURL: "http://env.test"}
			argv, err := spec.Argv(p)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(argv, " "); got != row.argv {
				t.Errorf("argv\n got %q\nwant %q", got, row.argv)
			}
			env := spec.Env(p)
			for k, v := range row.env {
				if env[k] != v {
					t.Errorf("env %s = %q, want %q", k, env[k], v)
				}
			}
			if env["QA_BASE_URL"] != "http://env.test" || env["QA_OUT_DIR"] != ".qa/out" {
				t.Errorf("every runner gets the base URL and the out dir: %v", env)
			}
			iso := spec.Isolated(runners.Params{OutDir: ".qa/out/retry-2"}, runners.TestRef{Class: "./pkg/a", Name: "TestX"})
			if row.isolated == "" {
				if iso != nil || spec.CanIsolate() {
					t.Errorf("%s cannot isolate a test, got %v", r, iso)
				}
			} else if got := strings.Join(iso, " "); got != row.isolated {
				t.Errorf("isolated\n got %q\nwant %q", got, row.isolated)
			}
		})
	}
	if got := len(runnerTable); got != len(common.Runner("").Values()) {
		t.Errorf("table has %d rows for %d runners", got, len(common.Runner("").Values()))
	}
}

func TestS09Execute_AC7_commandPlaceholdersAndExistingFlags(t *testing.T) {
	spec, _ := runners.For(common.RunnerGotest)
	argv, err := spec.Argv(runners.Params{Command: "go test ./... -run 'Redis|Kafka' -json", BaseURL: "http://e"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(argv, " "); got != "go test ./... -run Redis|Kafka -json -count=1 -coverprofile=.qa/out/coverage.out" {
		t.Errorf("a flag the manifest sets is not repeated, and a command without {targets} is left alone: %q", got)
	}
	argv, _ = spec.Argv(runners.Params{Command: "go test -tags integration {targets} -run X", Targets: []string{"./a"}})
	if !slices.Contains(argv, "./a") || slices.Contains(argv, "{targets}") {
		t.Errorf("argv = %v", argv)
	}
	k6, _ := runners.For(common.RunnerK6)
	argv, _ = k6.Argv(runners.Params{Command: "k6 run --env URL={baseUrl} --out json={outDir}/k6.json perf/a.js", BaseURL: "http://e"})
	if got := strings.Join(argv, " "); !strings.Contains(got, "--env URL=http://e") || !strings.Contains(got, "json=.qa/out/k6.json") {
		t.Errorf("placeholders = %q", got)
	}
	if _, err := spec.Argv(runners.Params{Command: "go test 'open"}); err == nil {
		t.Error("an unterminated quote is an error")
	}
	cli, _ := runners.For(common.RunnerCli)
	if _, err := cli.Argv(runners.Params{}); err == nil {
		t.Error("a runner without a default needs a command")
	}
}

func TestS09Execute_AC7_everyRunnerNameIsCovered(t *testing.T) {
	want := []string{}
	for _, r := range common.Runner("").Values() {
		want = append(want, string(r))
	}
	got := runners.Names()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("runners.Names() = %v, want %v", got, want)
	}
	if len(runners.All()) != len(want) {
		t.Errorf("All() = %d specs", len(runners.All()))
	}
}
