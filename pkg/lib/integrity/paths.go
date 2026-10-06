package integrity

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// globMatch matches a workspace-relative path against a scope pattern. `**`
// spans directories, `*` and `?` stay inside one segment, a trailing slash or a
// pattern without wildcards names a directory tree (or one file).
func globMatch(pattern, name string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(pattern)), "./")
	if pattern == "" || pattern == "/" {
		return false
	}
	if !strings.ContainsAny(pattern, "*?[") {
		p := strings.TrimSuffix(pattern, "/")
		return name == p || strings.HasPrefix(name, p+"/")
	}
	if strings.HasSuffix(pattern, "/") {
		pattern += "**"
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		if len(pat) == 1 {
			return true
		}
		for i := 0; i <= len(name); i++ {
			if matchSegments(pat[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	if ok, err := path.Match(pat[0], name[0]); err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], name[1:])
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}

func hasGitSegment(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".git" {
			return true
		}
	}
	return false
}

// scopeJudge decides whether a path may be written. It judges the realpath, so
// a symlink inside the scope that points out of it is outside, and one outside
// that points in is inside.
type scopeJudge struct {
	realRoot string
	absRoot  string
	allow    []string
	deny     []string
}

func newScopeJudge(workspace string, opts Options) (scopeJudge, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return scopeJudge{}, err
	}
	resolvedRoot, err := resolvePath(abs, 0)
	if err != nil {
		return scopeJudge{}, err
	}
	allow := append(append([]string(nil), opts.WriteScope.Allow...), opts.SkillOutputPaths...)
	return scopeJudge{realRoot: resolvedRoot, absRoot: abs, allow: allow, deny: opts.WriteScope.Deny}, nil
}

// verdict returns "" when p may be written, else the reason.
func (j scopeJudge) verdict(p string) string {
	rel, ok := cleanRel(p)
	if !ok {
		return fmt.Sprintf("path %q is not a clean path inside the workspace", p)
	}
	if hasGitSegment(rel) {
		return fmt.Sprintf("path %q is inside .git, which is never writable", rel)
	}
	resolved, err := resolvePath(filepath.Join(j.absRoot, filepath.FromSlash(rel)), 0)
	if err != nil {
		return fmt.Sprintf("path %q cannot be resolved: %v", rel, err)
	}
	realRel, err := filepath.Rel(j.realRoot, resolved)
	realRel = filepath.ToSlash(realRel)
	if err != nil || realRel == ".." || strings.HasPrefix(realRel, "../") {
		return fmt.Sprintf("path %q realpath %q is outside the workspace", rel, resolved)
	}
	if hasGitSegment(realRel) {
		return fmt.Sprintf("path %q realpath %q is inside .git, which is never writable", rel, resolved)
	}
	if matchAny(j.deny, realRel) || matchAny(j.deny, rel) {
		return fmt.Sprintf("path %q realpath %q is denied by the write scope", rel, resolved)
	}
	if !matchAny(j.allow, realRel) {
		return fmt.Sprintf("path %q realpath %q is outside the write scope", rel, resolved)
	}
	return ""
}

// allowlistFindings judges both sides of every change; a rename writes to its
// old path as well as its new one.
func (j scopeJudge) allowlistFindings(files []common.ChangedFile) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range files {
		for _, p := range []string{f.Path, f.OldPath} {
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			if msg := j.verdict(p); msg != "" {
				out = append(out, msg)
			}
		}
	}
	return out
}
