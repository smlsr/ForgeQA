package runners

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// OutDir is the workspace directory every runner is told to write its reports to.
const OutDir = ".qa/out"

// Stdout kinds: what a runner's standard output is turned into.
const (
	// StdoutGoJSON is the event stream of `go test -json`; it becomes junit.xml.
	StdoutGoJSON = "gojson"
	// StdoutJUnit is a junit document printed to standard output.
	StdoutJUnit = "junit"
)

// Params parameterize one run of a runner.
type Params struct {
	// Command is the skill's execution.command; empty selects the runner default.
	Command string
	// Targets are the files, packages, specs or routes of the cases in the suite.
	Targets []string
	// BaseURL is the base URL of the environment under test.
	BaseURL string
	// OutDir is where this run writes reports; default [OutDir].
	OutDir string
}

func (p Params) out() string {
	if p.OutDir == "" {
		return OutDir
	}
	return p.OutDir
}

// TestRef names one test for an isolated re-run.
type TestRef struct {
	Class string
	Name  string
}

// Spec says how one runner is parameterized and read back.
type Spec struct {
	Runner common.Runner
	// DefaultCommand runs when the manifest has no command. It may use {targets}.
	DefaultCommand string
	// ProducesTests marks runners whose junit is mandatory evidence.
	ProducesTests bool
	// Stdout says how standard output becomes a file; empty means it does not.
	Stdout string
	// AppendTargets appends the targets to the command when it has no {targets}.
	AppendTargets bool
	// EmptyTargets replaces {targets} when the suite has none.
	EmptyTargets []string
	// TargetOf picks the target of a case; nil means the case path, then its target.
	TargetOf func(c common.TestCase) string

	flags    func(p Params) []string
	env      func(p Params) map[string]string
	isolate  func(p Params, t TestRef) []string
	junit    func(outDir string, t TestRef) string
	Evidence map[string][]string
	// Collect are workspace globs, besides [OutDir], the runner leaves files in.
	Collect []string
	// WriteScope are workspace globs, besides [OutDir], the runner writes to.
	WriteScope []string
}

// CanIsolate reports whether a failing test can be re-run on its own.
func (s Spec) CanIsolate() bool { return s.isolate != nil }

// Target returns the target of a case.
func (s Spec) Target(c common.TestCase) string {
	if s.TargetOf != nil {
		return s.TargetOf(c)
	}
	if c.Path != "" {
		return c.Path
	}
	return c.Target
}

var placeholder = regexp.MustCompile(`\{(targets|baseUrl|outDir)\}`)

// Argv builds the command line of a suite: the manifest command (or the
// default) with {targets}, {baseUrl} and {outDir} filled in, then the flags the
// runner needs to leave its evidence in the out directory. A flag the command
// already sets is left alone.
func (s Spec) Argv(p Params) ([]string, error) {
	cmd := strings.TrimSpace(p.Command)
	if cmd == "" {
		cmd = s.DefaultCommand
	}
	if cmd == "" {
		return nil, fmt.Errorf("runners: %s needs an execution.command", s.Runner)
	}
	words, err := Split(cmd)
	if err != nil {
		return nil, err
	}
	targets := p.Targets
	hasPlaceholder := false
	var argv []string
	for _, w := range words {
		if w == "{targets}" {
			hasPlaceholder = true
			if len(targets) == 0 {
				targets = s.EmptyTargets
			}
			argv = append(argv, targets...)
			continue
		}
		argv = append(argv, placeholder.ReplaceAllStringFunc(w, func(m string) string {
			switch m {
			case "{baseUrl}":
				return p.BaseURL
			case "{outDir}":
				return p.out()
			}
			return m
		}))
	}
	if !hasPlaceholder && s.AppendTargets {
		argv = append(argv, p.Targets...)
	}
	if s.flags != nil {
		own := slices.Clone(argv)
		for _, f := range s.flags(p) {
			if strings.HasSuffix(f, "=") || strings.HasSuffix(f, " ") {
				continue
			}
			argv = addFlag(argv, own, f)
		}
	}
	return argv, nil
}

// addFlag appends flag (one word, or "name value" as two words joined by a
// space) unless the command's own words already set a flag of that name. A
// flag may repeat among the flags the runner adds.
func addFlag(argv, own []string, flag string) []string {
	parts := strings.SplitN(flag, " ", 2)
	name := parts[0]
	if i := strings.IndexByte(name, '='); i >= 0 {
		name = name[:i]
	}
	for _, a := range own {
		if a == name || strings.HasPrefix(a, name+"=") {
			return argv
		}
	}
	return append(argv, parts...)
}

// Env returns the environment variables the runner reads.
func (s Spec) Env(p Params) map[string]string {
	env := baseEnv(p)
	if s.env != nil {
		merge(env, s.env(p))
	}
	return env
}

// Isolated returns the command line that runs one test on its own, writing its
// report below p.OutDir. It returns nil when the runner cannot isolate a test.
func (s Spec) Isolated(p Params, t TestRef) []string {
	if s.isolate == nil {
		return nil
	}
	var out []string
	for _, a := range s.isolate(p, t) {
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

// JUnitPath is the workspace path of the junit file of an isolated run. It is
// empty for runners that print their results (see [Spec.Stdout]).
func (s Spec) JUnitPath(outDir string, t TestRef) string {
	if s.junit == nil {
		return path.Join(outDir, "junit.xml")
	}
	return s.junit(outDir, t)
}

// WriteGlobs are the workspace globs a suite of the runner may write to.
func (s Spec) WriteGlobs() []string {
	return append([]string{OutDir + "/**"}, s.WriteScope...)
}

// CollectGlobs are the workspace globs searched for evidence.
func (s Spec) CollectGlobs() []string {
	return append([]string{OutDir + "/**"}, s.Collect...)
}

func lookup(runner string) (Spec, bool) {
	s, ok := table[common.Runner(runner)]
	return s, ok
}

// For returns the spec of a runner.
func For(r common.Runner) (Spec, bool) {
	s, ok := table[r]
	return s, ok
}

// All returns every spec in runner order.
func All() []Spec {
	out := make([]Spec, 0, len(table))
	for _, r := range common.Runner("").Values() {
		if s, ok := table[r]; ok {
			out = append(out, s)
		}
	}
	return out
}

// Names returns the runner names the table covers, sorted.
func Names() []string {
	var out []string
	for r := range table {
		out = append(out, string(r))
	}
	sort.Strings(out)
	return out
}

func anchored(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	return strings.Join(parts, "/")
}

func baseEnv(p Params) map[string]string {
	return map[string]string{"QA_BASE_URL": p.BaseURL, "BASE_URL": p.BaseURL, "QA_OUT_DIR": p.out()}
}

func merge(a, b map[string]string) map[string]string {
	for k, v := range b {
		a[k] = v
	}
	return a
}

func dirTarget(c common.TestCase) string {
	if c.Path == "" {
		return ""
	}
	d := path.Dir(c.Path)
	if d == "." {
		return "./"
	}
	return "./" + d
}

func urlTarget(c common.TestCase) string { return c.Target }

var table = map[common.Runner]Spec{
	common.RunnerGotest: {
		Runner: common.RunnerGotest, DefaultCommand: "go test {targets}", ProducesTests: true, Stdout: StdoutGoJSON,
		EmptyTargets: []string{"./..."}, TargetOf: dirTarget,
		flags: func(p Params) []string {
			return []string{"-json", "-count=1", "-coverprofile=" + path.Join(p.out(), "coverage.out")}
		},
		isolate: func(p Params, t TestRef) []string {
			argv := []string{"go", "test", "-json", "-count=1", "-run", anchored(t.Name)}
			if t.Class != "" {
				argv = append(argv, t.Class)
			} else {
				argv = append(argv, "./...")
			}
			return argv
		},
		junit: func(string, TestRef) string { return "" },
	},
	common.RunnerVitest: {
		Runner: common.RunnerVitest, DefaultCommand: "npx vitest run", ProducesTests: true, AppendTargets: true,
		flags: func(p Params) []string {
			return []string{"--reporter=junit", "--outputFile=" + path.Join(p.out(), "junit.xml"),
				"--coverage.enabled=true", "--coverage.reporter=lcov", "--coverage.reportsDirectory=" + path.Join(p.out(), "coverage")}
		},
		isolate: func(p Params, t TestRef) []string {
			return []string{"npx", "vitest", "run", "--reporter=junit", "--outputFile=" + path.Join(p.out(), "junit.xml"), "-t", t.Name, t.Class}
		},
	},
	common.RunnerJest: {
		Runner: common.RunnerJest, DefaultCommand: "npx jest --ci", ProducesTests: true, AppendTargets: true,
		flags: func(p Params) []string {
			return []string{"--reporters=default", "--reporters=jest-junit", "--coverage", "--coverageReporters=lcov",
				"--coverageDirectory=" + path.Join(p.out(), "coverage")}
		},
		env: func(p Params) map[string]string {
			return merge(baseEnv(p), map[string]string{"JEST_JUNIT_OUTPUT_FILE": path.Join(p.out(), "junit.xml")})
		},
		isolate: func(p Params, t TestRef) []string {
			return []string{"npx", "jest", "--ci", "--reporters=jest-junit", "-t", regexp.QuoteMeta(t.Name), t.Class}
		},
	},
	common.RunnerPytest: {
		Runner: common.RunnerPytest, DefaultCommand: "python -m pytest", ProducesTests: true, AppendTargets: true,
		flags: func(p Params) []string {
			return []string{"--junitxml=" + path.Join(p.out(), "junit.xml"), "--cov", "--cov-report=xml:" + path.Join(p.out(), "coverage.xml")}
		},
		isolate: func(p Params, t TestRef) []string {
			return []string{"python", "-m", "pytest", "--junitxml=" + path.Join(p.out(), "junit.xml"), "-k", t.Name, t.Class}
		},
	},
	common.RunnerJunit: {
		Runner: common.RunnerJunit, DefaultCommand: "mvn -B test", ProducesTests: true,
		Evidence:   map[string][]string{"junit": {"**/target/surefire-reports/TEST-*.xml", "**/build/test-results/test/*.xml"}},
		Collect:    []string{"**/target/surefire-reports/*.xml", "**/build/test-results/test/*.xml"},
		WriteScope: []string{"**/target/**", "**/build/**"},
		isolate: func(p Params, t TestRef) []string {
			return []string{"mvn", "-B", "test", "-Dtest=" + t.Class + "#" + t.Name}
		},
		junit: func(_ string, t TestRef) string { return "target/surefire-reports/TEST-" + t.Class + ".xml" },
	},
	common.RunnerPlaywright: {
		Runner: common.RunnerPlaywright, DefaultCommand: "npx playwright test", ProducesTests: true, AppendTargets: true,
		flags: func(p Params) []string {
			return []string{"--reporter=junit", "--output=" + path.Join(p.out(), "pw")}
		},
		env: func(p Params) map[string]string {
			return merge(baseEnv(p), map[string]string{"PLAYWRIGHT_BASE_URL": p.BaseURL, "PLAYWRIGHT_JUNIT_OUTPUT_NAME": path.Join(p.out(), "junit.xml")})
		},
		isolate: func(p Params, t TestRef) []string {
			return []string{"npx", "playwright", "test", "--reporter=junit", "--output=" + path.Join(p.out(), "pw"), "--grep", regexp.QuoteMeta(t.Name), t.Class}
		},
		Evidence: map[string][]string{"trace": {OutDir + "/**/trace.zip"}, "video": {OutDir + "/**/video.webm"}},
	},
	common.RunnerSchemathesis: {
		Runner: common.RunnerSchemathesis, DefaultCommand: "schemathesis run", AppendTargets: true, ProducesTests: true,
		flags: func(p Params) []string {
			return []string{"--base-url=" + p.BaseURL, "--checks=all", "--junit-xml=" + path.Join(p.out(), "junit.xml")}
		},
		TargetOf: urlTarget,
	},
	common.RunnerSpectral: {
		Runner: common.RunnerSpectral, DefaultCommand: "spectral lint", AppendTargets: true, ProducesTests: true,
		flags: func(p Params) []string {
			return []string{"--format=junit", "--output=" + path.Join(p.out(), "junit.xml")}
		},
		TargetOf: urlTarget,
	},
	common.RunnerOasdiff: {
		Runner: common.RunnerOasdiff, DefaultCommand: "oasdiff breaking", AppendTargets: true, Stdout: StdoutJUnit,
		flags:    func(Params) []string { return []string{"--format=junit"} },
		TargetOf: urlTarget,
	},
	common.RunnerPact: {
		Runner: common.RunnerPact, ProducesTests: true,
		Evidence: map[string][]string{"pacts": {"**/pacts/*.json"}, "verification": {OutDir + "/**/verification*.json"}},
		Collect:  []string{"**/pacts/*.json"}, WriteScope: []string{"**/pacts/**"},
	},
	common.RunnerK6: {
		Runner: common.RunnerK6, DefaultCommand: "k6 run", AppendTargets: true,
		flags: func(p Params) []string {
			return []string{"--summary-export=" + path.Join(p.out(), "k6-summary.json")}
		},
		Evidence: map[string][]string{"report": {OutDir + "/k6-summary.json"}},
	},
	common.RunnerZap: {
		Runner: common.RunnerZap, DefaultCommand: "zap-baseline.py",
		flags: func(p Params) []string {
			return []string{"-t " + p.BaseURL, "-J " + path.Join(p.out(), "zap.json"), "-r " + path.Join(p.out(), "zap.html"), "-I"}
		},
		Evidence: map[string][]string{"report": {OutDir + "/zap.html", OutDir + "/zap.json"}},
	},
	common.RunnerAxe: {
		Runner: common.RunnerAxe, DefaultCommand: "npx axe", AppendTargets: true,
		flags:    func(p Params) []string { return []string{"--save " + path.Join(p.out(), "axe.json")} },
		TargetOf: urlTarget,
		Evidence: map[string][]string{"report": {OutDir + "/axe.json"}},
	},
	common.RunnerLostpixel: {
		Runner: common.RunnerLostpixel, DefaultCommand: "npx lost-pixel",
		Collect: []string{".lostpixel/**"}, WriteScope: []string{".lostpixel/**"},
		Evidence: map[string][]string{"report": {".lostpixel/**"}, "diff": {".lostpixel/difference/**"}},
	},
	common.RunnerPromptfoo: {
		Runner: common.RunnerPromptfoo, DefaultCommand: "npx promptfoo eval", AppendTargets: true,
		flags:    func(p Params) []string { return []string{"-o " + path.Join(p.out(), "promptfoo.json")} },
		Evidence: map[string][]string{"report": {OutDir + "/promptfoo.json"}},
	},
	common.RunnerTwoway: {
		Runner: common.RunnerTwoway, DefaultCommand: "twoway run", AppendTargets: true,
	},
	common.RunnerCli:    {Runner: common.RunnerCli},
	common.RunnerHttp:   {Runner: common.RunnerHttp},
	common.RunnerCustom: {Runner: common.RunnerCustom},
}
