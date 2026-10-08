package code

import (
	"path"
	"strings"
)

var jsExts = []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"}

// resolveImport maps an import specifier of f to indexed files. A specifier it
// cannot place inside the tree (a third-party package) resolves to nothing.
func (ix *Index) resolveImport(f *FileIndex, spec string) []string {
	switch f.Lang {
	case Go:
		return ix.resolveGo(spec)
	case TypeScript, JavaScript:
		return ix.resolveJS(f.Path, spec)
	case Python:
		return ix.resolvePython(f.Path, spec)
	case Java:
		return ix.resolveJava(spec)
	}
	return nil
}

func (ix *Index) resolveGo(spec string) []string {
	for dir, mod := range ix.modules {
		var sub string
		switch {
		case spec == mod:
			sub = ""
		case strings.HasPrefix(spec, mod+"/"):
			sub = strings.TrimPrefix(spec, mod+"/")
		default:
			continue
		}
		target := path.Join(dir, sub)
		var out []string
		for _, p := range ix.pkgFiles[target] {
			if !strings.HasSuffix(p, "_test.go") {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func (ix *Index) resolveJS(from, spec string) []string {
	if !strings.HasPrefix(spec, ".") {
		return nil
	}
	base := path.Join(path.Dir(from), spec)
	for _, ext := range jsExts {
		if _, ok := ix.files[base+ext]; ok && (ext != "" || hasJSExt(base)) {
			return []string{base + ext}
		}
	}
	for _, ext := range jsExts[1:] {
		if _, ok := ix.files[path.Join(base, "index"+ext)]; ok {
			return []string{path.Join(base, "index"+ext)}
		}
	}
	// ESM sources import "./x.js" for "./x.ts".
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		stem := base[:i]
		for _, ext := range jsExts[1:] {
			if _, ok := ix.files[stem+ext]; ok {
				return []string{stem + ext}
			}
		}
	}
	return nil
}

func hasJSExt(p string) bool {
	l, ok := LanguageOf(p)
	return ok && (l == JavaScript || l == TypeScript)
}

func (ix *Index) resolvePython(from, spec string) []string {
	dots := len(spec) - len(strings.TrimLeft(spec, "."))
	mod := strings.ReplaceAll(strings.TrimLeft(spec, "."), ".", "/")
	var bases []string
	if dots > 0 {
		dir := path.Dir(from)
		for i := 1; i < dots; i++ {
			dir = path.Dir(dir)
		}
		bases = []string{dir}
	} else {
		for dir := path.Dir(from); ; dir = path.Dir(dir) {
			bases = append(bases, dir)
			if dir == "." || dir == "/" {
				break
			}
		}
	}
	for _, b := range bases {
		for _, cand := range []string{path.Join(b, mod) + ".py", path.Join(b, mod, "__init__.py")} {
			if mod == "" && strings.HasSuffix(cand, ".py") && !strings.HasSuffix(cand, "__init__.py") {
				continue
			}
			if _, ok := ix.files[cand]; ok {
				return []string{cand}
			}
		}
	}
	return nil
}

func (ix *Index) resolveJava(spec string) []string {
	rel := strings.ReplaceAll(spec, ".", "/")
	if strings.HasSuffix(rel, "/*") {
		dir := strings.TrimSuffix(rel, "/*")
		var out []string
		for _, p := range ix.order {
			if d := path.Dir(p); ix.files[p].Lang == Java && (d == dir || strings.HasSuffix(d, "/"+dir)) {
				out = append(out, p)
			}
		}
		return out
	}
	// A static import names a member: try the class path with and without the last segment.
	for _, cand := range []string{rel, path.Dir(rel)} {
		var out []string
		for _, p := range ix.order {
			if ix.files[p].Lang == Java && (strings.HasSuffix(p, "/"+cand+".java") || p == cand+".java") {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}
