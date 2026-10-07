package scout

import (
	"bufio"
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strings"
)

// unit is one deployable part of a repository: the repository root, or a
// directory under services/ or apps/ that has its own manifest.
type unit struct {
	root       string
	name       string
	languages  []string
	frameworks []string
	deps       map[string]bool
	text       string
	scripts    map[string]string
	manifest   bool
	kinds      map[string]bool
	ports      []string
}

func newUnit(root, name string) *unit {
	return &unit{root: root, name: name, deps: map[string]bool{}, scripts: map[string]string{}, kinds: map[string]bool{}}
}

var serviceParents = map[string]bool{"services": true, "apps": true, "microservices": true}

func isServiceDir(dir string) bool {
	parts := strings.Split(dir, "/")
	return len(parts) == 2 && serviceParents[parts[0]]
}

func dirOf(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

func join(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// unitOf returns the deepest unit whose root contains p.
func (r *repoResult) unitOf(p string) *unit {
	var best *unit
	for _, u := range r.units {
		if u.root == "" || p == u.root || strings.HasPrefix(p, u.root+"/") {
			if best == nil || len(u.root) > len(best.root) {
				best = u
			}
		}
	}
	return best
}

var (
	goRequire   = regexp.MustCompile(`^\s*(?:require\s+)?([A-Za-z0-9][^\s]*)\s+v[0-9]`)
	goModule    = regexp.MustCompile(`^\s*module\s+(\S+)`)
	pyDepToken  = regexp.MustCompile(`^\s*["']?([A-Za-z0-9][A-Za-z0-9_.\-]*)`)
	pyQuoted    = regexp.MustCompile(`["']([A-Za-z0-9][A-Za-z0-9_.\-]*)\s*(?:[<>=!~\[;]|["'])`)
	semverTilde = regexp.MustCompile(`[<>=!~\[;].*$`)
)

// detectManifests creates the service units, then reads every manifest into the
// unit that owns it: languages, frameworks, dependencies, scripts.
func (r *repoResult) detectManifests(t *tree, tb *Tables, b *budget) {
	root := newUnit("", r.repoName)
	r.units = []*unit{root}
	for _, p := range t.files {
		if _, ok := tb.Manifests[path.Base(p)]; !ok {
			continue
		}
		if d := dirOf(p); isServiceDir(d) && r.unitOf(d).root != d {
			r.units = append(r.units, newUnit(d, path.Base(d)))
		}
	}
	for _, p := range t.files {
		base := path.Base(p)
		lang, ok := tb.Manifests[base]
		if !ok || strings.Count(p, "/") > 3 {
			continue
		}
		data, ok := t.read(b, p)
		if !ok {
			continue
		}
		u := r.unitOf(dirOf(p))
		u.manifest = true
		eco := ecoOf(lang)
		switch base {
		case "go.mod":
			parseGoMod(u, data)
		case "package.json":
			lang = parsePackageJSON(t, u, data, dirOf(p))
		case "pom.xml", "build.gradle", "build.gradle.kts":
			u.text += strings.ToLower(string(data)) + "\n"
		case "pyproject.toml", "requirements.txt", "Pipfile", "setup.py":
			parsePythonDeps(u, base, data)
		}
		u.languages = appendUnique(u.languages, lang)
		r.rep.Languages = appendUnique(r.rep.Languages, lang)
		for _, f := range tb.Frameworks {
			if f.Eco == eco && u.hasDep(f) {
				u.frameworks = appendUnique(u.frameworks, f.Name)
				r.rep.Frameworks = appendUnique(r.rep.Frameworks, f.Name)
				if f.Kind != "" {
					u.kinds[f.Kind] = true
				}
			}
		}
		if base == "package.json" {
			r.nodeTestCommand(t, u, dirOf(p))
		}
	}
	sort.Strings(r.rep.Languages)
	sort.Strings(r.rep.Frameworks)
	sort.Slice(r.units, func(i, j int) bool { return r.units[i].root < r.units[j].root })
}

func ecoOf(lang string) string {
	switch lang {
	case "go":
		return "go"
	case "javascript", "typescript":
		return "node"
	case "python":
		return "python"
	case "java":
		return "java"
	}
	return lang
}

func (u *unit) hasDep(f FrameworkRule) bool {
	switch f.Eco {
	case "go":
		for d := range u.deps {
			if d == f.Dep || strings.HasPrefix(d, f.Dep+"/") {
				return true
			}
		}
		return false
	case "java":
		return strings.Contains(u.text, f.Dep)
	}
	return u.deps[f.Dep]
}

func parseGoMod(u *unit, data []byte) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if m := goModule.FindStringSubmatch(line); m != nil {
			u.deps["module:"+m[1]] = true
			continue
		}
		if strings.Contains(line, "// indirect") {
			continue
		}
		if m := goRequire.FindStringSubmatch(line); m != nil {
			u.deps[m[1]] = true
		}
	}
}

func parsePackageJSON(t *tree, u *unit, data []byte, dir string) string {
	var pkg struct {
		Name    string            `json:"name"`
		Deps    map[string]string `json:"dependencies"`
		Dev     map[string]string `json:"devDependencies"`
		Scripts map[string]string `json:"scripts"`
	}
	lang := "javascript"
	if json.Unmarshal(data, &pkg) != nil {
		return lang
	}
	for d := range pkg.Deps {
		u.deps[d] = true
	}
	for d := range pkg.Dev {
		u.deps[d] = true
	}
	for k, v := range pkg.Scripts {
		u.scripts[k] = v
	}
	if u.deps["typescript"] || t.hasFile(join(dir, "tsconfig.json")) {
		lang = "typescript"
	}
	return lang
}

func parsePythonDeps(u *unit, base string, data []byte) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		var name string
		switch base {
		case "requirements.txt":
			if m := pyDepToken.FindStringSubmatch(line); m != nil {
				name = m[1]
			}
		default:
			for _, m := range pyQuoted.FindAllStringSubmatch(line, -1) {
				u.deps[normPy(m[1])] = true
			}
			if m := pyDepToken.FindStringSubmatch(semverTilde.ReplaceAllString(line, "")); m != nil {
				name = m[1]
			}
		}
		if name != "" {
			u.deps[normPy(name)] = true
		}
	}
}

func normPy(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "-")) }

// nodeTestCommand records the package manager's test command when the
// package.json has a test script.
func (r *repoResult) nodeTestCommand(t *tree, u *unit, dir string) {
	if u.scripts["test"] == "" {
		return
	}
	pm := "npm"
	for _, d := range []string{dir, ""} {
		switch {
		case t.hasFile(join(d, "pnpm-lock.yaml")):
			pm = "pnpm"
		case t.hasFile(join(d, "yarn.lock")):
			pm = "yarn"
		default:
			continue
		}
		break
	}
	r.defaultTests = appendUnique(r.defaultTests, r.inDir(dir, pm+" test"))
}
