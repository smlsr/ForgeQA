package skills

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DefaultImportImage is the sandbox image a git import runs in.
const DefaultImportImage = "ghcr.io/forge-qa/skill-go:1"

const cloneDir = "skill-src"

// GitFetcher fetches a skill folder from a git repository.
type GitFetcher interface {
	// Fetch returns the folder at ref of url. An empty ref is the default branch.
	Fetch(ctx context.Context, url, ref string) (Folder, error)
}

// SandboxFetcher clones with depth 1 into a temp directory inside a sandbox
// session, collects the files and closes the session. The API host never runs
// git and never holds the clone.
type SandboxFetcher struct {
	// Sandbox starts the session.
	Sandbox ports.Sandbox
	// Image is the session image; it must contain git. Empty is DefaultImportImage.
	Image string
}

var _ GitFetcher = SandboxFetcher{}

// Fetch implements GitFetcher.
func (f SandboxFetcher) Fetch(ctx context.Context, url, ref string) (Folder, error) {
	host, err := checkGitURL(url, ref)
	if err != nil {
		return Folder{}, err
	}
	image := f.Image
	if image == "" {
		image = DefaultImportImage
	}
	sess, err := f.Sandbox.Start(ctx, common.SandboxSpec{
		Image: image, EgressAllow: []string{host}, TimeoutMin: 5,
		WriteScope: common.WriteScope{Allow: []string{cloneDir + "/**"}},
	})
	if err != nil {
		return Folder{}, fmt.Errorf("skills: start import sandbox: %w", err)
	}
	defer func() { _ = sess.Close(context.WithoutCancel(ctx)) }()

	argv := []string{"git", "clone", "--depth", "1", "--no-tags"}
	if ref != "" {
		argv = append(argv, "--branch", ref)
	}
	argv = append(argv, "--", url, cloneDir)
	out, err := sess.Exec(ctx, argv, common.ExecOptions{TimeoutSec: 240})
	if err != nil {
		return Folder{}, fmt.Errorf("skills: clone: %w", err)
	}
	if out.ExitCode != 0 {
		return Folder{}, fmt.Errorf("skills: git clone exited %d", out.ExitCode)
	}
	arts, err := sess.Collect(ctx, []string{cloneDir + "/**"})
	if err != nil {
		return Folder{}, fmt.Errorf("skills: collect clone: %w", err)
	}
	files := make(map[string][]byte, len(arts))
	var total int64
	for _, a := range arts {
		if strings.HasPrefix(a.Path, cloneDir+"/.git/") {
			continue
		}
		total += a.Bytes
		if total > MaxImportBytes {
			return Folder{}, errTooLarge
		}
		files[strings.TrimPrefix(a.Path, cloneDir+"/")] = a.Data
	}
	return FolderFromFiles(files)
}
