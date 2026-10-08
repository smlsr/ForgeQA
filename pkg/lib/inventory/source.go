package inventory

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Source reads the repository under test at a ref.
type Source interface {
	// List returns the entries directly under dir ("" is the root). Paths are
	// repository-relative.
	List(ctx context.Context, ref, dir string) ([]common.RepoFile, error)
	// Get returns the content of a file. A missing file returns ports.ErrNotFound.
	Get(ctx context.Context, ref, file string) ([]byte, error)
}

// ScmSource reads through a connector; ports.Scm satisfies it.
type ScmSource interface {
	ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error)
	GetFile(ctx context.Context, ref, path string) ([]byte, error)
}

// FromScm adapts a connector to a Source.
func FromScm(s ScmSource) Source { return scmSource{s} }

type scmSource struct{ s ScmSource }

func (a scmSource) List(ctx context.Context, ref, dir string) ([]common.RepoFile, error) {
	return a.s.ListFiles(ctx, ref, dir)
}

func (a scmSource) Get(ctx context.Context, ref, file string) ([]byte, error) {
	return a.s.GetFile(ctx, ref, file)
}

// FromFS adapts a file system (a checkout, a fixture folder) to a Source. The
// ref is ignored.
func FromFS(fsys fs.FS) Source { return fsSource{fsys} }

type fsSource struct{ fsys fs.FS }

func (a fsSource) List(_ context.Context, _, dir string) ([]common.RepoFile, error) {
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(a.fsys, dir)
	if err != nil {
		return nil, err
	}
	out := make([]common.RepoFile, 0, len(entries))
	for _, e := range entries {
		p := e.Name()
		if dir != "." {
			p = dir + "/" + e.Name()
		}
		out = append(out, common.RepoFile{Path: p, IsDir: e.IsDir()})
	}
	return out, nil
}

func (a fsSource) Get(_ context.Context, _, file string) ([]byte, error) {
	b, err := fs.ReadFile(a.fsys, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ports.ErrNotFound
	}
	return b, err
}

// skippedDirs are never indexed: dependencies, build output and VCS metadata.
var skippedDirs = map[string]bool{
	"node_modules": true, "vendor": true, ".git": true, "dist": true, "build": true, "target": true,
	"__pycache__": true, ".venv": true, "venv": true, ".next": true, "coverage": true, ".turbo": true,
}

func skipped(file string) bool {
	for _, seg := range strings.Split(file, "/") {
		if skippedDirs[seg] {
			return true
		}
	}
	return false
}

// walkTests lists every test file under the root, sorted.
func walkTests(ctx context.Context, src Source, ref string) ([]string, error) {
	var out []string
	var visit func(dir string) error
	visit = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := src.List(ctx, ref, dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := strings.TrimSuffix(e.Path, "/")
			if e.IsDir {
				if skippedDirs[path.Base(p)] {
					continue
				}
				if err := visit(p); err != nil {
					return err
				}
				continue
			}
			if isTestFile(p) {
				out = append(out, p)
			}
		}
		return nil
	}
	if err := visit(""); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}
