package s08author

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
)

func itoa(n int) string { return strconv.Itoa(n) }

var globCache sync.Map

// globMatch matches name against pattern: ** crosses directories, * and ?
// stay inside one, and a leading **/ also matches no directory.
func globMatch(pattern, name string) bool {
	re, ok := globCache.Load(pattern)
	if !ok {
		var sb strings.Builder
		sb.WriteString("^")
		for i := 0; i < len(pattern); i++ {
			switch c := pattern[i]; {
			case c == '*' && i+1 < len(pattern) && pattern[i+1] == '*':
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					sb.WriteString("(?:.*/)?")
				} else {
					sb.WriteString(".*")
				}
			case c == '*':
				sb.WriteString("[^/]*")
			case c == '?':
				sb.WriteString("[^/]")
			default:
				sb.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		sb.WriteString("$")
		re = regexp.MustCompile(sb.String())
		globCache.Store(pattern, re)
	}
	return re.(*regexp.Regexp).MatchString(name)
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}

// skillOutputPaths is the union of the skills' outputPaths over every language.
func skillOutputPaths(skills []common.SkillManifest) []string {
	set := map[string]bool{}
	for _, s := range skills {
		for _, globs := range s.OutputPaths {
			for _, g := range globs {
				set[g] = true
			}
		}
	}
	return sortedSet(set)
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// effectiveScope is where the worker may write: the project's allow globs plus
// the skills' output paths. Deny always wins.
func effectiveScope(project common.WriteScope, skills []common.SkillManifest) (scope common.WriteScope, skillPaths []string) {
	skillPaths = skillOutputPaths(skills)
	set := map[string]bool{}
	for _, g := range project.Allow {
		set[g] = true
	}
	for _, g := range skillPaths {
		set[g] = true
	}
	return common.WriteScope{Allow: sortedSet(set), Deny: append([]string(nil), project.Deny...)}, skillPaths
}

// sandboxScope adds the harness' own files to the scope so the adapter can stage
// its bundle and the agent can write RESULT.json.
func sandboxScope(scope common.WriteScope) common.WriteScope {
	out := common.WriteScope{Allow: append([]string(nil), scope.Allow...), Deny: append([]string(nil), scope.Deny...)}
	out.Allow = append(out.Allow, harness.InfraGlobs()...)
	return out
}

func inScope(scope common.WriteScope, p string) bool {
	return matchAny(scope.Allow, p) && !matchAny(scope.Deny, p)
}

// outOfScope returns the changed paths (and old paths of renames) the scope refuses.
func outOfScope(scope common.WriteScope, files []common.ChangedFile) []string {
	var out []string
	for _, f := range files {
		for _, p := range []string{f.Path, f.OldPath} {
			if p != "" && !inScope(scope, path.Clean(p)) {
				out = append(out, p)
			}
		}
	}
	return out
}

// authoredFiles drops the harness' own files from the changed files.
func authoredFiles(files []common.ChangedFile) []common.ChangedFile {
	var out []common.ChangedFile
	for _, f := range files {
		if harness.IsInfra(f.Path) && (f.OldPath == "" || harness.IsInfra(f.OldPath)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// filterPatch removes from a unified git patch every file section whose path
// is one of the harness' own files.
func filterPatch(patch string) string {
	const marker = "diff --git "
	var out strings.Builder
	skip := false
	for _, line := range strings.SplitAfter(patch, "\n") {
		if strings.HasPrefix(line, marker) {
			skip = sectionIsInfra(strings.TrimRight(line, "\n"))
		}
		if !skip {
			out.WriteString(line)
		}
	}
	return out.String()
}

// sectionIsInfra reads `diff --git a/<old> b/<new>` and reports whether both
// paths are harness files.
func sectionIsInfra(header string) bool {
	rest := strings.TrimPrefix(header, "diff --git ")
	a, b, ok := strings.Cut(rest, " b/")
	if !ok {
		return false
	}
	a = strings.TrimPrefix(a, "a/")
	return harness.IsInfra(a) && harness.IsInfra(b)
}
