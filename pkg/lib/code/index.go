package code

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// maxFileBytes is the largest source file the index reads.
const maxFileBytes = 1 << 20

var defaultIgnoredDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "bin": true,
	"target": true, "__pycache__": true, ".venv": true, "venv": true, ".next": true, ".turbo": true, "coverage": true,
}

// BuildOptions tune [BuildIndex].
type BuildOptions struct {
	// Ignore lists extra directory names to skip.
	Ignore []string
}

// Index is the symbol, call and import graph of one tree.
type Index struct {
	files   map[string]*FileIndex
	order   []string
	modules map[string]string // directory of a go.mod -> module path

	callers   map[string][]Symbol
	importers map[string][]string
	pkgFiles  map[string][]string // directory -> Go files
}

// NewIndex builds an Index from parsed files and the Go modules found in the tree.
func NewIndex(files []FileIndex, modules map[string]string) *Index {
	ix := &Index{files: map[string]*FileIndex{}, modules: modules}
	if ix.modules == nil {
		ix.modules = map[string]string{}
	}
	for i := range files {
		f := files[i]
		ix.files[f.Path] = &f
		ix.order = append(ix.order, f.Path)
	}
	sort.Strings(ix.order)
	ix.link()
	return ix
}

// BuildIndex parses every supported file of fsys. A file that fails to parse is
// skipped and its path is returned in skipped.
func BuildIndex(ctx context.Context, fsys fs.FS, p Parser, opt BuildOptions) (ix *Index, skipped []string, err error) {
	ignore := map[string]bool{}
	for k := range defaultIgnoredDirs {
		ignore[k] = true
	}
	for _, d := range opt.Ignore {
		ignore[d] = true
	}
	var files []FileIndex
	modules := map[string]string{}
	err = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if d.IsDir() {
			if name != "." && ignore[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() == "go.mod" {
			if data, rerr := fs.ReadFile(fsys, name); rerr == nil {
				if m := moduleOf(data); m != "" {
					modules[path.Dir(name)] = m
				}
			}
			return nil
		}
		lang, ok := LanguageOf(name)
		if !ok {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || info.Size() > maxFileBytes {
			skipped = append(skipped, name)
			return nil
		}
		data, rerr := fs.ReadFile(fsys, name)
		if rerr != nil {
			skipped = append(skipped, name)
			return nil
		}
		fi, perr := p.Parse(lang, name, data)
		if perr != nil {
			skipped = append(skipped, name)
			return nil
		}
		files = append(files, fi)
		return nil
	})
	if err != nil {
		return nil, skipped, err
	}
	return NewIndex(files, modules), skipped, nil
}

func moduleOf(gomod []byte) string {
	for _, l := range bytes.Split(gomod, []byte("\n")) {
		t := strings.TrimSpace(string(l))
		if rest, ok := strings.CutPrefix(t, "module"); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

// Files returns every indexed path, sorted.
func (ix *Index) Files() []string { return append([]string(nil), ix.order...) }

// File returns the index of one file.
func (ix *Index) File(p string) (FileIndex, bool) {
	f, ok := ix.files[p]
	if !ok {
		return FileIndex{}, false
	}
	return *f, true
}

// All returns every file index, sorted by path.
func (ix *Index) All() []FileIndex {
	out := make([]FileIndex, 0, len(ix.order))
	for _, p := range ix.order {
		out = append(out, *ix.files[p])
	}
	return out
}

// Modules returns the Go module path of every directory that holds a go.mod.
func (ix *Index) Modules() map[string]string {
	out := make(map[string]string, len(ix.modules))
	for k, v := range ix.modules {
		out[k] = v
	}
	return out
}

// Symbols returns every symbol, sorted by file and line.
func (ix *Index) Symbols() []Symbol {
	var out []Symbol
	for _, p := range ix.order {
		out = append(out, ix.files[p].Symbols...)
	}
	return out
}

// SymbolsNamed returns the definitions called name (a bare or a Container.Name form).
func (ix *Index) SymbolsNamed(name string) []Symbol {
	var out []Symbol
	for _, p := range ix.order {
		for _, s := range ix.files[p].Symbols {
			if s.Name == name || s.Qualified() == name {
				out = append(out, s)
			}
		}
	}
	return out
}

// SymbolsInRange returns the innermost symbols of file that overlap the lines
// start..end. A class whose method changed is not reported, the method is.
func (ix *Index) SymbolsInRange(file string, start, end int) []Symbol {
	f, ok := ix.files[file]
	if !ok {
		return nil
	}
	var hit []Symbol
	for _, s := range f.Symbols {
		if s.Line <= end && s.EndLine >= start {
			hit = append(hit, s)
		}
	}
	var out []Symbol
	for _, s := range hit {
		inner := false
		for _, t := range hit {
			if t != s && t.Line >= s.Line && t.EndLine <= s.EndLine && (t.Line > s.Line || t.EndLine < s.EndLine) {
				inner = true
				break
			}
		}
		if !inner {
			out = append(out, s)
		}
	}
	return out
}

func (ix *Index) enclosing(f *FileIndex, line int) (Symbol, bool) {
	best, found := Symbol{}, false
	for _, s := range f.Symbols {
		if s.Line <= line && line <= s.EndLine && (!found || s.EndLine-s.Line <= best.EndLine-best.Line) {
			best, found = s, true
		}
	}
	return best, found
}

func (ix *Index) link() {
	ix.callers = map[string][]Symbol{}
	ix.importers = map[string][]string{}
	ix.pkgFiles = map[string][]string{}
	for _, p := range ix.order {
		if ix.files[p].Lang == Go {
			ix.pkgFiles[path.Dir(p)] = append(ix.pkgFiles[path.Dir(p)], p)
		}
	}
	seen := map[string]bool{}
	for _, p := range ix.order {
		f := ix.files[p]
		for _, c := range f.Calls {
			caller, ok := ix.enclosing(f, c.Line)
			if !ok {
				continue
			}
			if caller.Name == c.Name {
				continue
			}
			key := c.Name + "\x00" + caller.File + "\x00" + caller.Qualified()
			if seen[key] {
				continue
			}
			seen[key] = true
			ix.callers[c.Name] = append(ix.callers[c.Name], caller)
		}
		for _, spec := range f.Imports {
			for _, target := range ix.resolveImport(f, spec) {
				if target != p {
					ix.importers[target] = append(ix.importers[target], p)
				}
			}
		}
	}
	for k, v := range ix.importers {
		sort.Strings(v)
		ix.importers[k] = dedupe(v)
	}
}

// ResolveImport maps an import specifier written in file from to the indexed
// files it names. A third-party specifier resolves to nothing.
func (ix *Index) ResolveImport(from, spec string) []string {
	f, ok := ix.files[from]
	if !ok {
		return nil
	}
	return ix.resolveImport(f, spec)
}

// Callers returns the symbols that call a function, method or type called name,
// sorted by file and line. The graph is by name: two definitions with the same
// name share their callers.
func (ix *Index) Callers(name string) []Symbol {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	out := append([]Symbol(nil), ix.callers[name]...)
	sortSymbols(out)
	return out
}

// Importers returns the files that import file (for Go, that import its package).
func (ix *Index) Importers(file string) []string {
	return append([]string(nil), ix.importers[file]...)
}

// PackageFiles returns the Go files of directory dir.
func (ix *Index) PackageFiles(dir string) []string {
	return append([]string(nil), ix.pkgFiles[dir]...)
}

func sortSymbols(s []Symbol) {
	sort.Slice(s, func(i, j int) bool {
		if s[i].File != s[j].File {
			return s[i].File < s[j].File
		}
		return s[i].Line < s[j].Line
	})
}

// Reach is what a walk from some seeds finds.
type Reach struct {
	// Files are the seed files and every file that imports one within the depth,
	// plus the files that define a reached caller.
	Files []string
	// Symbols are the seed symbols and their callers within the depth.
	Symbols []Symbol
}

// Walk follows callers and importers from the seeds for at most depth hops.
func (ix *Index) Walk(files []string, symbols []Symbol, depth int) Reach {
	fileSet := map[string]bool{}
	symSet := map[string]Symbol{}
	key := func(s Symbol) string { return s.File + "\x00" + s.Qualified() }

	frontier := []string{}
	for _, f := range files {
		if !fileSet[f] {
			fileSet[f] = true
			frontier = append(frontier, f)
		}
	}
	for d := 0; d < depth && len(frontier) > 0; d++ {
		var next []string
		for _, f := range frontier {
			for _, imp := range ix.importers[f] {
				if !fileSet[imp] {
					fileSet[imp] = true
					next = append(next, imp)
				}
			}
		}
		frontier = next
	}

	symFrontier := []Symbol{}
	for _, s := range symbols {
		if _, ok := symSet[key(s)]; !ok {
			symSet[key(s)] = s
			symFrontier = append(symFrontier, s)
		}
	}
	for d := 0; d < depth && len(symFrontier) > 0; d++ {
		var next []Symbol
		for _, s := range symFrontier {
			for _, c := range ix.Callers(s.Name) {
				if _, ok := symSet[key(c)]; !ok {
					symSet[key(c)] = c
					next = append(next, c)
				}
			}
		}
		symFrontier = next
	}

	var r Reach
	for _, s := range symSet {
		r.Symbols = append(r.Symbols, s)
		fileSet[s.File] = true
	}
	sortSymbols(r.Symbols)
	for f := range fileSet {
		r.Files = append(r.Files, f)
	}
	sort.Strings(r.Files)
	return r
}
