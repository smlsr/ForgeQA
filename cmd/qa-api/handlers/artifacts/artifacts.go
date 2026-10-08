// Package artifacts holds the HTTP handlers of the evidence index:
//
//	GET /v1/artifacts/{id}        302 to a signed URL, or the bytes themselves on the fs store
//	GET /v1/runs/{id}/artifacts   the artifacts of one run
//	GET /v1/objects/{token}       fs store only: the bytes behind a signed URL (no bearer token)
//
// The first two sit inside the auth group. An artifact or run of a project the
// caller may not use is a 404 that names nothing, so an id never confirms that
// evidence exists elsewhere, and no signed URL is generated for it. The third
// is public: its token is the credential, and MountPublic mounts it outside the
// bearer group.
package artifacts

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/evidence"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	ArtifactPath     = "/v1/artifacts/{id}"
	RunArtifactsPath = "/v1/runs/{id}/artifacts"
	ObjectPath       = "/v1/objects/{token}"
)

// Index is the read side of evidence.Index the handlers use.
type Index interface {
	Get(ctx context.Context, id string) (evidence.Artifact, error)
	RunProject(ctx context.Context, runID string) (string, error)
	ByRun(ctx context.Context, runID, kind string) ([]evidence.Artifact, error)
}

var _ Index = evidence.Index(nil)

// Config is what Mount needs.
type Config struct {
	// Index finds artifacts and runs.
	Index Index
	// Store holds the bytes and signs download URLs.
	Store ports.ObjectStore
	// Directory answers whether the caller may use a project.
	Directory auth.Directory
}

// Ready reports whether every collaborator is set.
func (c Config) Ready() bool { return c.Index != nil && c.Store != nil && c.Directory != nil }

// Mount registers the artifact routes on r, which must sit inside the auth
// middleware group. A Config that is not Ready mounts nothing.
func Mount(r chi.Router, cfg Config) {
	if !cfg.Ready() {
		return
	}
	h := handlers{cfg}
	r.Get(ArtifactPath, httpx.Handle(h.get))
	r.Get(RunArtifactsPath, httpx.Handle(h.list))
}

// MountPublic registers GET /v1/objects/{token} on r, outside the bearer
// group, when the store serves its own signed URLs (the fs store).
func MountPublic(r chi.Router, cfg Config) {
	signed, ok := cfg.Store.(objstore.Signed)
	if !ok {
		return
	}
	r.Get(ObjectPath, httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		rc, info, err := signed.OpenSigned(r.Context(), chi.URLParam(r, "token"))
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return errNotFound()
			}
			return err
		}
		return stream(w, r, rc, info, time.Time{})
	}))
}

type handlers struct{ cfg Config }

// Item is one artifact in a response.
type Item struct {
	ID          string    `json:"id"`
	RunID       string    `json:"runId"`
	Kind        string    `json:"kind"`
	Key         string    `json:"key"`
	SHA256      string    `json:"sha256,omitempty"`
	Bytes       int64     `json:"bytes"`
	ContentType string    `json:"contentType"`
	CreatedAt   time.Time `json:"createdAt"`
}

func itemOf(a evidence.Artifact) Item {
	return Item{
		ID: a.ID, RunID: a.RunID, Kind: a.Kind, Key: a.Key, SHA256: a.SHA256, Bytes: a.Bytes,
		ContentType: objstore.ContentType(path.Base(a.Key)), CreatedAt: a.CreatedAt.UTC(),
	}
}

func errNotFound() error { return httpx.NotFound("not found") }

// allowed reports whether the caller may read evidence of projectID. It is the
// decision auth.Project makes for a project route (same tenant, then role,
// token project or membership), plus: a project named in X-Forge-Project must
// be this one. Anything short of yes is reported as not found by the caller.
func (h handlers) allowed(ctx context.Context, projectID string) (bool, error) {
	claims, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return false, httpx.Unauthorized("authentication required")
	}
	if named := auth.ProjectFrom(ctx); named != "" && named != projectID {
		return false, nil
	}
	info, found, err := h.cfg.Directory.LookupProject(ctx, projectID)
	if err != nil {
		return false, err
	}
	if !found || info.TenantID != claims.TenantID ||
		(claims.SubTenantID != "" && info.SubtenantID != "" && info.SubtenantID != claims.SubTenantID) {
		return false, nil
	}
	if claims.HasRole(common.RoleTenantAdmin) || claims.HasRole(common.RolePlatformAdmin) || slices.Contains(claims.ProjectIDs, projectID) {
		return true, nil
	}
	return h.cfg.Directory.IsMember(ctx, claims, projectID)
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a, err := h.cfg.Index.Get(ctx, chi.URLParam(r, "id"))
	if errors.Is(err, ports.ErrNotFound) {
		return errNotFound()
	}
	if err != nil {
		return err
	}
	ok, err := h.allowed(ctx, a.ProjectID)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound()
	}

	if objstore.Streams(h.cfg.Store) {
		rc, info, err := h.cfg.Store.Get(ctx, a.Key)
		if errors.Is(err, ports.ErrNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		return stream(w, r, rc, info, a.CreatedAt)
	}
	url, err := h.cfg.Store.SignedURL(ctx, a.Key, objstore.SignedURLTTL)
	if errors.Is(err, ports.ErrNotFound) {
		return errNotFound()
	}
	if err != nil {
		return err
	}
	l := log.FromCtx(ctx)
	l.Info().Str("artifact_id", a.ID).Str("kind", a.Kind).Msg("artifact_url_signed")
	w.Header().Set("Cache-Control", "private, no-store")
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	runID := chi.URLParam(r, "id")
	project, err := h.cfg.Index.RunProject(ctx, runID)
	if errors.Is(err, ports.ErrNotFound) {
		return errNotFound()
	}
	if err != nil {
		return err
	}
	ok, err := h.allowed(ctx, project)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound()
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	all, err := h.cfg.Index.ByRun(ctx, runID, strings.TrimSpace(r.URL.Query().Get("kind")))
	if err != nil {
		return err
	}
	items := make([]Item, 0, min(limit, len(all)))
	next := ""
	for _, a := range all {
		if a.ID <= cursor {
			continue
		}
		if len(items) == limit {
			next = items[len(items)-1].ID
			break
		}
		items = append(items, itemOf(a))
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

// stream answers with the object itself. The type comes from the store, never
// from the file, the body is a download and may not be sniffed or framed, and a
// seekable body honours Range.
func stream(w http.ResponseWriter, r *http.Request, rc io.ReadCloser, info objstore.Object, modified time.Time) error {
	defer func() { _ = rc.Close() }()
	h := w.Header()
	ct := info.ContentType
	if ct == "" {
		ct = objstore.ContentType(info.Key)
	}
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", `attachment; filename="`+safeName(path.Base(info.Key))+`"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cache-Control", "private, no-store")
	if rs, ok := rc.(io.ReadSeeker); ok {
		http.ServeContent(w, r, info.Key, modified, rs)
		return nil
	}
	if info.Size >= 0 {
		h.Set("Content-Length", strconv.FormatInt(info.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, rc)
	}
	return nil
}

func safeName(name string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, name)
}
