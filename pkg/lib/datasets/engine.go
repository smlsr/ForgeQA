package datasets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// GeneratorVersion names the generation algorithm. A change to any generator, the
// RNG or the locale tables bumps it, so a stored fingerprint never silently
// stops meaning "this seed gives these rows".
const GeneratorVersion = "1"

// ManifestFile is the object stored next to the data of every version.
const ManifestFile = "manifest.json"

// CanonicalFile is the object Load returns: the canonical JSON of the data.
const CanonicalFile = "data.json"

// FileInfo describes one stored file in a manifest.
type FileInfo struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest describes one stored version. It holds no timestamp, so the same
// inputs give the same manifest bytes; the creation time lives in qa_datasets.
type Manifest struct {
	Name        string         `json:"name"`
	Version     int            `json:"version"`
	SchemaHash  string         `json:"schemaHash"`
	Seed        int64          `json:"seed"`
	RowCounts   map[string]int `json:"rowCounts"`
	Fingerprint string         `json:"fingerprint"`
	Generator   string         `json:"generator"`
	Files       []FileInfo     `json:"files"`
}

// Dataset is one stored version: its catalog row, its manifest and the files of
// the requested format.
type Dataset struct {
	Record   Record
	Manifest Manifest
	Files    []File
}

// Engine generates, stores and loads the datasets of one project.
type Engine struct {
	project     string
	store       ports.ObjectStore
	catalog     Catalog
	prefix      string
	defaultRows int
	mu          sync.Mutex
}

// Config builds an Engine. ProjectID, Store and Catalog are required.
type Config struct {
	ProjectID string
	Store     ports.ObjectStore
	Catalog   Catalog
	// KeyPrefix goes before datasets/{name}/v{N}/ in every object key, for
	// example qa/{tenant}/{project}/. It is empty when the store is already
	// scoped to the project.
	KeyPrefix string
	// DefaultRows is the row count of a table that names none (qa.yaml
	// datasets.defaultRows); 0 means DefaultRows.
	DefaultRows int
}

// New returns an Engine.
func New(c Config) (*Engine, error) {
	if c.ProjectID == "" || c.Store == nil || c.Catalog == nil {
		return nil, fmt.Errorf("%w: datasets.New needs ProjectID, Store and Catalog", ports.ErrInvalid)
	}
	prefix := c.KeyPrefix
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return &Engine{project: c.ProjectID, store: c.Store, catalog: c.Catalog, prefix: prefix, defaultRows: c.DefaultRows}, nil
}

func (e *Engine) dir(name string, version int) string {
	return e.prefix + "datasets/" + name + "/v" + strconv.Itoa(version) + "/"
}

// Generate validates the schema, builds the rows from seed and stores them as
// the next version of the schema's name. The same schema and seed that was
// stored before returns that version again instead of a new one, so calling it
// twice is safe. format picks which files the result carries; all formats are
// stored either way.
func (e *Engine) Generate(ctx context.Context, schema Schema, seed int64, format Format) (Dataset, error) {
	if format == "" {
		format = FormatJSON
	}
	if _, err := ParseFormat(string(format)); err != nil {
		return Dataset{}, err
	}
	schema = schema.withDefaults(e.defaultRows)
	p, err := compile(schema)
	if err != nil {
		return Dataset{}, err
	}
	data, err := buildPlan(p, seed)
	if err != nil {
		return Dataset{}, err
	}
	files := data.Files()
	e.mu.Lock()
	defer e.mu.Unlock()

	hash := schema.Hash()
	for attempt := 0; attempt < 3; attempt++ {
		versions, err := e.catalog.List(ctx, e.project, schema.Name)
		if err != nil {
			return Dataset{}, err
		}
		next := 1
		for _, v := range versions {
			if v.Seed == seed && v.Schema.Hash() == hash && v.Generator == GeneratorVersion {
				return e.existing(ctx, v, format, data, files)
			}
			next = max(next, v.Version+1)
		}
		ds, err := e.storeVersion(ctx, schema, seed, hash, next, data, files)
		if errors.Is(err, ports.ErrConflict) {
			continue
		}
		if err != nil {
			return Dataset{}, err
		}
		ds.Files = FilesFor(files, format)
		return ds, nil
	}
	return Dataset{}, fmt.Errorf("%w: dataset %s: another writer keeps taking the next version", ports.ErrConflict, schema.Name)
}

// Regenerate stores the latest version's schema again with newSeed as the next
// version. Earlier versions stay loadable. An unknown name returns ErrNotFound.
func (e *Engine) Regenerate(ctx context.Context, name string, newSeed int64) (Dataset, error) {
	versions, err := e.catalog.List(ctx, e.project, name)
	if err != nil {
		return Dataset{}, err
	}
	if len(versions) == 0 {
		return Dataset{}, fmt.Errorf("%w: dataset %s", ports.ErrNotFound, name)
	}
	latest := versions[len(versions)-1]
	return e.Generate(ctx, latest.Schema, newSeed, FormatJSON)
}

func manifestFor(schema Schema, seed int64, hash string, version int, data *Data, files []File) Manifest {
	infos := make([]FileInfo, len(files))
	for i, f := range files {
		sum := sha256.Sum256(f.Content)
		infos[i] = FileInfo{Name: f.Name, Size: int64(len(f.Content)), SHA256: hex.EncodeToString(sum[:])}
	}
	return Manifest{
		Name: schema.Name, Version: version, SchemaHash: hash, Seed: seed, RowCounts: data.RowCounts(),
		Fingerprint: data.Fingerprint(), Generator: GeneratorVersion, Files: infos,
	}
}

func (e *Engine) storeVersion(ctx context.Context, schema Schema, seed int64, hash string, version int, data *Data, files []File) (Dataset, error) {
	dir := e.dir(schema.Name, version)
	m := manifestFor(schema, seed, hash, version, data, files)
	rec := Record{
		ID: ids.New(), ProjectID: e.project, Name: schema.Name, Version: version, Schema: schema, Seed: seed,
		RowCounts: m.RowCounts, ObjectKey: dir + CanonicalFile, Fingerprint: m.Fingerprint, Generator: GeneratorVersion,
	}
	// The catalog row claims the version (UNIQUE project, name, version) before any
	// object is written, so two writers can never overwrite each other's files.
	created, err := e.catalog.Create(ctx, rec)
	if err != nil {
		return Dataset{}, err
	}
	if err := e.put(ctx, dir, files, m); err != nil {
		_ = e.catalog.Delete(ctx, e.project, created.ID)
		return Dataset{}, err
	}
	return Dataset{Record: created, Manifest: m}, nil
}

func (e *Engine) put(ctx context.Context, dir string, files []File, m Manifest) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	all := append(append([]File(nil), files...), File{Name: ManifestFile, ContentType: "application/json", Content: raw})
	for _, f := range all {
		if _, err := e.store.Put(ctx, dir+f.Name, bytes.NewReader(f.Content), int64(len(f.Content)), f.ContentType); err != nil {
			return fmt.Errorf("datasets: store %s: %w", dir+f.Name, err)
		}
	}
	return nil
}

// existing returns a stored version again. When its objects are gone (a writer
// died between the row and the files) it writes them again: the rows are
// already in hand and the same inputs give the same bytes.
func (e *Engine) existing(ctx context.Context, rec Record, format Format, data *Data, files []File) (Dataset, error) {
	m, err := e.readManifest(ctx, rec)
	if errors.Is(err, ports.ErrNotFound) {
		m = manifestFor(rec.Schema, rec.Seed, rec.Schema.Hash(), rec.Version, data, files)
		if err := e.put(ctx, e.dir(rec.Name, rec.Version), files, m); err != nil {
			return Dataset{}, err
		}
	} else if err != nil {
		return Dataset{}, err
	}
	out := Dataset{Record: rec, Manifest: m}
	for _, f := range FilesFor(files, format) {
		rc, _, err := e.store.Get(ctx, e.dir(rec.Name, rec.Version)+f.Name)
		if err != nil {
			return Dataset{}, err
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return Dataset{}, err
		}
		out.Files = append(out.Files, File{Name: f.Name, ContentType: f.ContentType, Content: b})
	}
	return out, nil
}

func (e *Engine) readManifest(ctx context.Context, rec Record) (Manifest, error) {
	rc, _, err := e.store.Get(ctx, e.dir(rec.Name, rec.Version)+ManifestFile)
	if err != nil {
		return Manifest{}, err
	}
	defer rc.Close()
	var m Manifest
	if err := json.NewDecoder(rc).Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("datasets: manifest of %s v%d: %w", rec.Name, rec.Version, err)
	}
	return m, nil
}

// Record returns the catalog row of a dataset id. An unknown id returns ErrNotFound.
func (e *Engine) Record(ctx context.Context, id string) (Record, error) {
	return e.catalog.Get(ctx, e.project, id)
}

// Manifest returns the manifest stored with a dataset id.
func (e *Engine) Manifest(ctx context.Context, id string) (Manifest, error) {
	rec, err := e.catalog.Get(ctx, e.project, id)
	if err != nil {
		return Manifest{}, err
	}
	return e.readManifest(ctx, rec)
}

// Load opens the canonical JSON (data.json) of a stored dataset. An unknown id
// returns ErrNotFound. The caller closes the reader.
func (e *Engine) Load(ctx context.Context, id string) (io.ReadCloser, error) {
	return e.Open(ctx, id, CanonicalFile)
}

// Open opens one stored file of a dataset by name, for example data.sql or
// orders.csv. An unknown id or file returns ErrNotFound.
func (e *Engine) Open(ctx context.Context, id, file string) (io.ReadCloser, error) {
	rec, err := e.catalog.Get(ctx, e.project, id)
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(file, "/\\") || file == "" || file == "." || file == ".." {
		return nil, fmt.Errorf("%w: file name %q", ports.ErrInvalid, file)
	}
	rc, _, err := e.store.Get(ctx, e.dir(rec.Name, rec.Version)+file)
	return rc, err
}

// Versions lists the stored versions of a dataset name, oldest first.
func (e *Engine) Versions(ctx context.Context, name string) ([]Record, error) {
	return e.catalog.List(ctx, e.project, name)
}
