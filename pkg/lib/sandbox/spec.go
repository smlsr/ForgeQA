package sandbox

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	refRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/@+-]*$`)
	secretRe  = regexp.MustCompile(`(?i)(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|APIKEY|API_KEY|PRIVATE_KEY|ACCESS_KEY|_KEY$)`)
)

// protectedEnv names variables a caller can never set: they would bypass the
// egress proxy or redirect the git bookkeeping the sandbox relies on.
var protectedEnv = map[string]bool{
	"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true, "ALL_PROXY": true,
	"GIT_INDEX_FILE": true, "GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_ASKPASS": true,
}

var reservedMountTargets = []string{"/proc", "/sys", "/dev", "/run/secrets", repoMountDir}

// repoMountDir is where a file:// RepoURL is mounted read-only for the clone.
const repoMountDir = "/mnt/repo-src"

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ports.ErrInvalid, fmt.Sprintf(format, a...))
}

// checkEnv rejects names that are malformed, protected or look like secrets.
// Secrets never travel in the environment: they are files with mode 0600.
func checkEnv(env map[string]string) error {
	for k := range env {
		switch {
		case !envNameRe.MatchString(k):
			return invalid("env name %q is not a valid variable name", k)
		case protectedEnv[strings.ToUpper(k)]:
			return invalid("env %s is set by the sandbox", k)
		case secretRe.MatchString(k):
			return invalid("env %s looks like a secret: secrets are injected as files, never in env", k)
		}
	}
	return nil
}

// normalizeSpec validates spec and fills the defaults. docker selects the
// extra checks that only matter when mounts and an image are used.
func normalizeSpec(spec common.SandboxSpec, opts Options, docker bool) (common.SandboxSpec, error) {
	if spec.CPUMilli < 0 || spec.MemMiB < 0 || spec.TimeoutMin < 0 {
		return spec, invalid("cpuMilli, memMiB and timeoutMin must not be negative")
	}
	if docker && strings.TrimSpace(spec.Image) == "" {
		return spec, invalid("image is required")
	}
	if spec.CPUMilli == 0 {
		spec.CPUMilli = defaultCPUMilli
	}
	if spec.MemMiB == 0 {
		spec.MemMiB = defaultMemMiB
	}
	if spec.TimeoutMin == 0 {
		spec.TimeoutMin = defaultTimeoutMin
	}
	if err := checkEnv(spec.Env); err != nil {
		return spec, err
	}
	if spec.Ref != "" && (!refRe.MatchString(spec.Ref) || strings.Contains(spec.Ref, "..")) {
		return spec, invalid("ref %q is not a branch, tag or commit name", spec.Ref)
	}
	if spec.RepoURL != "" {
		if err := checkRepoURL(spec.RepoURL); err != nil {
			return spec, err
		}
	}
	if spec.EgressAllow == nil {
		spec.EgressAllow = splitList(opts.getenv(EnvEgressAllow))
	}
	for _, h := range spec.EgressAllow {
		if h == "" || strings.ContainsAny(h, " ,/\t\n") {
			return spec, invalid("egressAllow entry %q is not a host or *.suffix", h)
		}
	}
	if docker {
		if err := checkMounts(spec); err != nil {
			return spec, err
		}
	}
	return spec, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		out = append(out, p)
	}
	return out
}

func checkRepoURL(raw string) error {
	if strings.HasPrefix(raw, "-") {
		return invalid("repoUrl must not start with '-'")
	}
	if !strings.Contains(raw, "://") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return invalid("repoUrl: %v", err)
	}
	switch u.Scheme {
	case "https", "http", "file":
		if u.User != nil {
			if _, hasPw := u.User.Password(); hasPw {
				return invalid("repoUrl must not carry a password: pass a token source instead")
			}
		}
		return nil
	}
	return invalid("repoUrl scheme %q is not supported (https, http, file or a local path)", u.Scheme)
}

// localRepoPath returns the host directory a file:// or plain-path RepoURL names.
func localRepoPath(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		return raw, true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	return u.Path, true
}

func checkMounts(spec common.SandboxSpec) error {
	seen := map[string]bool{}
	for _, m := range spec.Mounts {
		t := path.Clean(m.Target)
		switch {
		case !path.IsAbs(m.Target) || t == "/":
			return invalid("mount target %q must be an absolute path below /", m.Target)
		case !strings.HasPrefix(m.Source, "/"):
			return invalid("mount source %q must be an absolute host path", m.Source)
		case seen[t]:
			return invalid("mount target %q is used twice", t)
		}
		for _, r := range reservedMountTargets {
			if t == r || strings.HasPrefix(t, r+"/") {
				return invalid("mount target %q is reserved", m.Target)
			}
		}
		if strings.ContainsAny(m.Source, ":,\n") {
			return invalid("mount source %q contains a reserved character", m.Source)
		}
		if _, err := os.Stat(m.Source); err != nil {
			return invalid("mount source %q: %v", m.Source, err)
		}
		seen[t] = true
	}
	if seen[WorkspaceDir] && spec.RepoURL != "" {
		return invalid("a workspace mount and a repoUrl both fill %s: use one", WorkspaceDir)
	}
	return nil
}

// workspaceMounted reports whether the spec mounts a host directory as the workspace.
func workspaceMounted(spec common.SandboxSpec) bool {
	for _, m := range spec.Mounts {
		if path.Clean(m.Target) == WorkspaceDir {
			return true
		}
	}
	return false
}

// absoluteRepoURL turns a local path or file:// URL into file://<absolute
// path>, and leaves every other URL alone.
func absoluteRepoURL(raw string) (string, error) {
	p, ok := localRepoPath(raw)
	if !ok {
		return raw, nil
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", invalid("repoUrl %q: %v", raw, err)
	}
	if _, err := os.Stat(abs); err != nil {
		return "", invalid("repoUrl %q: %v", raw, err)
	}
	return "file://" + abs, nil
}
