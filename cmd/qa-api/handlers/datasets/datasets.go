// Package datasets holds the /v1/datasets and /v1/verifiers routes of qa-api.
//
// Datasets: POST /v1/datasets generates a versioned synthetic dataset from a
// schema and a seed through pkg/lib/datasets (W-028) and stores it under the
// evidence key qa/{tenant}/{project}/datasets/{name}/v{N}/; the same schema and
// seed return the version already stored. GET lists and reads, GET
// /v1/datasets/{id}/download redirects (302) to a signed object URL, and POST
// /v1/datasets/{id}/regenerate stores the next version under a new seed.
//
// Verifiers: POST /v1/verifiers reads tests/tools/<name>/verifier.json through
// the project's repository connector, validates it against
// schemas/verifier-manifest.json, and registers it unapproved with the
// fingerprint of its folder (pkg/lib/verifiers, W-031). POST
// /v1/verifiers/{id}/approve approves exactly that fingerprint and writes an
// audit row; DELETE refuses a verifier that run cases reference.
//
// Every route runs behind the auth middleware group: the project comes from
// auth.ProjectFrom and the tenant from the caller's claims, never from a body.
package datasets

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	libds "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	// DefaultMaxRows is datasets.maxRows when nothing overrides it: the most rows
	// one table of a dataset may ask for.
	DefaultMaxRows = 100_000
	// DefaultDownloadTTL is how long a download redirect stays valid.
	DefaultDownloadTTL = 15 * time.Minute

	maxBodyBytes = 1 << 20
)

// Config is what Mount needs. Catalog, ObjectStore, Verifiers and Usage are
// required; the rest have defaults.
type Config struct {
	// ObjectStore holds the dataset files.
	ObjectStore ports.ObjectStore
	// Catalog is the qa_datasets store of the dataset engine plus the listing
	// GET /v1/datasets needs.
	Catalog Catalog
	// Verifiers is the qa_custom_verifiers store.
	Verifiers VerifierStore
	// Usage says whether run cases reference a verifier.
	Usage VerifierUsage
	// Repo returns the repository connector of a project and the ref the
	// verifier manifests are read at. Nil means no project has a repository.
	Repo func(ctx context.Context, projectID string) (scm ports.Scm, ref string, err error)
	// Auditor records approvals and deletions. Nil records nothing.
	Auditor auth.Auditor
	// MaxRows returns datasets.maxRows of a project. Nil, or a result of zero or
	// less, means DefaultMaxRows.
	MaxRows func(ctx context.Context, projectID string) int
	// DefaultRows is datasets.defaultRows: the row count of a table that names
	// none. Zero means the engine default (200).
	DefaultRows int
	// DownloadTTL is the lifetime of a download redirect; zero means DefaultDownloadTTL.
	DownloadTTL time.Duration
}

type handlers struct {
	cfg Config

	mu      sync.Mutex
	engines map[string]*libds.Engine
}

// Mount registers the dataset and verifier routes on r, which must already sit
// inside the auth middleware group, and returns an error when Config misses a
// required part. The roles of each route are lines of auth.Routes.
func Mount(r chi.Router, cfg Config) error {
	switch {
	case cfg.ObjectStore == nil:
		return fmt.Errorf("datasets: Config needs an ObjectStore")
	case cfg.Catalog == nil:
		return fmt.Errorf("datasets: Config needs a Catalog")
	case cfg.Verifiers == nil:
		return fmt.Errorf("datasets: Config needs a Verifiers store")
	case cfg.Usage == nil:
		return fmt.Errorf("datasets: Config needs a Usage check")
	}
	if cfg.DownloadTTL <= 0 {
		cfg.DownloadTTL = DefaultDownloadTTL
	}
	h := &handlers{cfg: cfg, engines: map[string]*libds.Engine{}}

	r.Get("/v1/datasets", h.listDatasets)
	r.Post("/v1/datasets", h.createDataset)
	r.Get("/v1/datasets/{id}", h.getDataset)
	r.Get("/v1/datasets/{id}/download", h.downloadDataset)
	r.Post("/v1/datasets/{id}/regenerate", h.regenerateDataset)

	r.Get("/v1/verifiers", h.listVerifiers)
	r.Post("/v1/verifiers", h.registerVerifier)
	r.Post("/v1/verifiers/{id}/approve", h.approveVerifier)
	r.Delete("/v1/verifiers/{id}", h.deleteVerifier)
	return nil
}
