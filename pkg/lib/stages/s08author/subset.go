package s08author

import (
	"path"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// isTestFile reports whether p is a test file of a language the integrity
// scanners read.
func isTestFile(p string) bool {
	base := path.Base(p)
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return true
	case strings.Contains(base, ".test.") || strings.Contains(base, ".spec."):
		return true
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"), strings.HasSuffix(base, "_test.py"):
		return true
	case strings.HasSuffix(base, "Test.java"), strings.HasSuffix(base, "Tests.java"):
		return true
	}
	return false
}

// SubsetCommands returns the commands that run only the tests that were just
// written, one per skill that owns some of them. A test file belongs to the
// first skill whose outputPaths match it, or to the first skill. A skill whose
// runner has no subset form (k6, zap, twoway, custom...) contributes nothing.
func SubsetCommands(skills []common.SkillManifest, tests []string) [][]string {
	if len(skills) == 0 || len(tests) == 0 {
		return nil
	}
	owned := map[int][]string{}
	for _, t := range tests {
		owner := 0
		for i, s := range skills {
			if matchesOutput(s, t) {
				owner = i
				break
			}
		}
		owned[owner] = append(owned[owner], t)
	}
	idx := make([]int, 0, len(owned))
	for i := range owned {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var out [][]string
	for _, i := range idx {
		files := owned[i]
		sort.Strings(files)
		if argv := subsetArgv(skills[i].Execution.Runner, files); argv != nil {
			out = append(out, argv)
		}
	}
	return out
}

func matchesOutput(s common.SkillManifest, p string) bool {
	for _, globs := range s.OutputPaths {
		if matchAny(globs, p) {
			return true
		}
	}
	return false
}

func subsetArgv(runner common.Runner, files []string) []string {
	switch runner {
	case common.RunnerGotest:
		dirs := map[string]bool{}
		for _, f := range files {
			if !strings.HasSuffix(f, ".go") {
				continue
			}
			d := path.Dir(f)
			if d == "." {
				dirs["./..."] = true
			} else {
				dirs["./"+d+"/..."] = true
			}
		}
		if len(dirs) == 0 {
			return nil
		}
		return append([]string{"go", "test"}, sortedSet(dirs)...)
	case common.RunnerPytest:
		return append([]string{"pytest"}, files...)
	case common.RunnerVitest:
		return append([]string{"npx", "vitest", "run"}, files...)
	case common.RunnerJest:
		return append([]string{"npx", "jest"}, files...)
	case common.RunnerPlaywright:
		return append([]string{"npx", "playwright", "test"}, files...)
	}
	return nil
}
