package gitlab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var errSearchLimit = errors.New("gitlab: local search limit reached")

const (
	maxLocalHits     = 200
	maxLocalFileSize = 1 << 20
)

// ListFiles lists the entries directly under path at ref. An empty ref is the
// default branch and an empty path the repository root.
func (a *Adapter) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	if p := strings.Trim(path, "/"); p != "" {
		q.Set("path", p)
	}
	type entry struct {
		Type string `json:"type"`
		Path string `json:"path"`
	}
	items, err := listAll[entry](ctx, a, "list files", "/repository/tree", q)
	if err != nil {
		return nil, err
	}
	out := make([]common.RepoFile, 0, len(items))
	for _, it := range items {
		out = append(out, common.RepoFile{Path: it.Path, IsDir: it.Type == "tree"})
	}
	return out, nil
}

// GetFile returns the raw content of path at ref.
func (a *Adapter) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	if err := needRefAndPath(ref, path); err != nil {
		return nil, err
	}
	u := a.projectURL("/repository/files/"+escapeFilePath(path)+"/raw", url.Values{"ref": {ref}})
	return a.getRaw(ctx, "get file", u)
}

// Blame attributes every line of path at ref to the author name and commit of
// the chunk it belongs to. Author emails are not returned.
func (a *Adapter) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if err := needRefAndPath(ref, path); err != nil {
		return nil, err
	}
	var chunks []struct {
		Commit struct {
			ID         string `json:"id"`
			AuthorName string `json:"author_name"`
		} `json:"commit"`
		Lines []string `json:"lines"`
	}
	u := a.projectURL("/repository/files/"+escapeFilePath(path)+"/blame", url.Values{"ref": {ref}})
	if _, err := a.call(ctx, "blame", http.MethodGet, u, nil, &chunks); err != nil {
		return nil, err
	}
	var out []common.BlameLine
	n := 0
	for _, c := range chunks {
		for range c.Lines {
			n++
			out = append(out, common.BlameLine{Line: n, Author: c.Commit.AuthorName, Commit: c.Commit.ID})
		}
	}
	return out, nil
}

// Diff compares head against base directly (not against their merge base) and
// returns a git-style patch with the changed paths.
func (a *Adapter) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	if base == "" || head == "" {
		return common.DiffResult{}, fmt.Errorf("%w: diff needs a base and a head", ports.ErrInvalid)
	}
	var cmp struct {
		Diffs []fileDiff `json:"diffs"`
	}
	u := a.projectURL("/repository/compare", url.Values{"from": {base}, "to": {head}, "straight": {"true"}})
	if _, err := a.call(ctx, "compare", http.MethodGet, u, nil, &cmp); err != nil {
		return common.DiffResult{}, err
	}
	return buildDiff(cmp.Diffs), nil
}

// Search looks for query in file content. With advancedSearch it asks GitLab's
// blob search; else with a local clone it walks the clone for the literal text;
// else it falls back to GitLab's basic blob search.
func (a *Adapter) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("%w: search needs a query", ports.ErrInvalid)
	}
	if !a.cfg.AdvancedSearch && a.cfg.LocalClonePath != "" {
		return searchLocal(ctx, a.cfg.LocalClonePath, query)
	}
	var hits []struct {
		Path     string `json:"path"`
		Filename string `json:"filename"`
	}
	u := a.projectURL("/search", url.Values{"scope": {"blobs"}, "search": {query}, "per_page": {perPage}})
	if _, err := a.call(ctx, "search", http.MethodGet, u, nil, &hits); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]common.RepoFile, 0, len(hits))
	for _, h := range hits {
		p := h.Path
		if p == "" {
			p = h.Filename
		}
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, common.RepoFile{Path: p})
	}
	return out, nil
}

func needRefAndPath(ref, path string) error {
	if ref == "" || strings.Trim(path, "/") == "" {
		return fmt.Errorf("%w: a ref and a path are required", ports.ErrInvalid)
	}
	return nil
}

type fileDiff struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	AMode       string `json:"a_mode"`
	BMode       string `json:"b_mode"`
	Diff        string `json:"diff"`
	NewFile     bool   `json:"new_file"`
	RenamedFile bool   `json:"renamed_file"`
	DeletedFile bool   `json:"deleted_file"`
}

func (d fileDiff) changed() common.ChangedFile {
	switch {
	case d.NewFile:
		return common.ChangedFile{Path: d.NewPath, Status: "added"}
	case d.DeletedFile:
		return common.ChangedFile{Path: d.OldPath, Status: "deleted"}
	case d.RenamedFile:
		return common.ChangedFile{Path: d.NewPath, OldPath: d.OldPath, Status: "renamed"}
	}
	return common.ChangedFile{Path: d.NewPath, Status: "modified"}
}

// patch renders one file as a git-style patch. GitLab's diff field starts at
// the first hunk, so the headers are rebuilt here.
func (d fileDiff) patch() string {
	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n", d.OldPath, d.NewPath)
	oldName, newName := "a/"+d.OldPath, "b/"+d.NewPath
	switch {
	case d.NewFile:
		fmt.Fprintf(&b, "new file mode %s\n", d.BMode)
		oldName = "/dev/null"
	case d.DeletedFile:
		fmt.Fprintf(&b, "deleted file mode %s\n", d.AMode)
		newName = "/dev/null"
	case d.RenamedFile:
		fmt.Fprintf(&b, "rename from %s\nrename to %s\n", d.OldPath, d.NewPath)
	}
	if d.Diff != "" {
		fmt.Fprintf(&b, "--- %s\n+++ %s\n%s", oldName, newName, d.Diff)
		if !strings.HasSuffix(d.Diff, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func buildDiff(diffs []fileDiff) common.DiffResult {
	var res common.DiffResult
	var patch strings.Builder
	for _, d := range diffs {
		res.Files = append(res.Files, d.changed())
		patch.WriteString(d.patch())
	}
	res.Patch = patch.String()
	return res
}

// searchLocal walks a clone for files holding query as literal text. It skips
// .git, symlinks, files over 1 MiB and binary files, and stops at 200 hits.
func searchLocal(ctx context.Context, root, query string) ([]common.RepoFile, error) {
	needle := []byte(query)
	var out []common.RepoFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxLocalFileSize {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		if head := b[:min(len(b), 8000)]; bytes.IndexByte(head, 0) >= 0 {
			return nil
		}
		if !bytes.Contains(b, needle) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, common.RepoFile{Path: filepath.ToSlash(rel), Size: info.Size()})
		if len(out) >= maxLocalHits {
			return errSearchLimit
		}
		return nil
	})
	if err != nil && !errors.Is(err, errSearchLimit) {
		return nil, fmt.Errorf("gitlab: search local clone: %w", err)
	}
	return out, nil
}
