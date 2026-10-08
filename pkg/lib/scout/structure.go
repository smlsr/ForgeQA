package scout

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

var wordSplit = regexp.MustCompile(`[/\-_. ]+`)

// words returns the lower-case words of a path, without the extension of its
// last segment.
func words(p string) []string {
	if ext := path.Ext(p); ext != "" {
		p = strings.TrimSuffix(p, ext)
	}
	return wordSplit.Split(strings.ToLower(p), -1)
}

func isTestFile(base string) bool {
	return strings.Contains(base, "_test.") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") ||
		strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "Test.java") || strings.HasSuffix(base, "Tests.java")
}

// evidence reports whether the words of p may count as proof of a service kind or
// a voice surface: not a test, doc, example or fixture path.
func (tb *Tables) evidence(p string) ([]string, bool) {
	if isTestFile(path.Base(p)) {
		return nil, false
	}
	ws := words(p)
	for _, w := range ws {
		if tb.evSkip[w] {
			return nil, false
		}
	}
	return ws, true
}

// detectTests finds test roots and the frameworks that run in them.
func (r *repoResult) detectTests(t *tree, tb *Tables) {
	var named []string
	for _, d := range t.dirs {
		if tb.isTestDir(path.Base(d)) && t.hasFilesUnder(d) && !underAny(d, named) {
			named = append(named, d)
		}
	}
	roots := map[string]bool{}
	for _, d := range named {
		roots[d] = true
	}
	for _, p := range t.files {
		base := path.Base(p)
		if underAny(dirOf(p), named) || !r.isTestSource(tb, base) {
			continue
		}
		roots[collapse(dirOf(p))] = true
	}
	paths := make([]string, 0, len(roots))
	for d := range roots {
		paths = append(paths, d)
	}
	sort.Strings(paths)
	if len(paths) > maxTestRoots {
		paths = paths[:maxTestRoots]
	}
	for _, d := range paths {
		tr := TestRoot{Path: r.pfx(rootLabel(d)), Frameworks: r.rootFrameworks(t, tb, d)}
		if len(tr.Frameworks) == 0 {
			continue
		}
		r.rep.TestRoots = append(r.rep.TestRoots, tr.Path)
		r.rep.TestRootDetails = append(r.rep.TestRootDetails, tr)
	}
}

func rootLabel(d string) string {
	if d == "" {
		return "./"
	}
	return d + "/"
}

// collapse trims a colocated test directory to its first two segments, so a Go
// repository with tests in every package reports pkg/lib/ and not 80 packages.
func collapse(dir string) string {
	parts := strings.Split(dir, "/")
	if len(parts) > 2 {
		return strings.Join(parts[:2], "/")
	}
	return dir
}

func underAny(dir string, roots []string) bool {
	for _, r := range roots {
		if dir == r || strings.HasPrefix(dir, r+"/") {
			return true
		}
	}
	return false
}

func (r *repoResult) isTestSource(tb *Tables, base string) bool {
	for _, rule := range tb.TestFrameworks {
		if tb.matchesFile(rule.Files, base) {
			return true
		}
	}
	return false
}

// rootFrameworks returns the frameworks that run in a test root. A rule holds
// when the root has a file of the rule, the owning unit has one of the rule's
// dependencies, and at least one of those files is not claimed by a framework in
// the rule's yieldTo.
func (r *repoResult) rootFrameworks(t *tree, tb *Tables, dir string) []string {
	prefix := dir + "/"
	if dir == "" {
		prefix = ""
	}
	u := r.unitOf(dir)
	var files []string
	for _, p := range t.files {
		if prefix == "" || strings.HasPrefix(p, prefix) {
			files = append(files, path.Base(p))
		}
	}
	holds := func(rule TestFrameworkRule) []string {
		if len(rule.Deps) > 0 {
			ok := false
			for _, d := range rule.Deps {
				ok = ok || u.deps[d]
			}
			if !ok {
				return nil
			}
		}
		var match []string
		for _, f := range files {
			if tb.matchesFile(rule.Files, f) {
				match = append(match, f)
			}
		}
		return match
	}
	byName := map[string]TestFrameworkRule{}
	for _, rule := range tb.TestFrameworks {
		byName[rule.Name] = rule
	}
	var out []string
	for _, rule := range tb.TestFrameworks {
		own := holds(rule)
		for _, f := range own {
			claimed := false
			for _, y := range rule.YieldTo {
				if other, ok := byName[y]; ok && tb.matchesFile(other.Files, f) && len(holds(other)) > 0 {
					claimed = true
				}
			}
			if !claimed {
				out = append(out, rule.Name)
				break
			}
		}
	}
	return out
}

// detectVoice lists the paths that look like a voice surface: directories and
// files with a SIP, RTP or twoway word in their name, and manifests or compose
// files that name a voice dependency or image.
func (r *repoResult) detectVoice(t *tree, tb *Tables) {
	hit := func(p string) bool {
		ws, ok := tb.evidence(p)
		if !ok {
			return false
		}
		for _, w := range ws {
			for _, v := range tb.Voice.PathWords {
				if w == v {
					return true
				}
			}
		}
		return false
	}
	var found []string
	for _, d := range t.dirs {
		if hit(d) && !underAny(d, found) {
			found = append(found, d)
		}
	}
	for _, p := range t.files {
		if !underAny(p, found) && hit(p) && !strings.HasSuffix(p, ".md") {
			found = append(found, p)
		}
	}
	for _, u := range r.units {
		for dep := range u.deps {
			for _, tok := range tb.Voice.DepTokens {
				if strings.Contains(strings.ToLower(dep), tok) {
					found = appendUnique(found, join(u.root, manifestFor(t, u)))
				}
			}
		}
	}
	for _, cs := range r.rep.ComposeServices {
		for _, c := range cs.Capabilities {
			if c == "sip" {
				found = appendUnique(found, strings.TrimPrefix(cs.File, r.prefix))
			}
		}
	}
	sort.Strings(found)
	for _, p := range found {
		label := p
		if t.dirOf[p] {
			label += "/"
		}
		r.rep.VoicePaths = append(r.rep.VoicePaths, r.pfx(label))
	}
	for _, p := range found {
		if t.dirOf[p] {
			r.unitOf(p).kinds["voice"] = true
		} else {
			r.unitOf(dirOf(p)).kinds["voice"] = true
		}
	}
}

func manifestFor(t *tree, u *unit) string {
	for _, n := range []string{"go.mod", "package.json", "pyproject.toml", "requirements.txt", "pom.xml"} {
		if t.hasFile(join(u.root, n)) {
			return n
		}
	}
	return "go.mod"
}

// detectKinds sets the service kinds of every unit from frameworks, path words and
// message-broker evidence.
func (r *repoResult) detectKinds(t *tree, tb *Tables) {
	brokerInRepo := false
	for _, cs := range r.rep.ComposeServices {
		for _, c := range cs.Capabilities {
			switch c {
			case "redis", "kafka", "amqp", "nats":
				brokerInRepo = true
			}
		}
	}
	for _, u := range r.units {
		for d := range u.deps {
			if tb.isBrokerDep(d) {
				brokerInRepo = true
			}
		}
	}
	apply := func(u *unit, ws []string, isDir bool) {
		for kind, kws := range tb.PathKinds {
			if (kind == "consumer" && !brokerInRepo) || (kind == "logger" && !isDir) {
				continue
			}
			for _, w := range ws {
				for _, kw := range kws {
					if w == kw {
						u.kinds[kind] = true
					}
				}
			}
		}
	}
	for _, d := range t.dirs {
		if ws, ok := tb.evidence(d); ok {
			apply(r.unitOf(d), ws, true)
		}
	}
	for _, p := range t.files {
		u := r.unitOf(dirOf(p))
		if ws, ok := tb.evidence(p); ok {
			apply(u, ws, false)
		}
		if base := path.Base(p); base == "index.html" || (strings.HasPrefix(base, "App.") && (strings.HasSuffix(base, "x") || strings.HasSuffix(base, ".vue") || strings.HasSuffix(base, ".svelte"))) {
			if _, ok := tb.evidence(p); ok {
				u.kinds["ui"] = true
			}
		}
	}
	for _, u := range r.units {
		for d := range u.deps {
			if mod, ok := strings.CutPrefix(d, "module:"); ok {
				apply(u, words(path.Base(mod)), true)
			}
		}
		if u.kinds["ui"] {
			delete(u.kinds, "logger")
		}
	}
}

var kindOrder = []string{"api", "ui", "consumer", "worker", "logger", "voice"}

// services returns one Service per unit that has a manifest or a kind.
func (r *repoResult) services() []Service {
	var out []Service
	for _, u := range r.units {
		var kinds []string
		for _, k := range kindOrder {
			if u.kinds[k] {
				kinds = append(kinds, k)
			}
		}
		if len(kinds) == 0 && !u.manifest {
			continue
		}
		root := r.pfx(u.root)
		if u.root == "" {
			root = strings.TrimSuffix(r.prefix, "/")
			if root == "" {
				root = "."
			}
		}
		ports := append([]string(nil), u.ports...)
		sort.Strings(ports)
		out = append(out, Service{Name: u.name, Repo: r.repoLabel(), Path: root, Kinds: kinds, Languages: u.languages, Frameworks: u.frameworks, Ports: ports})
	}
	return out
}

// detectAreas proposes areas from top-level directories and OpenAPI tags.
func (r *repoResult) detectAreas(t *tree, tb *Tables) {
	var areas []string
	for _, d := range t.dirs {
		parts := strings.Split(d, "/")
		name := strings.ToLower(parts[0])
		switch {
		case len(parts) == 1 && tb.areaCont[name]:
		case len(parts) == 2 && tb.areaCont[strings.ToLower(parts[0])]:
			name = strings.ToLower(parts[1])
		case len(parts) == 1:
		default:
			continue
		}
		if strings.HasPrefix(name, ".") || tb.areaSkip[name] || tb.areaCont[name] {
			continue
		}
		areas = appendUnique(areas, name)
	}
	for _, tag := range r.tags {
		areas = appendUnique(areas, strings.ToLower(strings.TrimSpace(tag)))
	}
	sort.Strings(areas)
	if len(areas) > maxAreas {
		areas = areas[:maxAreas]
	}
	r.areas = areas
}

// detectSeeds finds seed scripts by name.
func (r *repoResult) detectSeeds(t *tree, tb *Tables) {
	for _, p := range t.files {
		base := strings.ToLower(path.Base(p))
		if strings.HasPrefix(base, "seed") && !isTestFile(base) && !strings.HasSuffix(base, ".md") {
			if _, ok := tb.evidence(p); ok && len(r.seeds) < 3 {
				r.seeds = append(r.seeds, p)
			}
		}
	}
}
