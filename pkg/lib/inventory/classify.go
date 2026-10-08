package inventory

import (
	"path"
	"strings"
)

var validKinds = map[Kind]bool{
	KindUnit: true, KindIntegration: true, KindE2E: true, KindAPI: true, KindContract: true, KindPerf: true,
	KindSecurity: true, KindA11y: true, KindVisual: true, KindVoice: true, KindAI: true,
}

// dirKinds maps a directory name to the kind of the tests below it.
var dirKinds = map[string]Kind{
	"integration": KindIntegration, "integrations": KindIntegration, "int": KindIntegration,
	"redis": KindIntegration, "postgres": KindIntegration, "mysql": KindIntegration, "mongo": KindIntegration,
	"kafka": KindIntegration, "rabbitmq": KindIntegration,
	"e2e": KindE2E, "end-to-end": KindE2E, "playwright": KindE2E, "cypress": KindE2E,
	"api": KindAPI, "contract": KindContract, "contracts": KindContract, "pact": KindContract,
	"perf": KindPerf, "performance": KindPerf, "load": KindPerf, "bench": KindPerf,
	"security": KindSecurity, "sec": KindSecurity,
	"a11y": KindA11y, "accessibility": KindA11y,
	"visual": KindVisual, "screenshots": KindVisual,
	"voice": KindVoice, "sip": KindVoice, "ai": KindAI, "llm": KindAI, "eval": KindAI, "evals": KindAI,
}

// fileKinds maps a token of the file name to a kind: orders.integration.test.ts, cache_e2e_test.go.
var fileKinds = map[string]Kind{
	"integration": KindIntegration, "it": KindIntegration, "e2e": KindE2E, "api": KindAPI, "contract": KindContract,
	"perf": KindPerf, "security": KindSecurity, "a11y": KindA11y, "visual": KindVisual, "voice": KindVoice, "eval": KindAI,
}

// classifyKind decides the kind of a test: its annotation, then the framework,
// then build tags and tags, then the path, and unit when nothing says more.
func classifyKind(file string, fw Framework, annotated Kind, tags []string) Kind {
	if validKinds[annotated] {
		return annotated
	}
	switch fw {
	case FrameworkK6:
		return KindPerf
	case FrameworkPromptfoo:
		return KindAI
	case FrameworkPlaywright, FrameworkCypress:
		return KindE2E
	}
	for _, t := range tags {
		if validKinds[Kind(t)] {
			return Kind(t)
		}
	}
	segs := strings.Split(strings.ToLower(file), "/")
	for i := len(segs) - 2; i >= 0; i-- {
		if k, ok := dirKinds[segs[i]]; ok {
			return k
		}
	}
	base := strings.ToLower(path.Base(file))
	base = strings.TrimSuffix(base, path.Ext(base))
	for _, tok := range strings.FieldsFunc(base, func(r rune) bool { return r == '.' || r == '_' || r == '-' }) {
		if k, ok := fileKinds[tok]; ok {
			return k
		}
	}
	return KindUnit
}

// matchGlob matches a repository path against a glob where ** crosses
// directories and * and ? stay inside one.
func matchGlob(pattern, name string) bool {
	return globSegs(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func globSegs(p, n []string) bool {
	for len(p) > 0 {
		if p[0] == "**" {
			for len(p) > 1 && p[1] == "**" {
				p = p[1:]
			}
			if len(p) == 1 {
				return true
			}
			for i := 0; i <= len(n); i++ {
				if globSegs(p[1:], n[i:]) {
					return true
				}
			}
			return false
		}
		if len(n) == 0 {
			return false
		}
		if ok, err := path.Match(p[0], n[0]); err != nil || !ok {
			return false
		}
		p, n = p[1:], n[1:]
	}
	return len(n) == 0
}

// areasFor returns the slugs of the rules whose globs match file.
func areasFor(rules []AreaRule, file string) []string {
	set := map[string]bool{}
	for _, r := range rules {
		for _, g := range r.PathGlobs {
			if matchGlob(strings.TrimPrefix(g, "/"), file) {
				set[r.Slug] = true
				break
			}
		}
	}
	return keys(set)
}
