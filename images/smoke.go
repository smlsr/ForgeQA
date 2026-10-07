// Package images is the smoke harness for the skill and worker images built from
// images/<name>/Dockerfile. Two checks share one reading of versions.yaml:
//
//   - CheckEntry reads an image's Dockerfile and its versions.yaml entry and reports
//     drift (no uid 10001, missing OCI labels, an unpinned base, a tool version that
//     differs from the Dockerfile ARG).
//   - Smoke runs a built image: it must run as uid 10001, carry its labels, work with
//     a read-only root file system and print every tool version versions.yaml lists.
//
// The Docker-backed checks run through a Runner so tests can drive them without Docker.
package images

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	skillimages "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/skills/images"
)

// UID is the user every skill image runs as.
const UID = "10001"

// Names lists the ten images built by `make images`.
var Names = []string{
	"skill-go", "skill-node", "skill-ui", "skill-python", "skill-java",
	"skill-k6", "skill-zap", "skill-sast", "skill-voice", "qa-worker",
}

// RequiredLabels must be present on every image.
var RequiredLabels = []string{
	"org.opencontainers.image.title",
	"org.opencontainers.image.description",
	"org.opencontainers.image.source",
	"org.opencontainers.image.vendor",
	"org.opencontainers.image.licenses",
	"org.opencontainers.image.version",
	"org.opencontainers.image.revision",
}

// Runner runs `docker <args>` and returns its combined output.
type Runner interface {
	Docker(ctx context.Context, args ...string) (string, error)
}

// DockerCLI runs the docker binary on PATH.
type DockerCLI struct{}

// Docker implements Runner.
func (DockerCLI) Docker(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput() //nolint:gosec // fixed binary; arguments come from versions.yaml
	return string(out), err
}

// OutputHasVersion reports whether a tool's output names version, with or without a leading v.
func OutputHasVersion(output, version string) bool {
	return strings.Contains(output, version) || strings.Contains(output, strings.TrimPrefix(version, "v"))
}

var (
	fromLine  = regexp.MustCompile(`(?mi)^FROM\s+(\S+)(?:\s+AS\s+(\S+))?\s*$`)
	userLine  = regexp.MustCompile(`(?m)^USER\s+(\S+)\s*$`)
	latestTag = regexp.MustCompile(`:latest(@|$)`)
)

// CheckEntry compares images/<name>/Dockerfile under root with its versions.yaml entry
// and returns one message per problem. An empty result means they agree.
func CheckEntry(root string, e skillimages.Entry) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, e.Name+": "+fmt.Sprintf(format, args...))
	}

	raw, err := os.ReadFile(filepath.Join(root, "images", e.Name, "Dockerfile")) //nolint:gosec // names come from versions.yaml
	if err != nil {
		add("no Dockerfile at images/%s/Dockerfile", e.Name)
		return problems
	}
	text := string(raw)

	if e.Digest != "" && !e.Pinned() {
		add("digest %q is not a sha256 digest", e.Digest)
	}
	if len(e.Tools) == 0 {
		add("versions.yaml lists no tools, so there is nothing to smoke test")
	}
	for _, tool := range e.Tools {
		if tool.Name == "" || tool.Version == "" || tool.Command == "" {
			add("tool %+v needs name, version and command", tool)
			continue
		}
		if tool.Arg != "" && !regexp.MustCompile(`(?m)^ARG\s+`+regexp.QuoteMeta(tool.Arg)+`=`+regexp.QuoteMeta(tool.Version)+`\s*$`).MatchString(text) {
			add("tool %s: Dockerfile has no `ARG %s=%s`; versions.yaml and the Dockerfile disagree", tool.Name, tool.Arg, tool.Version)
		}
	}

	froms := fromLine.FindAllStringSubmatch(text, -1)
	if len(froms) < 2 {
		add("Dockerfile must be multi-stage (found %d FROM lines)", len(froms))
	}
	stages := map[string]bool{}
	for _, f := range froms {
		ref := f[1]
		switch {
		case stages[ref]:
		case latestTag.MatchString(ref):
			add("base %s uses :latest", ref)
		case !strings.Contains(ref, "@sha256:"):
			add("base %s is not pinned by digest", ref)
		}
		if f[2] != "" {
			stages[f[2]] = true
		}
	}

	users := userLine.FindAllStringSubmatch(text, -1)
	if len(users) == 0 || users[len(users)-1][1] != UID+":"+UID {
		add("the last USER must be %s:%s", UID, UID)
	}
	for _, label := range RequiredLabels {
		if !strings.Contains(text, label+"=") {
			add("missing label %s", label)
		}
	}
	return problems
}

// Entries returns the versions.yaml entries named in want, in Names order. A nil want
// selects all ten. An unknown or unlisted name is an error.
func Entries(v *skillimages.Versions, want []string) ([]skillimages.Entry, error) {
	names := Names
	if len(want) > 0 {
		names = want
	}
	out := make([]skillimages.Entry, 0, len(names))
	for _, n := range names {
		e, ok := v.Find(n)
		if !ok {
			return nil, fmt.Errorf("image %q is not listed in versions.yaml", n)
		}
		out = append(out, e)
	}
	return out, nil
}

func runIn(ctx context.Context, r Runner, ref, script string, readOnly bool) (string, error) {
	args := []string{"run", "--rm", "--network", "none", "--entrypoint", "sh"}
	if readOnly {
		args = append(args, "--read-only",
			"--tmpfs", "/tmp:rw,exec,nosuid,mode=1777",
			"--tmpfs", "/workspace:rw,exec,nosuid,uid="+UID+",gid="+UID)
	}
	args = append(args, ref, "-c", script)
	return r.Docker(ctx, args...)
}

// Smoke runs the built image e.Tagged() and returns one message per problem.
func Smoke(ctx context.Context, r Runner, e skillimages.Entry) []string {
	ref := e.Tagged()
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, e.Name+": "+fmt.Sprintf(format, args...))
	}

	out, err := r.Docker(ctx, "image", "inspect", "--format", "{{json .Config}}", ref)
	if err != nil {
		add("%s is not built; run `make images IMAGES=%s`: %s", ref, e.Name, strings.TrimSpace(out))
		return problems
	}
	var cfg struct {
		User   string            `json:"User"`
		Labels map[string]string `json:"Labels"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		add("cannot read the image config: %v", err)
		return problems
	}
	if cfg.User != UID+":"+UID {
		add("image user is %q, want %s:%s", cfg.User, UID, UID)
	}
	for _, label := range RequiredLabels {
		if cfg.Labels[label] == "" {
			add("missing label %s", label)
		}
	}

	if got, err := runIn(ctx, r, ref, "id -u", true); err != nil || strings.TrimSpace(got) != UID {
		add("runs as uid %q, want %s (%v)", strings.TrimSpace(got), UID, err)
	}
	if got, err := runIn(ctx, r, ref, "touch /workspace/.smoke /tmp/.smoke && echo writable", false); err != nil || !strings.Contains(got, "writable") {
		add("/workspace and /tmp must be writable: %s (%v)", strings.TrimSpace(got), err)
	}
	for _, tool := range e.Tools {
		got, err := runIn(ctx, r, ref, tool.Command, true)
		switch {
		case err != nil:
			add("tool %s: `%s` failed: %v: %s", tool.Name, tool.Command, err, strings.TrimSpace(got))
		case !OutputHasVersion(got, tool.Version):
			add("tool %s: `%s` printed %q, want it to contain %s", tool.Name, tool.Command, strings.TrimSpace(got), tool.Version)
		}
	}
	return problems
}
