package skills

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ErrFetch means a git source could not be cloned. The message never carries
// the URL, which may hold credentials.
var ErrFetch = errors.New("skills: git source could not be fetched")

// Fetcher reads a skill folder from a git source.
type Fetcher interface {
	// Fetch returns the files of the repository at ref, as relative path to content.
	Fetch(ctx context.Context, gitURL, ref string) (map[string][]byte, error)
}

const cloneDir = "src"

var refPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)

// SandboxFetcher clones with depth 1 inside a sandbox session, never on the
// API host, and collects the working tree.
type SandboxFetcher struct {
	// Sandbox starts the session.
	Sandbox ports.Sandbox
	// Image is the sandbox image that carries git.
	Image string
	// TimeoutMin bounds the session; zero means five minutes.
	TimeoutMin int
}

var _ Fetcher = (*SandboxFetcher)(nil)

// Fetch implements Fetcher. Only https and ssh sources are cloned, and ref
// must be a plain branch or tag name.
func (f *SandboxFetcher) Fetch(ctx context.Context, gitURL, ref string) (map[string][]byte, error) {
	host, err := gitHost(gitURL)
	if err != nil {
		return nil, err
	}
	if ref != "" && !refPattern.MatchString(ref) {
		return nil, fmt.Errorf("%w: ref is not a plain branch or tag name", ports.ErrInvalid)
	}
	timeout := f.TimeoutMin
	if timeout <= 0 {
		timeout = 5
	}
	sess, err := f.Sandbox.Start(ctx, common.SandboxSpec{
		Image:       f.Image,
		TimeoutMin:  timeout,
		EgressAllow: []string{host},
		WriteScope:  common.WriteScope{Allow: []string{cloneDir + "/**"}},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: sandbox did not start", ErrFetch)
	}
	defer func() { _ = sess.Close(ctx) }()

	argv := []string{"git", "clone", "--depth", "1", "--single-branch"}
	if ref != "" {
		argv = append(argv, "--branch", ref)
	}
	argv = append(argv, "--", gitURL, cloneDir)
	out, err := sess.Exec(ctx, argv, common.ExecOptions{TimeoutSec: timeout * 60})
	if err != nil || out.ExitCode != 0 {
		return nil, ErrFetch
	}
	arts, err := sess.Collect(ctx, []string{cloneDir + "/**"})
	if err != nil {
		return nil, ErrFetch
	}
	files := make(map[string][]byte, len(arts))
	var total int64
	for _, a := range arts {
		rel := strings.TrimPrefix(a.Path, cloneDir+"/")
		if skipPath(rel) {
			continue
		}
		total += int64(len(a.Data))
		if total > MaxImportBytes {
			return nil, errTooLarge
		}
		files[rel] = a.Data
	}
	return files, nil
}

// gitHost returns the host of an https or ssh git URL, and refuses anything a
// clone could use to reach local files or pass options to git.
func gitHost(raw string) (string, error) {
	bad := fmt.Errorf("%w: gitUrl must be an https or ssh URL", ports.ErrInvalid)
	if raw == "" || strings.HasPrefix(raw, "-") {
		return "", bad
	}
	if rest, ok := strings.CutPrefix(raw, "git@"); ok {
		host, _, found := strings.Cut(rest, ":")
		if !found || host == "" {
			return "", bad
		}
		return host, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "ssh") || u.Hostname() == "" {
		return "", bad
	}
	return u.Hostname(), nil
}
