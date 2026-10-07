package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var jsExt = map[string]bool{".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".mjs": true, ".cjs": true, ".mts": true, ".cts": true}

func lowerExt(file string) string { return strings.ToLower(path.Ext(file)) }

// isTestFile reports whether the file name marks a test file.
func isTestFile(file string) bool {
	base := path.Base(file)
	ext := lowerExt(file)
	stem := strings.TrimSuffix(base, path.Ext(base))
	switch {
	case ext == ".go":
		return strings.HasSuffix(base, "_test.go")
	case jsExt[ext]:
		if strings.Contains(stem, ".test") || strings.Contains(stem, ".spec") || strings.HasSuffix(stem, ".cy") || strings.HasSuffix(stem, ".k6") {
			return true
		}
		return hasDir(file, "__tests__") || hasDir(file, "k6")
	case ext == ".py":
		return strings.HasPrefix(base, "test_") || strings.HasSuffix(stem, "_test")
	case ext == ".java":
		return strings.HasSuffix(stem, "Test") || strings.HasSuffix(stem, "Tests") || strings.HasSuffix(stem, "IT") || strings.HasPrefix(stem, "Test")
	case ext == ".yaml" || ext == ".yml":
		return strings.HasPrefix(base, "promptfooconfig") || strings.HasSuffix(stem, ".promptfoo")
	}
	return false
}

func hasDir(file, dir string) bool {
	segs := strings.Split(file, "/")
	for _, s := range segs[:len(segs)-1] {
		if s == dir {
			return true
		}
	}
	return false
}

// configFiles are the names read to detect frameworks of a directory.
func isConfigName(name string) bool {
	switch name {
	case "go.mod", "package.json", "pytest.ini", "conftest.py", "tox.ini", "setup.cfg", "pyproject.toml",
		"pom.xml", "build.gradle", "build.gradle.kts", "requirements.txt", "requirements-dev.txt":
		return true
	}
	for _, p := range []string{"vitest.config.", "vitest.workspace.", "jest.config.", "playwright.config.", "cypress.config.", "promptfooconfig."} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// IsConfigFile reports whether a changed path can change the frameworks of its directory.
func IsConfigFile(file string) bool { return isConfigName(path.Base(file)) }

// detectDir reads the config files directly under dir and returns the frameworks they declare.
func detectDir(ctx context.Context, src Source, ref, dir string) ([]Framework, error) {
	entries, err := src.List(ctx, ref, dir)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	found := map[Framework]bool{}
	hasGoTests := false
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		name := path.Base(e.Path)
		if strings.HasSuffix(name, "_test.go") {
			hasGoTests = true
		}
		if !isConfigName(name) {
			continue
		}
		body, err := src.Get(ctx, ref, e.Path)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				continue
			}
			return nil, err
		}
		for _, fw := range fromConfig(name, string(body)) {
			found[fw] = true
		}
	}
	if hasGoTests {
		found[FrameworkGoTest] = true
	}
	return sortedFrameworks(found), nil
}

func sortedFrameworks(set map[Framework]bool) []Framework {
	out := make([]Framework, 0, len(set))
	for fw := range set {
		out = append(out, fw)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// fromConfig reads one config file.
func fromConfig(name, body string) []Framework {
	var out []Framework
	add := func(fw Framework) { out = append(out, fw) }
	switch {
	case name == "go.mod":
		add(FrameworkGoTest)
	case name == "package.json":
		out = append(out, fromPackageJSON(body)...)
	case strings.HasPrefix(name, "vitest."):
		add(FrameworkVitest)
	case strings.HasPrefix(name, "jest.config."):
		add(FrameworkJest)
	case strings.HasPrefix(name, "playwright.config."):
		add(FrameworkPlaywright)
	case strings.HasPrefix(name, "cypress.config."):
		add(FrameworkCypress)
	case strings.HasPrefix(name, "promptfooconfig."):
		add(FrameworkPromptfoo)
	case name == "pytest.ini" || name == "conftest.py":
		add(FrameworkPytest)
	case name == "tox.ini" || name == "setup.cfg":
		if strings.Contains(body, "pytest") {
			add(FrameworkPytest)
		}
	case name == "pyproject.toml" || strings.HasPrefix(name, "requirements"):
		if strings.Contains(strings.ToLower(body), "pytest") {
			add(FrameworkPytest)
		}
	case name == "pom.xml" || strings.HasPrefix(name, "build.gradle"):
		if strings.Contains(strings.ToLower(body), "junit") {
			add(FrameworkJUnit)
		}
	}
	return out
}

func fromPackageJSON(body string) []Framework {
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(body), &pkg); err != nil {
		return nil
	}
	deps := map[string]bool{}
	for k := range pkg.Dependencies {
		deps[k] = true
	}
	for k := range pkg.DevDependencies {
		deps[k] = true
	}
	var out []Framework
	has := func(names ...string) bool {
		for _, n := range names {
			if deps[n] {
				return true
			}
		}
		return false
	}
	if has("vitest") {
		out = append(out, FrameworkVitest)
	}
	if has("jest", "ts-jest", "@jest/globals", "babel-jest") {
		out = append(out, FrameworkJest)
	}
	if has("@playwright/test", "playwright") {
		out = append(out, FrameworkPlaywright)
	}
	if has("cypress") {
		out = append(out, FrameworkCypress)
	}
	if has("promptfoo") {
		out = append(out, FrameworkPromptfoo)
	}
	for _, script := range pkg.Scripts {
		if strings.HasPrefix(strings.TrimSpace(script), "k6 ") || strings.Contains(script, " k6 run") {
			out = append(out, FrameworkK6)
			break
		}
	}
	return out
}

// frameworkFromImports names the framework a file's own imports prove.
func frameworkFromImports(imports []string) (Framework, bool) {
	for _, imp := range imports {
		switch {
		case imp == "vitest" || strings.HasPrefix(imp, "vitest/"):
			return FrameworkVitest, true
		case imp == "@playwright/test" || imp == "playwright/test":
			return FrameworkPlaywright, true
		case imp == "cypress" || strings.HasPrefix(imp, "cypress/"):
			return FrameworkCypress, true
		case imp == "k6" || strings.HasPrefix(imp, "k6/"):
			return FrameworkK6, true
		case imp == "@jest/globals":
			return FrameworkJest, true
		case imp == "node:test":
			return FrameworkNodeTest, true
		case imp == "pytest":
			return FrameworkPytest, true
		case strings.HasPrefix(imp, "org.junit"):
			return FrameworkJUnit, true
		}
	}
	return "", false
}

// chooseFramework picks the framework of one parsed file: the file's imports
// first, then the file kind, then the frameworks its package declares.
func chooseFramework(file string, parsed Parsed, pkg []Framework) Framework {
	if fw, ok := frameworkFromImports(parsed.Imports); ok {
		return fw
	}
	base := path.Base(file)
	switch parsed.Language {
	case "go":
		return FrameworkGoTest
	case "python":
		return FrameworkPytest
	case "java":
		return FrameworkJUnit
	case "yaml":
		return FrameworkPromptfoo
	}
	if strings.HasSuffix(strings.TrimSuffix(base, path.Ext(base)), ".cy") {
		return FrameworkCypress
	}
	if strings.HasSuffix(strings.TrimSuffix(base, path.Ext(base)), ".k6") || hasDir(file, "k6") {
		return FrameworkK6
	}
	var js []Framework
	for _, fw := range pkg {
		switch fw {
		case FrameworkVitest, FrameworkJest, FrameworkPlaywright, FrameworkCypress:
			js = append(js, fw)
		}
	}
	switch len(js) {
	case 0:
		if parsed.UsesGlobals {
			return FrameworkJest
		}
		return FrameworkNodeTest
	case 1:
		return js[0]
	}
	lower := strings.ToLower(file)
	for _, fw := range js {
		if fw == FrameworkPlaywright && (strings.Contains(lower, "e2e") || strings.Contains(lower, "playwright") || strings.Contains(lower, "/ui/")) {
			return fw
		}
	}
	for _, fw := range js {
		if fw != FrameworkPlaywright {
			return fw
		}
	}
	return js[0]
}
