package s03impact

import (
	"io/fs"
	"path"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
)

var (
	reRouteTag    = regexp.MustCompile(`(?s)<Route\b([^>]*?)/?>`)
	rePathAttr    = regexp.MustCompile(`\bpath\s*=\s*(?:\{\s*)?["'` + "`" + `]([^"'` + "`" + `]+)["'` + "`" + `]`)
	reElementAttr = regexp.MustCompile(`\b(?:element|Component|component)\s*=\s*\{\s*<?\s*([A-Z]\w*)`)
	reRouteObj    = regexp.MustCompile(`(?s)\bpath\s*:\s*["'` + "`" + `]([^"'` + "`" + `]+)["'` + "`" + `]\s*,[^{}]*?\b(?:element|Component|component)\s*:\s*<?\s*([A-Z]\w*)`)
	reImportBind  = regexp.MustCompile(`(?s)import\s+(?:(\w+)\s*,?\s*)?(?:\{([^}]*)\})?\s*from\s*["']([^"']+)["']`)
	reLazyBind    = regexp.MustCompile(`(?s)\b(\w+)\s*=\s*(?:React\.)?lazy\(\s*\(\s*\)\s*=>\s*import\(\s*["']([^"']+)["']`)
	reFileRoute   = regexp.MustCompile(`(?i)\.(jsx?|tsx?)$`)
)

type route struct {
	path string
	file string // route table file
	comp string // file that defines the routed component
}

// uiRoutes lists the routes whose component file is impacted, or whose route
// table was edited, plus file-system routes (pages/ and app/ directories)
// whose file is impacted.
func uiRoutes(head fs.FS, ix *code.Index, impact, changed map[string]bool) []string {
	var out []string
	next := nextRoots(head)
	for _, f := range ix.Files() {
		fi, _ := ix.File(f)
		if fi.Lang != code.JavaScript && fi.Lang != code.TypeScript {
			continue
		}
		if r := fileSystemRoute(f); r != "" && impact[f] && underAny(next, f) {
			out = append(out, r)
		}
		data, err := readSmall(head, f)
		if err != nil || !strings.Contains(string(data), "path") {
			continue
		}
		for _, r := range routesIn(ix, f, string(data)) {
			if impact[r.comp] || changed[r.file] {
				out = append(out, r.path)
			}
		}
	}
	return sortedUnique(out)
}

func routesIn(ix *code.Index, file, src string) []route {
	type pair struct{ path, comp string }
	var pairs []pair
	for _, m := range reRouteTag.FindAllStringSubmatch(src, -1) {
		p, c := rePathAttr.FindStringSubmatch(m[1]), reElementAttr.FindStringSubmatch(m[1])
		if p != nil && c != nil {
			pairs = append(pairs, pair{p[1], c[1]})
		}
	}
	for _, m := range reRouteObj.FindAllStringSubmatch(src, -1) {
		pairs = append(pairs, pair{m[1], m[2]})
	}
	if len(pairs) == 0 {
		return nil
	}
	bind := map[string]string{} // local name -> import specifier
	for _, m := range reImportBind.FindAllStringSubmatch(src, -1) {
		if m[1] != "" {
			bind[m[1]] = m[3]
		}
		for _, part := range strings.Split(m[2], ",") {
			f := strings.Fields(strings.TrimSpace(part))
			switch len(f) {
			case 1:
				bind[f[0]] = m[3]
			case 3:
				if f[1] == "as" {
					bind[f[2]] = m[3]
				}
			}
		}
	}
	for _, m := range reLazyBind.FindAllStringSubmatch(src, -1) {
		bind[m[1]] = m[2]
	}
	var out []route
	for _, p := range pairs {
		comp := file
		if spec, ok := bind[p.comp]; ok {
			if targets := ix.ResolveImport(file, spec); len(targets) > 0 {
				comp = targets[0]
			} else {
				continue
			}
		}
		out = append(out, route{path: p.path, file: file, comp: comp})
	}
	return out
}

// fileSystemRoute returns the route of a Next.js style page file, or "".
func fileSystemRoute(p string) string {
	if !reFileRoute.MatchString(p) {
		return ""
	}
	segs := strings.Split(strings.TrimSuffix(p, path.Ext(p)), "/")
	root := -1
	for i, s := range segs {
		if s == "pages" || s == "app" {
			root = i
		}
	}
	if root < 0 || root == len(segs)-1 {
		return ""
	}
	rest := segs[root+1:]
	last := rest[len(rest)-1]
	if strings.HasPrefix(last, "_") || rest[0] == "api" || strings.HasPrefix(path.Base(p), "layout.") {
		return ""
	}
	if segs[root] == "app" && last != "page" {
		return ""
	}
	if last == "index" || last == "page" {
		rest = rest[:len(rest)-1]
	}
	return "/" + strings.Join(rest, "/")
}

var reNextDep = regexp.MustCompile(`"next"\s*:`)

// nextRoots lists the directories that hold a Next.js app: a next.config file
// or a package.json that depends on next. Only there do pages/ and app/
// directories mean file-system routes.
func nextRoots(head fs.FS) []string {
	var roots []string
	_ = fs.WalkDir(head, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name != "." && skipDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case strings.HasPrefix(d.Name(), "next.config."):
			roots = append(roots, path.Dir(name))
		case d.Name() == "package.json":
			if data, err := readSmall(head, name); err == nil && reNextDep.Match(data) {
				roots = append(roots, path.Dir(name))
			}
		}
		return nil
	})
	return roots
}

func underAny(roots []string, file string) bool {
	for _, r := range roots {
		if r == "." || strings.HasPrefix(file, r+"/") {
			return true
		}
	}
	return false
}
