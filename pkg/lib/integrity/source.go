package integrity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// FileSource supplies the contents of a path before and after the change. A
// missing or unreadable path reports ok=false.
type FileSource interface {
	Before(path string) (content []byte, ok bool)
	After(path string) (content []byte, ok bool)
}

// MapSource is an in-memory FileSource. Paths are workspace-relative.
type MapSource struct {
	Old map[string]string
	New map[string]string
}

// Before implements FileSource.
func (m MapSource) Before(p string) ([]byte, bool) { return lookup(m.Old, p) }

// After implements FileSource.
func (m MapSource) After(p string) ([]byte, bool) { return lookup(m.New, p) }

func lookup(m map[string]string, p string) ([]byte, bool) {
	s, ok := m[p]
	return []byte(s), ok
}

// defaultSource reads the previous version from git and the new version from
// the workspace or, with staged, from the index. A file the diff adds whole is
// rebuilt from the patch when the workspace no longer has it.
type defaultSource struct {
	ctx       context.Context
	workspace string
	base      string
	staged    bool
	patched   map[string]string
}

func (s defaultSource) Before(p string) ([]byte, bool) {
	rel, ok := cleanRel(p)
	if !ok {
		return nil, false
	}
	out, err := runGit(s.ctx, s.workspace, "show", s.base+":./"+rel)
	if err != nil {
		return nil, false
	}
	return out, true
}

func (s defaultSource) After(p string) ([]byte, bool) {
	rel, ok := cleanRel(p)
	if !ok {
		return nil, false
	}
	if s.staged {
		out, err := runGit(s.ctx, s.workspace, "show", ":./"+rel)
		if err != nil {
			return nil, false
		}
		return out, true
	}
	if b, err := os.ReadFile(filepath.Join(s.workspace, filepath.FromSlash(rel))); err == nil {
		return b, true
	}
	if text, ok := s.patched[rel]; ok {
		return []byte(text), true
	}
	return nil, false
}

// runGit runs git in dir and returns stdout. Refs and paths come from callers
// that already rejected a leading dash.
func runGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // fixed binary, validated arguments
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

func validRef(ref string) bool {
	return ref != "" && !strings.HasPrefix(ref, "-") && !strings.ContainsAny(ref, " \t\n\x00")
}

// DiffFromGit recomputes the change from git, rename-aware. With staged it
// compares the index to HEAD; with head it compares base to head; otherwise it
// compares base to the working tree and adds untracked files.
func DiffFromGit(ctx context.Context, workspace, base, head string, staged bool) (common.DiffResult, error) {
	var refs []string
	switch {
	case staged:
		refs = []string{"--cached", "HEAD"}
	case !validRef(base):
		return common.DiffResult{}, errors.New("a base ref is required to recompute the diff")
	case head != "" && !validRef(head):
		return common.DiffResult{}, fmt.Errorf("invalid head ref %q", head)
	case head != "":
		refs = []string{base, head}
	default:
		refs = []string{base}
	}
	nameStatus, err := runGit(ctx, workspace, append([]string{"diff", "--no-ext-diff", "-M", "--name-status", "-z"}, append(refs, "--")...)...)
	if err != nil {
		return common.DiffResult{}, err
	}
	patch, err := runGit(ctx, workspace, append([]string{"diff", "--no-ext-diff", "--no-color", "-M"}, append(refs, "--")...)...)
	if err != nil {
		return common.DiffResult{}, err
	}
	files := parseNameStatus(nameStatus)
	if !staged && head == "" {
		untracked, err := runGit(ctx, workspace, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return common.DiffResult{}, err
		}
		for _, p := range strings.Split(string(untracked), "\x00") {
			if p != "" {
				files = append(files, common.ChangedFile{Path: p, Status: "added"})
			}
		}
	}
	return common.DiffResult{Patch: string(patch), Files: files}, nil
}

func parseNameStatus(raw []byte) []common.ChangedFile {
	tokens := strings.Split(string(raw), "\x00")
	var out []common.ChangedFile
	for i := 0; i < len(tokens); {
		code := tokens[i]
		if code == "" {
			i++
			continue
		}
		switch code[0] {
		case 'R', 'C':
			if i+2 >= len(tokens) {
				return out
			}
			status := "renamed"
			if code[0] == 'C' {
				status = "added"
			}
			out = append(out, common.ChangedFile{Path: tokens[i+2], OldPath: tokens[i+1], Status: status})
			i += 3
		default:
			if i+1 >= len(tokens) {
				return out
			}
			status := "modified"
			switch code[0] {
			case 'A':
				status = "added"
			case 'D':
				status = "deleted"
			}
			out = append(out, common.ChangedFile{Path: tokens[i+1], Status: status})
			i += 2
		}
	}
	return out
}

// cleanRel normalises a workspace-relative path. It rejects absolute paths and
// paths that leave the workspace.
func cleanRel(p string) (string, bool) {
	p = filepath.ToSlash(p)
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", false
		}
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", false
	}
	return c, true
}

// resolvePath returns the real location of p. Components that do not exist yet
// (a deleted file, a file about to be written) are appended to the resolved
// parent; a dangling symlink is followed to where it would point.
func resolvePath(p string, depth int) (string, error) {
	if depth > 40 {
		return "", errors.New("too many levels of symbolic links")
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r, nil
	}
	parent := filepath.Dir(p)
	fi, err := os.Lstat(p)
	switch {
	case err == nil && fi.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(p)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) {
			return resolvePath(target, depth+1)
		}
		rp, err := resolvePath(parent, depth+1)
		if err != nil {
			return "", err
		}
		return resolvePath(filepath.Join(rp, target), depth+1)
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
	default:
		if err == nil {
			return "", fmt.Errorf("cannot resolve %s", p)
		}
		return "", err
	}
	if parent == p {
		return p, nil
	}
	rp, err := resolvePath(parent, depth+1)
	if err != nil {
		return "", err
	}
	return filepath.Join(rp, filepath.Base(p)), nil
}
