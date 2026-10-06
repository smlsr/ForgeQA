package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// gitEnv is the environment every git call in a sandbox gets: no prompts, no
// system config, a private global config (see initGitConfig) and an identity
// for the baseline commit.
func (s *Session) gitEnv() map[string]string {
	return map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CONFIG_GLOBAL":   path.Join(s.b.scratchDir(), "gitconfig"),
		"GIT_AUTHOR_NAME":     "qa-sandbox",
		"GIT_AUTHOR_EMAIL":    "qa-sandbox@forge-qa.invalid",
		"GIT_COMMITTER_NAME":  "qa-sandbox",
		"GIT_COMMITTER_EMAIL": "qa-sandbox@forge-qa.invalid",
	}
}

// initGitConfig writes the global config git reads: the workspace is owned by
// another user than the one that cloned it, so safe.directory is a wildcard
// (only the global scope is honoured for it), and hooks are off.
const initGitConfig = `printf '[safe]\n\tdirectory = *\n[core]\n\thooksPath = /dev/null\n' > "$GIT_CONFIG_GLOBAL"`

// sh runs a shell script with positional arguments and the git environment.
func (s *Session) sh(ctx context.Context, env map[string]string, script string, args ...string) (rawResult, error) {
	e := s.gitEnv()
	for k, v := range env {
		e[k] = v
	}
	argv := append([]string{"sh", "-c", script, "sh"}, args...)
	return s.runRaw(ctx, rawExec{Argv: argv, Env: e})
}

func (s *Session) shOK(ctx context.Context, env map[string]string, script string, args ...string) ([]byte, error) {
	res, err := s.sh(ctx, env, script, args...)
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("exit %d: %s", res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return res.Stdout, nil
}

const cloneScript = `set -e
git clone --quiet --no-tags -- "$1" .
if [ -n "$2" ]; then git checkout --quiet --detach "origin/$2" 2>/dev/null || git checkout --quiet --detach "$2"; fi
git rev-parse HEAD`

const baselineScript = `set -e
if [ ! -d .git ]; then git init --quiet; git add -A; git commit --quiet --allow-empty -m qa-sandbox-baseline; fi
git rev-parse HEAD`

// prepare puts the repository at Ref into the workspace and records the commit
// every later Diff is measured against. repoURL is the URL as the sandbox
// sees it (docker maps a local path to its mount).
func (s *Session) prepare(ctx context.Context, repoURL string) error {
	if _, err := s.shOK(ctx, nil, initGitConfig); err != nil {
		return fmt.Errorf("sandbox: git config: %w", err)
	}
	if repoURL == "" {
		out, err := s.shOK(ctx, nil, baselineScript)
		if err != nil {
			return fmt.Errorf("sandbox: baseline: %w", err)
		}
		s.base = strings.TrimSpace(string(out))
		return nil
	}
	env := map[string]string{}
	var secrets []string
	if strings.HasPrefix(repoURL, "http://") || strings.HasPrefix(repoURL, "https://") {
		if s.opts.GitToken != nil {
			token, err := s.opts.GitToken(ctx, repoURL)
			if err != nil {
				return fmt.Errorf("sandbox: git token: %w", err)
			}
			tokenFile := path.Join(s.b.secretDir(), "git-token")
			askpass := path.Join(s.b.secretDir(), "git-askpass")
			secrets = []string{tokenFile, askpass}
			defer s.removeSecrets(ctx, secrets)
			script := "#!/bin/sh\ncase \"$1\" in Username*) echo " + shellQuote(s.opts.gitUsername()) + ";; *) cat " + shellQuote(tokenFile) + ";; esac\n"
			if err := s.putSecret(ctx, tokenFile, []byte(token), "0600"); err != nil {
				return err
			}
			if err := s.putSecret(ctx, askpass, []byte(script), "0700"); err != nil {
				return err
			}
			env["GIT_ASKPASS"] = askpass
		}
	}
	out, err := s.shOK(ctx, env, cloneScript, repoURL, s.spec.Ref)
	if err != nil {
		return fmt.Errorf("sandbox: clone %s: %w", redactURL(repoURL), err)
	}
	s.base = strings.TrimSpace(string(out))
	return nil
}

func (s *Session) putSecret(ctx context.Context, file string, data []byte, mode string) error {
	res, err := s.runRaw(ctx, rawExec{
		Argv:  []string{"sh", "-c", `umask 077; cat > "$1" && chmod "$2" "$1"`, "sh", file, mode},
		Stdin: data,
	})
	if err != nil {
		return fmt.Errorf("sandbox: write secret file: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("sandbox: write secret file: exit %d", res.ExitCode)
	}
	return nil
}

func (s *Session) removeSecrets(ctx context.Context, files []string) {
	argv := append([]string{"rm", "-f", "--"}, files...)
	if _, err := s.runRaw(context.WithoutCancel(ctx), rawExec{Argv: argv}); err != nil {
		s.log.Warn().Err(err).Msg("sandbox_secret_cleanup_failed")
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func redactURL(raw string) string {
	if i := strings.Index(raw, "://"); i >= 0 {
		if at := strings.LastIndex(raw, "@"); at > i {
			return raw[:i+3] + "***@" + raw[at+1:]
		}
	}
	return raw
}

// ChangedPath is one path that differs from the state at Start. Status is
// git's letter (A, M, D, R, T). OldPath is set for a rename. RealPath and
// OldRealPath are the symlink-resolved locations relative to the workspace.
type ChangedPath struct {
	Status      string
	Path        string
	OldPath     string
	RealPath    string
	OldRealPath string
}

func (s *Session) indexEnv() map[string]string {
	return map[string]string{"GIT_INDEX_FILE": path.Join(s.b.scratchDir(), ".qa-index")}
}

// diffScript stages the whole workspace into a private index, so the
// sandbox user's own index is never touched, then lists or prints the
// difference to the baseline commit. info/exclude is emptied first: a path
// hidden there would escape the scope check.
const diffPrelude = `set -e
: > .git/info/exclude 2>/dev/null || true
git read-tree "$1"
git -c core.excludesFile=/dev/null add -A`

const changesScript = diffPrelude + "\n" + `git diff --cached --name-status -M -z --no-color "$1"`

const patchScript = diffPrelude + "\n" + `git diff --cached -M --no-color --no-ext-diff "$1"`

func (s *Session) changedPaths(ctx context.Context) ([]ChangedPath, error) {
	if s.base == "" {
		return nil, errNoBaseline
	}
	out, err := s.shOK(ctx, s.indexEnv(), changesScript, s.base)
	if err != nil {
		return nil, fmt.Errorf("sandbox: list changes: %w", err)
	}
	changes, err := parseNameStatus(out)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, c := range changes {
		paths = append(paths, c.Path)
		if c.OldPath != "" {
			paths = append(paths, c.OldPath)
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	real, err := s.b.realpaths(ctx, paths)
	if err != nil || len(real) != len(paths) {
		return nil, fmt.Errorf("sandbox: resolve changed paths: %v", err)
	}
	i := 0
	for k := range changes {
		changes[k].RealPath = real[i]
		i++
		if changes[k].OldPath != "" {
			changes[k].OldRealPath = real[i]
			i++
		}
	}
	return changes, nil
}

// parseNameStatus decodes `git diff --name-status -M -z`.
func parseNameStatus(b []byte) ([]ChangedPath, error) {
	b = bytes.TrimRight(b, "\x00")
	if len(b) == 0 {
		return nil, nil
	}
	tok := strings.Split(string(b), "\x00")
	var out []ChangedPath
	for i := 0; i < len(tok); {
		st := tok[i]
		if st == "" {
			return nil, fmt.Errorf("sandbox: malformed diff output")
		}
		switch st[0] {
		case 'R', 'C':
			if i+2 >= len(tok) {
				return nil, fmt.Errorf("sandbox: malformed rename in diff output")
			}
			out = append(out, ChangedPath{Status: st[:1], OldPath: tok[i+1], Path: tok[i+2]})
			i += 3
		default:
			if i+1 >= len(tok) {
				return nil, fmt.Errorf("sandbox: malformed diff output")
			}
			out = append(out, ChangedPath{Status: st[:1], Path: tok[i+1]})
			i += 2
		}
	}
	return out, nil
}

// ChangedPaths lists the paths changed since Start, rename-aware, with the
// realpath of each (and of the old path of a rename).
func (s *Session) ChangedPaths(ctx context.Context) ([]ChangedPath, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.isFinished() {
		return nil, ports.ErrClosed
	}
	c, err := s.changedPaths(ctx)
	if err != nil {
		return nil, s.opErr("diff", err)
	}
	return c, nil
}

// Diff implements ports.Session: the patch and the changed paths against the
// state at Start. Status is added, modified, deleted or renamed.
func (s *Session) Diff(ctx context.Context) (common.DiffResult, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.isFinished() {
		return common.DiffResult{}, ports.ErrClosed
	}
	changes, err := s.changedPaths(ctx)
	if err != nil {
		return common.DiffResult{}, s.opErr("diff", err)
	}
	patch, err := s.shOK(ctx, s.indexEnv(), patchScript, s.base)
	if err != nil {
		return common.DiffResult{}, s.opErr("diff", err)
	}
	res := common.DiffResult{Patch: string(patch)}
	for _, c := range changes {
		res.Files = append(res.Files, common.ChangedFile{Path: c.Path, OldPath: c.OldPath, Status: statusWord(c.Status)})
	}
	return res, nil
}

func statusWord(letter string) string {
	switch letter {
	case "A", "C":
		return "added"
	case "D":
		return "deleted"
	case "R":
		return "renamed"
	}
	return "modified"
}

// violation is one operation a command performed that the policy refused.
type violation struct {
	revert  string
	reasons []string
}

// enforceScope checks every path the last command changed, reverts the ones
// the policy refuses and returns a DeniedError listing them.
func (s *Session) enforceScope(ctx context.Context) error {
	changes, err := s.changedPaths(ctx)
	if err != nil {
		return fmt.Errorf("sandbox: scope check failed, treat the workspace as unverified: %w", err)
	}
	var bad []violation
	check := func(kind, p, real, revert string) {
		if gerr := s.gate(ctx, "exec", common.PolicyInput{Kind: kind, Path: p, RealPath: real}); gerr != nil {
			var de *DeniedError
			reasons := []string{gerr.Error()}
			if asDenied(gerr, &de) {
				reasons = de.Reasons
			}
			bad = append(bad, violation{revert: revert, reasons: reasons})
		}
	}
	for _, c := range changes {
		switch c.Status {
		case "D":
			check("delete", c.Path, c.RealPath, c.Path)
		case "R":
			check("write", c.Path, c.RealPath, c.Path)
			check("delete", c.OldPath, c.OldRealPath, c.OldPath)
		default:
			check("write", c.Path, c.RealPath, c.Path)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	var reasons []string
	for _, v := range bad {
		reasons = append(reasons, v.reasons...)
		if rerr := s.revert(ctx, v.revert); rerr != nil {
			s.log.Error().Err(rerr).Str("path", v.revert).Msg("sandbox_revert_failed")
			reasons = append(reasons, "revert_failed: "+v.revert)
		}
	}
	return &DeniedError{Op: "exec", Reasons: dedupe(reasons)}
}

const revertScript = `if git cat-file -e "$1:$2" 2>/dev/null; then
  git checkout --quiet "$1" -- "$2"
else
  rm -rf -- "$2"
  git rm --cached --quiet -f --ignore-unmatch -- "$2" 2>/dev/null || true
fi`

func (s *Session) revert(ctx context.Context, p string) error {
	_, err := s.shOK(ctx, nil, revertScript, s.base, p)
	return err
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range in {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}
