package images

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	skillimages "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/skills/images"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd)
}

func loadVersions(t *testing.T) *skillimages.Versions {
	t.Helper()
	v, err := skillimages.Load(filepath.Join(repoRoot(t), "versions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// cleanEnv drops the make jobserver variables a parent `make test` leaks into a nested make.
func cleanEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(kv, "MAKEFLAGS="), strings.HasPrefix(kv, "MFLAGS="), strings.HasPrefix(kv, "MAKELEVEL="):
		default:
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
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

func requireTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not on PATH", name)
	}
}

func requireDocker(t *testing.T) {
	t.Helper()
	if os.Getenv("QA_IMAGES_DOCKER") != "1" {
		t.Skip("set QA_IMAGES_DOCKER=1 (make images-smoke) to run against built images")
	}
	requireTool(t, "docker")
}

func selectedNames() []string {
	return strings.Fields(strings.ReplaceAll(os.Getenv("QA_IMAGES"), ",", " "))
}

// fakeDocker answers Runner calls from a script per image config and per `sh -c` command.
type fakeDocker struct {
	config  string
	uid     string
	writes  string
	outputs map[string]string
	fail    map[string]bool
	calls   []string
}

func (f *fakeDocker) Docker(_ context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if args[0] == "image" {
		if f.config == "" {
			return "Error: No such image", errors.New("exit status 1")
		}
		return f.config, nil
	}
	script := args[len(args)-1]
	switch {
	case script == "id -u":
		return f.uid + "\n", nil
	case strings.HasPrefix(script, "touch "):
		return f.writes, nil
	case f.fail[script]:
		return "boom", errors.New("exit status 127")
	}
	return f.outputs[script], nil
}

const goodConfig = `{"User":"10001:10001","Labels":{
"org.opencontainers.image.title":"t","org.opencontainers.image.description":"d","org.opencontainers.image.source":"s",
"org.opencontainers.image.vendor":"v","org.opencontainers.image.licenses":"l","org.opencontainers.image.version":"1","org.opencontainers.image.revision":"r"}}`

func demoEntry() skillimages.Entry {
	return skillimages.Entry{Name: "skill-demo", Image: "ghcr.io/forge-qa/skill-demo", Tag: "1", Tools: []skillimages.Tool{
		{Name: "go", Version: "1.23.2", Command: "go version"},
		{Name: "gotestsum", Version: "v1.12.0", Command: "gotestsum --version"},
	}}
}

func TestImages_AC1_smokePassesWhenUIDLabelsAndToolVersionsMatch(t *testing.T) {
	f := &fakeDocker{config: goodConfig, uid: "10001", writes: "writable", outputs: map[string]string{
		"go version":          "go version go1.23.2 linux/amd64",
		"gotestsum --version": "gotestsum version 1.12.0",
	}}
	if problems := Smoke(context.Background(), f, demoEntry()); len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	var readOnly int
	for _, c := range f.calls {
		if strings.Contains(c, "--read-only") && strings.Contains(c, "--network none") {
			readOnly++
		}
	}
	if readOnly != 3 {
		t.Errorf("uid check and both tools must run with a read-only root and no network; got %d such runs in %v", readOnly, f.calls)
	}
}

func TestImages_AC1_smokeReportsEveryKindOfFailure(t *testing.T) {
	f := &fakeDocker{
		config: `{"User":"root","Labels":{"org.opencontainers.image.title":"t"}}`, uid: "0", writes: "Read-only file system",
		outputs: map[string]string{"go version": "go version go1.22.0"},
		fail:    map[string]bool{"gotestsum --version": true},
	}
	got := strings.Join(Smoke(context.Background(), f, demoEntry()), "\n")
	for _, want := range []string{
		`image user is "root"`, "missing label org.opencontainers.image.source", `runs as uid "0"`,
		"must be writable", "tool go:", "want it to contain 1.23.2", "tool gotestsum:", "boom",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q:\n%s", want, got)
		}
	}
}

func TestImages_AC1_smokeNamesTheMakeTargetWhenTheImageIsNotBuilt(t *testing.T) {
	got := Smoke(context.Background(), &fakeDocker{}, demoEntry())
	if len(got) != 1 || !strings.Contains(got[0], "make images IMAGES=skill-demo") {
		t.Errorf("problems = %v, want one pointing at make images", got)
	}
	got = Smoke(context.Background(), &fakeDocker{config: "not json"}, demoEntry())
	if len(got) != 1 || !strings.Contains(got[0], "cannot read the image config") {
		t.Errorf("problems = %v, want a config parse error", got)
	}
}

func TestImages_AC1_outputHasVersionAcceptsAMissingLeadingV(t *testing.T) {
	for _, c := range []struct {
		out, ver string
		want     bool
	}{
		{"gotestsum version 1.12.0", "v1.12.0", true},
		{"oasdiff version v1.10.25", "v1.10.25", true},
		{"go version go1.23.2", "1.23.2", true},
		{"go version go1.22.0", "1.23.2", false},
	} {
		if got := OutputHasVersion(c.out, c.ver); got != c.want {
			t.Errorf("OutputHasVersion(%q, %q) = %v", c.out, c.ver, got)
		}
	}
}

// AC-1 against Docker: every selected image, built by `make images`, runs as uid 10001 and
// prints each tool version listed for it in versions.yaml.
func TestImages_AC1_builtImagesRunAsUID10001AndPrintEveryToolVersion(t *testing.T) {
	requireDocker(t)
	entries, err := Entries(loadVersions(t), selectedNames())
	if err != nil {
		t.Fatal(err)
	}
	if len(selectedNames()) == 0 && len(entries) != 10 {
		t.Fatalf("make images builds ten images, versions.yaml yields %d", len(entries))
	}
	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			for _, p := range Smoke(ctx, DockerCLI{}, e) {
				t.Error(p)
			}
		})
	}
}

// AC-5: the versions.yaml consistency test. Every image has a Dockerfile that agrees with it.
func TestImages_AC5_versionsYAMLAgreesWithEveryDockerfile(t *testing.T) {
	root := repoRoot(t)
	v := loadVersions(t)
	entries, err := Entries(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 10 {
		t.Fatalf("want ten skill and worker images, got %d", len(entries))
	}
	for _, e := range entries {
		for _, p := range CheckEntry(root, e) {
			t.Error(p)
		}
		if e.Tag == "" || e.Image == "" || !strings.HasPrefix(e.Image, "ghcr.io/forge-qa/") {
			t.Errorf("%s: image %q tag %q must be ghcr.io/forge-qa/<name> with a tag", e.Name, e.Image, e.Tag)
		}
	}
}

func TestImages_AC5_checkEntryFlagsEachKindOfDrift(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "images", "skill-demo")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	dockerfile := `ARG GO_VERSION=1.22.0
FROM golang:latest AS build
FROM golang:1.23.2
USER root
`
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
		t.Fatal(err)
	}
	e := skillimages.Entry{Name: "skill-demo", Image: "i", Tag: "1", Digest: "sha256:zz", Tools: []skillimages.Tool{
		{Name: "go", Version: "1.23.2", Arg: "GO_VERSION", Command: "go version"},
		{Name: "broken"},
	}}
	got := strings.Join(CheckEntry(root, e), "\n")
	for _, want := range []string{
		"is not a sha256 digest", "versions.yaml and the Dockerfile disagree", "needs name, version and command",
		"base golang:latest uses :latest", "base golang:1.23.2 is not pinned by digest", "the last USER must be 10001:10001",
		"missing label org.opencontainers.image.title",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q:\n%s", want, got)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "images", "skill-single"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "images", "skill-single", "Dockerfile"), []byte("FROM busybox@sha256:aa\nUSER 10001:10001\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if single := CheckEntry(root, skillimages.Entry{Name: "skill-single", Tools: e.Tools[:1]}); !strings.Contains(strings.Join(single, "\n"), "multi-stage") {
		t.Errorf("a one-stage entry must be flagged multi-stage: %v", single)
	}
	if none := CheckEntry(root, skillimages.Entry{Name: "skill-missing"}); len(none) != 1 || !strings.Contains(none[0], "no Dockerfile") {
		t.Errorf("a missing Dockerfile must be the only problem: %v", none)
	}
	if empty := CheckEntry(root, skillimages.Entry{Name: "skill-demo"}); !strings.Contains(strings.Join(empty, "\n"), "no tools") {
		t.Errorf("an entry without tools must be flagged: %v", empty)
	}
}

func TestImages_AC5_entriesRejectsAnUnlistedName(t *testing.T) {
	v := loadVersions(t)
	if _, err := Entries(v, []string{"skill-nope"}); err == nil {
		t.Error("Entries accepted a name versions.yaml does not list")
	}
	got, err := Entries(v, []string{"skill-k6"})
	if err != nil || len(got) != 1 || got[0].Name != "skill-k6" {
		t.Errorf("Entries(skill-k6) = %v, %v", got, err)
	}
}

func TestImages_AC5_makeImagesBuildsAllTenFromVersionsYAML(t *testing.T) {
	requireTool(t, "make")
	root := repoRoot(t)
	out, err := runCmd(t, root, cleanEnv(), "make", "-n", "images")
	if err != nil {
		t.Fatalf("make -n images: %v\n%s", err, out)
	}
	if !strings.Contains(out, "for n in "+strings.Join(Names, " ")) {
		t.Errorf("make images must loop over the ten names:\n%s", out)
	}
	for _, forbidden := range []string{"ghcr.io", ":latest"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("mk/images.mk hard-codes %q; references come from versions.yaml", forbidden)
		}
	}
}

func TestImages_AC5_imagesChangedSelectsOnlyTheTouchedImages(t *testing.T) {
	requireTool(t, "make")
	requireTool(t, "git")
	root := repoRoot(t)
	repo := t.TempDir()
	gitCmd := func(args ...string) string {
		t.Helper()
		out, err := runCmd(t, repo, cleanEnv("GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com"), "git", args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("Makefile", "include "+filepath.Join(root, "mk", "images.mk")+"\n")
	write("images/skill-go/Dockerfile", "a\n")
	write("images/skill-k6/Dockerfile", "a\n")
	write("cmd/qa-worker/main.go", "a\n")
	write("versions.yaml", "a\n")
	gitCmd("init", "-q", "-b", "main")
	gitCmd("add", "-A")
	gitCmd("commit", "-q", "-m", "base")
	base := gitCmd("rev-parse", "HEAD")

	changed := func() string {
		out, err := runCmd(t, repo, cleanEnv(), "make", "-s", "images-changed", "IMAGES_BASE="+base)
		if err != nil {
			t.Fatalf("make images-changed: %v\n%s", err, out)
		}
		return strings.TrimSpace(out)
	}
	if got := changed(); got != "" {
		t.Errorf("nothing changed, got %q", got)
	}
	write("images/skill-k6/Dockerfile", "b\n")
	write("cmd/qa-worker/main.go", "b\n")
	gitCmd("commit", "-q", "-am", "touch k6 and the worker")
	if got := changed(); got != "skill-k6 qa-worker" {
		t.Errorf("changed = %q, want %q", got, "skill-k6 qa-worker")
	}
	write("versions.yaml", "b\n")
	gitCmd("commit", "-q", "-am", "bump a tool")
	if got := changed(); got != strings.Join(Names, " ") {
		t.Errorf("a versions.yaml change must rebuild all ten, got %q", got)
	}
	out, err := runCmd(t, repo, cleanEnv(), "make", "-s", "images-changed", "IMAGES_BASE=refs/heads/does-not-exist")
	if err != nil || strings.TrimSpace(out) != strings.Join(Names, " ") {
		t.Errorf("an unknown base must select all ten: %q, %v", out, err)
	}
}

func TestImages_AC5_bothPipelinesRunTheImageJobWithTrivyAndSmoke(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{".github/workflows/ci.yml", "bitbucket-pipelines.yml"} {
		text := readFile(t, filepath.Join(root, rel))
		for _, want := range []string{"make -s images-changed", "make images IMAGES=", "make images-scan IMAGES=", "make images-smoke IMAGES="} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not run `%s`", rel, want)
			}
		}
	}
}

func fakeTrivy(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trivy")
	script := `#!/bin/sh
for a in "$@"; do ref="$a"; done
case "$ref" in
  *vulnerable*)
    echo "$ref (alpine 3.7.3)"
    echo "Total: 1 (CRITICAL: 1)"
    echo "| musl | CVE-2019-14697 | CRITICAL | fixed | 1.1.18-r3 |"
    exit 1 ;;
esac
echo "$ref: no vulnerabilities"
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil { //nolint:gosec // an executable test double
		t.Fatal(err)
	}
	return path
}

// AC-4 with a stand-in scanner: the target exits non-zero and the output names the CVE.
func TestImages_AC4_scanFailsNamingTheCriticalCVE(t *testing.T) {
	requireTool(t, "make")
	root := repoRoot(t)
	trivy := fakeTrivy(t)
	out, err := runCmd(t, root, cleanEnv(), "make", "images-scan", "TRIVY="+trivy, "SCAN_REFS=ghcr.io/forge-qa/vulnerable-test:1")
	if err == nil {
		t.Fatalf("images-scan passed over an image with a Critical CVE:\n%s", out)
	}
	for _, want := range []string{"CVE-2019-14697", "CRITICAL", "ghcr.io/forge-qa/vulnerable-test:1 has a Critical vulnerability"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	out, err = runCmd(t, root, cleanEnv(), "make", "images-scan", "TRIVY="+trivy, "SCAN_REFS=ghcr.io/forge-qa/clean:1")
	if err != nil || strings.Contains(out, "CVE-") {
		t.Errorf("a clean image must pass without naming a CVE: %v\n%s", err, out)
	}
	out, err = runCmd(t, root, cleanEnv(), "make", "images-scan", "TRIVY="+filepath.Join(t.TempDir(), "missing-trivy"), "SCAN_REFS=x:1")
	if err == nil || !strings.Contains(out, "not found") {
		t.Errorf("a missing scanner must fail loudly: %v\n%s", err, out)
	}
}

func TestImages_AC4_scanFailsWhenAnyImageOfSeveralIsVulnerable(t *testing.T) {
	requireTool(t, "make")
	out, err := runCmd(t, repoRoot(t), cleanEnv(), "make", "images-scan", "TRIVY="+fakeTrivy(t),
		"SCAN_REFS=ghcr.io/forge-qa/clean:1 ghcr.io/forge-qa/vulnerable-test:1 ghcr.io/forge-qa/clean2:1")
	if err == nil || !strings.Contains(out, "clean2:1: no vulnerabilities") || !strings.Contains(out, "CVE-2019-14697") {
		t.Errorf("every image must be scanned and the vulnerable one must fail the target: %v\n%s", err, out)
	}
}

// AC-4 with the real scanner (CI image job, `make images-scan`): alpine:3.7 is a known-vulnerable test image.
func TestImages_AC4_realTrivyFailsOnAKnownVulnerableImage(t *testing.T) {
	requireDocker(t)
	trivy := os.Getenv("TRIVY")
	if trivy == "" {
		trivy = "trivy"
	}
	requireTool(t, trivy)
	out, err := runCmd(t, repoRoot(t), cleanEnv(), "make", "images-scan", "TRIVY="+trivy, "SCAN_REFS=alpine:3.7")
	if err == nil {
		t.Fatalf("trivy passed alpine:3.7:\n%s", out)
	}
	if !regexp.MustCompile(`CVE-\d{4}-\d+`).MatchString(out) {
		t.Errorf("the failure does not name a CVE:\n%s", out)
	}
}

func writePinFixture(t *testing.T) (versionsFile, resolver string) {
	t.Helper()
	dir := t.TempDir()
	versionsFile = filepath.Join(dir, "versions.yaml")
	if err := os.WriteFile(versionsFile, []byte(readFile(t, filepath.Join(repoRoot(t), "versions.yaml"))), 0o600); err != nil {
		t.Fatal(err)
	}
	resolver = filepath.Join(dir, "resolve.sh")
	script := "#!/bin/sh\nprintf 'sha256:%s\\n' \"$(printf '%s' \"$1\" | sha256sum | cut -d' ' -f1)\"\n"
	if err := os.WriteFile(resolver, []byte(script), 0o700); err != nil { //nolint:gosec // an executable test double
		t.Fatal(err)
	}
	return versionsFile, resolver
}

// AC-3: after scripts/pin-digests.sh no image entry lacks a digest.
func TestImages_AC3_pinDigestsGivesEveryImageASHA256Digest(t *testing.T) {
	requireTool(t, "bash")
	requireTool(t, "awk")
	root := repoRoot(t)
	file, resolver := writePinFixture(t)
	env := cleanEnv("VERSIONS_FILE="+file, "PIN_DIGEST_CMD="+resolver)

	before, err := skillimages.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runCmd(t, root, env, "bash", "scripts/pin-digests.sh", "--check"); err == nil && hasUnpinned(before) {
		t.Fatal("--check passed while an entry has no digest")
	}

	if out, err := runCmd(t, root, env, "bash", "scripts/pin-digests.sh"); err != nil {
		t.Fatalf("pin-digests.sh: %v\n%s", err, out)
	}
	after, err := skillimages.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Images) != len(before.Images) {
		t.Fatalf("pinning changed the number of images: %d -> %d", len(before.Images), len(after.Images))
	}
	for _, e := range after.Images {
		if !e.Pinned() {
			t.Errorf("image %s lacks a sha256 digest after pin-digests.sh: %q", e.Name, e.Digest)
		}
		if want := "sha256:" + sha256Hex(e.Tagged()); e.Digest != want {
			t.Errorf("image %s digest %q, want the digest of %s", e.Name, e.Digest, e.Tagged())
		}
	}
	if hasUnpinned(after) {
		t.Error("an entry still lacks a digest")
	}
	if out, err := runCmd(t, root, env, "bash", "scripts/pin-digests.sh", "--check"); err != nil {
		t.Errorf("--check must pass once everything is pinned: %v\n%s", err, out)
	}

	pinned := readFile(t, file)
	if _, err := runCmd(t, root, env, "bash", "scripts/pin-digests.sh"); err != nil {
		t.Fatal(err)
	}
	if readFile(t, file) != pinned {
		t.Error("a second run changed the file; pinning must be idempotent")
	}
	if !strings.Contains(pinned, "command: 'go version'") || !strings.Contains(pinned, "# Skill sandbox images (K-013)") {
		t.Error("pinning must keep tool lists and comments untouched")
	}
}

func TestImages_AC3_pinDigestsLeavesTheFileUntouchedWhenAnImageCannotBeResolved(t *testing.T) {
	requireTool(t, "bash")
	root := repoRoot(t)
	file, _ := writePinFixture(t)
	failing := filepath.Join(t.TempDir(), "fail.sh")
	script := "#!/bin/sh\ncase \"$1\" in *skill-voice*) echo 'not found' >&2; exit 1;; esac\nprintf 'sha256:%064d\\n' 7\n"
	if err := os.WriteFile(failing, []byte(script), 0o700); err != nil { //nolint:gosec // an executable test double
		t.Fatal(err)
	}
	before := readFile(t, file)
	out, err := runCmd(t, root, cleanEnv("VERSIONS_FILE="+file, "PIN_DIGEST_CMD="+failing), "bash", "scripts/pin-digests.sh")
	if err == nil || !strings.Contains(out, "cannot resolve ghcr.io/forge-qa/skill-voice:1") {
		t.Errorf("want a failure naming skill-voice, got %v\n%s", err, out)
	}
	if readFile(t, file) != before {
		t.Error("versions.yaml changed although an image could not be resolved")
	}

	garbage := filepath.Join(t.TempDir(), "garbage.sh")
	if err := os.WriteFile(garbage, []byte("#!/bin/sh\necho latest\n"), 0o700); err != nil { //nolint:gosec // an executable test double
		t.Fatal(err)
	}
	out, err = runCmd(t, root, cleanEnv("VERSIONS_FILE="+file, "PIN_DIGEST_CMD="+garbage), "bash", "scripts/pin-digests.sh")
	if err == nil || !strings.Contains(out, "not a sha256 digest") || readFile(t, file) != before {
		t.Errorf("a malformed digest must fail without writing: %v\n%s", err, out)
	}
	if out, err := runCmd(t, root, cleanEnv("VERSIONS_FILE="+file), "bash", "scripts/pin-digests.sh", "--bogus"); err == nil || !strings.Contains(out, "usage") {
		t.Errorf("an unknown flag must print usage: %v\n%s", err, out)
	}
}

// The committed digests are empty until the first `make images-push`, and well formed after.
// The release pipeline sets QA_REQUIRE_PINNED=1 so an unpinned image blocks the release.
func TestImages_AC3_committedDigestsAreWellFormedAndRequiredWhenAsked(t *testing.T) {
	v := loadVersions(t)
	for _, e := range v.Images {
		if e.Digest != "" && !e.Pinned() {
			t.Errorf("%s: digest %q is not sha256:<64 hex>", e.Name, e.Digest)
		}
		if os.Getenv("QA_REQUIRE_PINNED") == "1" && !e.Pinned() {
			t.Errorf("%s has no digest; run `make images-push` or scripts/pin-digests.sh", e.Name)
		}
	}
}

func hasUnpinned(v *skillimages.Versions) bool {
	for _, e := range v.Images {
		if !e.Pinned() {
			return true
		}
	}
	return false
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
