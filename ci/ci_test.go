package ci

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd)
}

// toolEnv drops the make jobserver variables a parent `make test` leaks into
// go test and puts GOPATH/bin, where ci-tools installs gotestsum and gitleaks,
// on PATH.
func toolEnv(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err != nil {
		t.Fatalf("go env GOPATH: %v", err)
	}
	var env []string
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "MAKEFLAGS="), strings.HasPrefix(kv, "MFLAGS="), strings.HasPrefix(kv, "MAKELEVEL="):
		default:
			env = append(env, kv)
		}
	}
	return append(env, "PATH="+filepath.Join(strings.TrimSpace(string(out)), "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// run executes a command and returns its combined output and exit error.
func run(t *testing.T, dir string, env []string, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func scratchModule(t *testing.T, testBody string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module scratch\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scratch_test.go"), []byte(testBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// narrowPkgs is the one package the nested `make ci` runs. It must be fast,
// deterministic and must not start other suites: pkg/util/ids runs
// `go test ./pkg/util/...` itself, which pulls in the redact timing test and
// makes this test flaky while the outer `go test ./...` loads the same CPUs.
const narrowPkgs = "./pkg/util/retry/..."

// AC-1: the default recipe writes reports/junit.xml and coverage/coverage.out,
// and a full `make ci` run (with the gate set and package list narrowed to
// narrowPkgs so the test does not recurse into itself) exits 0 and writes both files.
func TestCI_AC1_MakeCIWritesReports(t *testing.T) {
	root := repoRoot(t)
	env := toolEnv(t)

	dry, err := run(t, root, env, "make", "-n", "ci-test", "CI_GO_PKGS="+narrowPkgs)
	if err != nil {
		t.Fatalf("make -n ci-test: %v\n%s", err, dry)
	}
	for _, want := range []string{"--junitfile reports/junit.xml", "-coverprofile=coverage/coverage.out"} {
		if !strings.Contains(dry, want) {
			t.Errorf("default ci-test recipe lacks %q:\n%s", want, dry)
		}
	}

	out := t.TempDir()
	reports := filepath.Join(out, "reports")
	coverage := filepath.Join(out, "coverage")
	got, err := run(t, root, env, "make", "ci",
		"CHECK_TARGETS=forbidden",
		"CI_GO_PKGS="+narrowPkgs,
		"CI_FRONTEND=0",
		"CI_GITLEAKS_RANGE=HEAD..HEAD",
		"CI_REPORTS_DIR="+reports,
		"CI_COVERAGE_DIR="+coverage,
	)
	if err != nil {
		t.Fatalf("make ci exited non-zero: %v\n%s", err, got)
	}
	junit := readFile(t, filepath.Join(reports, "junit.xml"))
	if !strings.Contains(junit, "<testsuites") || !strings.Contains(junit, `failures="0"`) {
		t.Errorf("junit.xml is not a passing JUnit report:\n%s", junit)
	}
	if prof := readFile(t, filepath.Join(coverage, "coverage.out")); !strings.HasPrefix(prof, "mode: count") {
		t.Errorf("coverage.out is not a Go coverage profile: %.60q", prof)
	}
	if !strings.Contains(got, "ci: check ci-mod-verify ci-test ci-gitleaks ci-frontend passed") {
		t.Errorf("make ci did not reach its last step:\n%s", got)
	}
}

// AC-2: a failing Go test fails the step, and its name is in the JUnit file the
// pipeline publishes as the test report.
func TestCI_AC2_FailingTestReachesJUnit(t *testing.T) {
	root := repoRoot(t)
	scratch := scratchModule(t, "package scratch\n\nimport \"testing\"\n\nfunc TestScratch_DeliberateFailure(t *testing.T) {\n\tt.Fatal(\"deliberate failure\")\n}\n")

	out, err := run(t, scratch, toolEnv(t), "make", "-f", filepath.Join(root, "mk", "ci.mk"), "ci-test", "CI_GO_PKGS=./...")
	if err == nil {
		t.Fatalf("ci-test exited 0 with a failing test:\n%s", out)
	}
	junit := readFile(t, filepath.Join(scratch, "reports", "junit.xml"))
	if !strings.Contains(junit, "TestScratch_DeliberateFailure") || !strings.Contains(junit, "<failure") {
		t.Errorf("junit.xml does not name the failing test:\n%s", junit)
	}
	if !strings.Contains(out, "TestScratch_DeliberateFailure") {
		t.Errorf("step output does not name the failing test:\n%s", out)
	}
}

// AC-3: a committed AWS access key fails the gitleaks step and the report names
// the file and the line; a clean commit passes; the key value is not echoed.
func TestCI_AC3_GitleaksNamesFileAndLine(t *testing.T) {
	root := repoRoot(t)
	env := append(toolEnv(t),
		"GIT_AUTHOR_NAME=ci", "GIT_AUTHOR_EMAIL=ci@example.invalid",
		"GIT_COMMITTER_NAME=ci", "GIT_COMMITTER_EMAIL=ci@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := run(t, repo, env, "git", args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("clean\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "clean")
	if err := os.WriteFile(filepath.Join(repo, "notes.txt"), []byte("no credentials here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "still clean")

	mk := filepath.Join(root, "mk", "ci.mk")
	gate := func(rng string) (string, error) {
		return run(t, repo, env, "make", "-f", mk, "ci-gitleaks", "CI_GITLEAKS_SOURCE="+repo, "CI_GITLEAKS_RANGE="+rng)
	}
	if out, err := gate("HEAD~1..HEAD"); err != nil {
		t.Fatalf("gitleaks failed on a clean commit: %v\n%s", err, out)
	}

	key := "AKIA" + "QYLPMN5HHHFPZAM2"
	body := "# deploy settings\n\nAWS_ACCESS_KEY_ID=" + key + "\n"
	if err := os.WriteFile(filepath.Join(repo, "deploy.env"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "add settings")

	out, err := gate("HEAD~1..HEAD")
	if err == nil {
		t.Fatalf("gitleaks passed a committed AWS key:\n%s", out)
	}
	if !regexp.MustCompile(`File:\s+deploy\.env`).MatchString(out) || !regexp.MustCompile(`Line:\s+3\b`).MatchString(out) {
		t.Errorf("output does not name deploy.env line 3:\n%s", out)
	}
	if strings.Contains(out, key) {
		t.Errorf("output echoes the key value:\n%s", out)
	}
}

// AC-4: the pipeline files hold no credential values. The grep from the ticket
// finds nothing, or only lines that read a $VARIABLE.
func TestCI_AC4_NoPlaintextCredentials(t *testing.T) {
	root := repoRoot(t)
	pattern := regexp.MustCompile(`(?i)token|password|secret`)
	reference := regexp.MustCompile(`\$\{?\{?\s*[A-Za-z_]`)
	for _, rel := range []string{"bitbucket-pipelines.yml", ".github/workflows/ci.yml"} {
		for i, line := range strings.Split(readFile(t, filepath.Join(root, rel)), "\n") {
			if pattern.MatchString(line) && !reference.MatchString(line) {
				t.Errorf("%s:%d looks like a credential value: %q", rel, i+1, line)
			}
		}
	}
}

var (
	setupLine  = regexp.MustCompile(`(?m)^\s*(- )?(run: )?bash ci/setup-image\.sh$`)
	makeCILine = regexp.MustCompile(`(?m)^\s*(- )?(run: )?make ci$`)
)

// AC-5: scripts/ci-local.sh --list prints the golden step list, make ci runs
// those steps in that order, and both pipelines run setup-image then make ci.
func TestCI_AC5_LocalScriptStepsMatchGolden(t *testing.T) {
	root := repoRoot(t)
	env := toolEnv(t)
	golden := readFile(t, filepath.Join(root, "ci", "testdata", "steps.golden"))

	got, err := run(t, root, env, "bash", "scripts/ci-local.sh", "--list")
	if err != nil {
		t.Fatalf("ci-local.sh --list: %v\n%s", err, got)
	}
	if got != golden {
		t.Errorf("ci-local.sh --list differs from ci/testdata/steps.golden\n got: %q\nwant: %q", got, golden)
	}

	steps, err := run(t, root, env, "make", "-s", "ci-steps")
	if err != nil {
		t.Fatalf("make ci-steps: %v\n%s", err, steps)
	}
	if want := strings.TrimPrefix(golden, "setup-image\n"); steps != want {
		t.Errorf("make ci-steps differs from the golden file\n got: %q\nwant: %q", steps, want)
	}

	plan, err := run(t, root, env, "make", "-n", "ci", "CHECK_TARGETS=forbidden", "CI_GO_PKGS="+narrowPkgs)
	if err != nil {
		t.Fatalf("make -n ci: %v\n%s", err, plan)
	}
	last := -1
	for _, marker := range []string{"scripts/forbidden.sh", "go mod verify", "gotestsum --format", "gitleaks git", "pnpm install"} {
		at := strings.Index(plan, marker)
		if at < 0 || at < last {
			t.Fatalf("make ci does not run %q after the previous step:\n%s", marker, plan)
		}
		last = at
	}

	for _, rel := range []string{"bitbucket-pipelines.yml", ".github/workflows/ci.yml"} {
		text := readFile(t, filepath.Join(root, rel))
		setup := setupLine.FindStringIndex(text)
		gate := makeCILine.FindStringIndex(text)
		if setup == nil || gate == nil || setup[0] > gate[0] {
			t.Errorf("%s must run `bash ci/setup-image.sh` and then `make ci`", rel)
		}
	}
}
