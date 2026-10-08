package s07authoring

import (
	"path"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

// scope decides whether a repository-relative path may be written. A path is
// inside when its real location stays under the repository root, no deny glob
// matches it and an allow entry covers it. Plain directories and dir/** entries
// go through fsx.WithinAny, so a symlink that leaves the allowlist is refused;
// entries with a wildcard elsewhere (**/*_test.go) are matched as globs.
type scope struct {
	root  string
	dirs  []string
	globs []string
	deny  []string
}

func newScope(root string, ws *common.WriteScope) scope {
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	s := scope{root: abs}
	if ws == nil {
		return s
	}
	for _, e := range ws.Allow {
		e = cleanGlob(e)
		if e == "" {
			continue
		}
		if strings.ContainsAny(strings.TrimSuffix(e, "/**"), "*?[") {
			s.globs = append(s.globs, e)
			continue
		}
		s.dirs = append(s.dirs, filepath.Join(abs, filepath.FromSlash(strings.TrimSuffix(e, "/**"))))
	}
	for _, e := range ws.Deny {
		if e = cleanGlob(e); e != "" {
			s.deny = append(s.deny, e)
		}
	}
	return s
}

// contains reports whether rel may be written.
func (s scope) contains(rel string) bool {
	rel, ok := cleanRel(rel)
	if !ok || hasGitSegment(rel) {
		return false
	}
	if anyGlob(s.deny, rel) {
		return false
	}
	abs := filepath.Join(s.root, filepath.FromSlash(rel))
	if !fsx.WithinAny(abs, []string{s.root}) {
		return false
	}
	return fsx.WithinAny(abs, s.dirs) || anyGlob(s.globs, rel)
}

func cleanGlob(g string) string {
	g = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(g)), "./")
	if g == "" || g == "/" {
		return ""
	}
	return g
}

// cleanRel returns the clean slash form of p, or false when p is empty,
// absolute or climbs out of the repository.
func cleanRel(p string) (string, bool) {
	p = filepath.ToSlash(strings.TrimSpace(p))
	if p == "" || strings.HasPrefix(p, "/") || filepath.IsAbs(p) {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", false
		}
	}
	c := path.Clean(p)
	if c == "." {
		return "", false
	}
	return c, true
}

func hasGitSegment(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".git" {
			return true
		}
	}
	return false
}

// globMatch matches a repository-relative path against a glob. ** spans
// directories; * and ? stay inside one segment. A pattern without wildcards
// names a file or a directory tree.
func globMatch(pattern, name string) bool {
	pattern = cleanGlob(pattern)
	if pattern == "" {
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

func anyGlob(patterns []string, name string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}
