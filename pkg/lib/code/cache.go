package code

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Indexer builds the index of a commit and caches it in the object store, so a
// second analysis of the same commit reads one JSON object instead of parsing
// the tree.
type Indexer struct {
	// Parser reads the files. Nil means [DefaultParser].
	Parser Parser
	// Store holds the cache. Nil disables caching.
	Store ports.ObjectStore
	// Namespace prefixes the cache key, typically the project id.
	Namespace string
	// Build tunes the tree walk.
	Build BuildOptions
}

// LoadResult is an index and how it was obtained.
type LoadResult struct {
	Index *Index
	// Cached is true when the index came from the object store.
	Cached bool
	// Skipped lists files that could not be parsed.
	Skipped []string
	// CacheErr is a failure to read or write the cache. It never fails the load.
	CacheErr error
}

type cacheDoc struct {
	Commit  string            `json:"commit"`
	Parser  string            `json:"parser"`
	Modules map[string]string `json:"modules,omitempty"`
	Files   []FileIndex       `json:"files"`
}

// CacheKey is sha256(commit + parser version) under the namespace.
func (x *Indexer) CacheKey(commit string) string {
	h := sha256.Sum256([]byte(commit + "\x00" + x.parser().Version()))
	key := "code-index/" + hex.EncodeToString(h[:]) + ".json"
	if x.Namespace != "" {
		key = "code-index/" + x.Namespace + "/" + hex.EncodeToString(h[:]) + ".json"
	}
	return key
}

func (x *Indexer) parser() Parser {
	if x.Parser != nil {
		return x.Parser
	}
	return DefaultParser()
}

// Load returns the index of fsys at commit. An empty commit is never cached.
func (x *Indexer) Load(ctx context.Context, commit string, fsys fs.FS) (LoadResult, error) {
	var res LoadResult
	useCache := x.Store != nil && commit != ""
	if useCache {
		doc, err := x.read(ctx, commit)
		switch {
		case err == nil:
			res.Index, res.Cached = NewIndex(doc.Files, doc.Modules), true
			return res, nil
		case !errors.Is(err, ports.ErrNotFound):
			res.CacheErr = err
		}
	}
	ix, skipped, err := BuildIndex(ctx, fsys, x.parser(), x.Build)
	if err != nil {
		return res, fmt.Errorf("code: index %s: %w", commit, err)
	}
	res.Index, res.Skipped = ix, skipped
	if useCache {
		raw, merr := json.Marshal(cacheDoc{Commit: commit, Parser: x.parser().Version(), Modules: ix.Modules(), Files: ix.All()})
		if merr == nil {
			_, merr = x.Store.Put(ctx, x.CacheKey(commit), bytes.NewReader(raw), int64(len(raw)), "application/json")
		}
		if merr != nil {
			res.CacheErr = merr
		}
	}
	return res, nil
}

func (x *Indexer) read(ctx context.Context, commit string) (cacheDoc, error) {
	rc, _, err := x.Store.Get(ctx, x.CacheKey(commit))
	if err != nil {
		return cacheDoc{}, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil {
		return cacheDoc{}, err
	}
	var doc cacheDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return cacheDoc{}, fmt.Errorf("code: decode cached index: %w", err)
	}
	if doc.Commit != commit {
		return cacheDoc{}, ports.ErrNotFound
	}
	return doc, nil
}
