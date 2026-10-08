// Package datasets holds the HTTP routes of synthetic datasets and project
// verifier tools in qa-api (A-022).
//
// Datasets: GET and POST /v1/datasets, GET /v1/datasets/{id}, GET
// /v1/datasets/{id}/download and POST /v1/datasets/{id}/regenerate sit over
// pkg/lib/datasets. A version is stored under the evidence key prefix
// qa/{tenant}/{project}/datasets/{name}/v{N}/.
//
// Verifiers: GET and POST /v1/verifiers, POST /v1/verifiers/{id}/approve and
// DELETE /v1/verifiers/{id} register tests/tools/<name>/verifier.json read from
// the repository through the SCM port, keep the manifest and the folder
// fingerprint, and record the approval in the audit log.
//
// Tenant comes from the token claims and project from the auth middleware, never
// from a body. Roles are the lines of these routes in auth.Routes.
package datasets

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Route paths, exactly as registered; auth.Routes carries the same strings.
const (
	DatasetsPath          = "/v1/datasets"
	DatasetPath           = "/v1/datasets/{id}"
	DatasetDownloadPath   = "/v1/datasets/{id}/download"
	DatasetRegeneratePath = "/v1/datasets/{id}/regenerate"
	VerifiersPath         = "/v1/verifiers"
	VerifierApprovePath   = "/v1/verifiers/{id}/approve"
	VerifierPath          = "/v1/verifiers/{id}"
)

// Defaults of Deps.
const (
	// DefaultMaxRows is the datasets.maxRows default: the most rows one table of
	// a POST may ask for.
	DefaultMaxRows = 100000
	// DefaultRef is the repository ref verifiers are read from when the request
	// names none.
	DefaultRef = "main"
	// DefaultDownloadTTL is how long a download link lives.
	DefaultDownloadTTL = 15 * time.Minute

	maxBodyBytes = 1 << 20
)

// Error codes of this area, in the {"code","message"} body.
const (
	// CodeInvalidSchema is a 422 for a schema the engine refuses; the message
	// names every field.
	CodeInvalidSchema = "invalid_schema"
	// CodeTooManyRows is a 422 for a table above datasets.maxRows.
	CodeTooManyRows = "too_many_rows"
	// CodeInvalidPath is a 422 for a verifier path that is not tests/tools/<name>/verifier.json.
	CodeInvalidPath = "invalid_path"
	// CodeInvalidManifest is a 422 for a manifest that fails its schema.
	CodeInvalidManifest = "invalid_manifest"
	// CodeManifestNotFound is a 422 for a path with no manifest in the repository.
	CodeManifestNotFound = "manifest_not_found"
)

// Deps is what Mount needs. A route group whose dependencies are nil is not
// mounted, so a process that has no object store or repository connector
// answers 404 for it.
type Deps struct {
	// Claims reads the caller's claims; nil means auth.ClaimsFrom.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project reads the project the auth middleware verified; nil means auth.ProjectFrom.
	Project func(ctx context.Context) string

	// Catalog stores the qa_datasets rows. Datasets routes need Catalog and Store.
	Catalog Catalog
	// Store is the object store the dataset files go to.
	Store ports.ObjectStore
	// Config supplies datasets.defaultRows; nil keeps the engine default.
	Config ports.ConfigReader
	// MaxRows is datasets.maxRows; 0 means DefaultMaxRows.
	MaxRows int
	// DownloadTTL is the life of a download link; 0 means DefaultDownloadTTL.
	DownloadTTL time.Duration

	// Verifiers stores the qa_custom_verifiers rows. Verifier routes need
	// Verifiers and Scm.
	Verifiers VerifierStore
	// Scm reads the verifier folder from the repository.
	Scm ports.Scm
	// Cases tells whether run cases reference a verifier; nil means none do.
	Cases CaseRefs
	// Audit records approvals and deletes; nil records nothing.
	Audit auth.Auditor
	// Ref is the repository ref verifiers are read from; empty means DefaultRef.
	Ref string
}

type api struct {
	Deps
	mu      sync.Mutex
	engines map[string]*datasets.Engine
}

// Mount registers the routes on r, which must already sit inside the auth
// middleware group so claims and project are on the context.
func Mount(r chi.Router, d Deps) {
	if d.Claims == nil {
		d.Claims = auth.ClaimsFrom
	}
	if d.Project == nil {
		d.Project = auth.ProjectFrom
	}
	if d.MaxRows <= 0 {
		d.MaxRows = DefaultMaxRows
	}
	if d.DownloadTTL <= 0 {
		d.DownloadTTL = DefaultDownloadTTL
	}
	if d.Ref == "" {
		d.Ref = DefaultRef
	}
	a := &api{Deps: d, engines: map[string]*datasets.Engine{}}
	if d.Catalog != nil && d.Store != nil {
		r.Get(DatasetsPath, httpx.Handle(a.listDatasets))
		r.Post(DatasetsPath, httpx.Handle(a.createDataset))
		r.Get(DatasetPath, httpx.Handle(a.getDataset))
		r.Get(DatasetDownloadPath, httpx.Handle(a.downloadDataset))
		r.Post(DatasetRegeneratePath, httpx.Handle(a.regenerateDataset))
	}
	if d.Verifiers != nil && d.Scm != nil {
		r.Get(VerifiersPath, httpx.Handle(a.listVerifiers))
		r.Post(VerifiersPath, httpx.Handle(a.registerVerifier))
		r.Post(VerifierApprovePath, httpx.Handle(a.approveVerifier))
		r.Delete(VerifierPath, httpx.Handle(a.deleteVerifier))
	}
}

// caller returns the claims and project of the request, or the 401 and 400 the
// middleware would have answered.
func (a *api) caller(r *http.Request) (common.Claims, string, error) {
	claims, ok := a.Claims(r.Context())
	if !ok {
		return claims, "", httpx.Unauthorized("authentication required")
	}
	project := a.Project(r.Context())
	if project == "" {
		return claims, "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return claims, project, nil
}

func (a *api) engine(ctx context.Context, claims common.Claims, project string) (*datasets.Engine, error) {
	key := claims.TenantID + "/" + project
	a.mu.Lock()
	defer a.mu.Unlock()
	if e, ok := a.engines[key]; ok {
		return e, nil
	}
	e, err := datasets.New(datasets.Config{
		ProjectID: project, Store: a.Store, Catalog: a.Catalog,
		KeyPrefix: "qa/" + claims.TenantID + "/" + project + "/",
	})
	if err != nil {
		return nil, err
	}
	a.engines[key] = e
	return e, nil
}

// mapError turns an error of the engine, the catalog or a port into an API error.
func mapError(err error) error {
	var he *httpx.Error
	var ve *datasets.ValidationError
	switch {
	case errors.As(err, &he):
		return err
	case errors.As(err, &ve):
		return invalidSchema(ve)
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("not found")
	case errors.Is(err, ports.ErrConflict), errors.Is(err, ports.ErrInvalidState):
		return httpx.Conflict(err.Error())
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(err.Error())
	}
	return err
}

func invalidSchema(ve *datasets.ValidationError) error {
	parts := make([]string, len(ve.Issues))
	for i, is := range ve.Issues {
		if is.Path != "" {
			parts[i] = is.Path + ": " + is.Message + " (" + is.Code + ")"
		} else {
			parts[i] = is.Message + " (" + is.Code + ")"
		}
	}
	return unprocessable(CodeInvalidSchema, strings.Join(parts, "; "))
}

// readOptionalJSON decodes the body into v when it has one; an absent body
// leaves v as it is.
func readOptionalJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return httpx.BadRequest("request body could not be read")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return httpx.DecodeJSON(r, v, maxBodyBytes)
}

// unprocessable is a 422 with a code specific to this area.
func unprocessable(code, msg string) *httpx.Error {
	return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: code, Message: msg}
}
