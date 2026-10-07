// Package library holds the HTTP handlers of the approved test library:
//
//	GET  /v1/library                  list, filter, paginate
//	GET  /v1/library/{id}             one asset with its full provenance and versions
//	POST /v1/library/search           rank assets against an acceptance criterion
//	POST /v1/library/{id}/approve     approve, retire or reinstate with a reason
//	GET  /v1/library/{id}/versions    version history
//
// The handlers are a thin layer over pkg/lib/library (W-027). They never scan
// the inventory (that is /v1/inventory), never read a project from a body, and
// answer 404 for an asset of another project, so an id never confirms that an
// asset exists elsewhere.
package library

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	ListPath     = "/v1/library"
	SearchPath   = "/v1/library/search"
	AssetPath    = "/v1/library/{id}"
	ApprovePath  = "/v1/library/{id}/approve"
	VersionsPath = "/v1/library/{id}/versions"

	maxBodyBytes = 16 << 10
	maxSearchHit = 100
)

// Store is the read side of the library: the part of library.Store the
// handlers use.
type Store interface {
	Get(ctx context.Context, assetID string) (lib.Record, error)
	List(ctx context.Context, projectID string) ([]lib.Record, error)
	Versions(ctx context.Context, assetID string) ([]lib.Version, error)
}

// Engine is the part of *library.Library the handlers use.
type Engine interface {
	Search(ctx context.Context, projectID string, q lib.Query) ([]lib.Match, error)
	Approve(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error)
	Retire(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error)
	Reinstate(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error)
}

var _ Store = lib.Store(nil)

// Config is what Mount needs.
type Config struct {
	// Store reads assets and versions.
	Store Store
	// Engine ranks assets and applies approval decisions. It audits every
	// decision and publishes asset.approved.
	Engine Engine
}

// Ready reports whether both collaborators are set.
func (c Config) Ready() bool { return c.Store != nil && c.Engine != nil }

// Mount registers the library routes on r, which must sit inside the auth
// middleware group. A Config without a Store or an Engine mounts nothing.
func Mount(r chi.Router, cfg Config) {
	if !cfg.Ready() {
		return
	}
	h := handlers{cfg}
	r.Get(ListPath, httpx.Handle(h.list))
	r.Post(SearchPath, httpx.Handle(h.search))
	r.Get(AssetPath, httpx.Handle(h.get))
	r.Post(ApprovePath, httpx.Handle(h.approve))
	r.Get(VersionsPath, httpx.Handle(h.versions))
}

type handlers struct{ cfg Config }

func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	offset, err := decodeCursor(cursor)
	if err != nil {
		return err
	}
	query := lib.Query{SkillKey: q.Get("skill"), Limit: math.MaxInt32}
	if area := strings.TrimSpace(q.Get("area")); area != "" {
		query.Areas = []string{area}
	}
	if kind := q.Get("kind"); kind != "" {
		k, perr := common.ParseAssetKind(kind)
		if perr != nil {
			return httpx.BadRequest("kind is not a declared asset kind")
		}
		query.Kinds = []common.AssetKind{k}
	}
	if status := q.Get("status"); status != "" {
		s, perr := common.ParseAssetApproval(status)
		if perr != nil {
			return httpx.BadRequest("status must be candidate, approved or retired")
		}
		query.Status = s
	}

	matches, err := h.cfg.Engine.Search(r.Context(), project, query)
	if err != nil {
		return err
	}
	if ac := strings.TrimSpace(q.Get("ac")); ac != "" {
		matches = withAC(matches, ac)
	}
	versions, err := h.latestVersions(r.Context(), project)
	if err != nil {
		return err
	}

	page, next := window(matches, offset, limit)
	items := make([]Item, 0, len(page))
	for _, m := range page {
		items = append(items, itemOf(m.Asset, versions[m.Asset.ID]))
	}
	return write(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.asset(r)
	if err != nil {
		return err
	}
	vs, err := h.cfg.Store.Versions(r.Context(), rec.Asset.ID)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, detailOf(rec, vs))
}

func (h handlers) versions(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.asset(r)
	if err != nil {
		return err
	}
	vs, err := h.cfg.Store.Versions(r.Context(), rec.Asset.ID)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, httpx.PageResponse(versionItems(vs), ""))
}

// searchRequest is the body of POST /v1/library/search.
type searchRequest struct {
	ACText   string   `json:"acText"`
	Areas    []string `json:"areas"`
	SkillKey string   `json:"skillKey"`
	Limit    int      `json:"limit"`
}

func (h handlers) search(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	var body searchRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	body.ACText = strings.TrimSpace(body.ACText)
	if body.ACText == "" {
		return httpx.Unprocessable("acText is required")
	}
	if body.Limit < 0 || body.Limit > maxSearchHit {
		return httpx.Unprocessable("limit must be between 1 and 100")
	}
	areas := cleanAreas(body.Areas)
	matches, err := h.cfg.Engine.Search(r.Context(), project, lib.Query{
		ACText: body.ACText, Areas: areas, SkillKey: body.SkillKey, Limit: body.Limit,
	})
	if err != nil {
		return err
	}
	versions, err := h.latestVersions(r.Context(), project)
	if err != nil {
		return err
	}
	items := make([]SearchItem, 0, len(matches))
	for _, m := range matches {
		items = append(items, SearchItem{
			Item:      itemOf(m.Asset, versions[m.Asset.ID]),
			Score:     m.Score,
			MatchedOn: matchedOn(m, len(areas) > 0, body.SkillKey != ""),
			Method:    m.Method,
		})
	}
	return write(w, http.StatusOK, httpx.PageResponse(items, ""))
}

// approveRequest is the body of POST /v1/library/{id}/approve.
type approveRequest struct {
	Approval string `json:"approval"`
	Reason   string `json:"reason"`
}

func (h handlers) approve(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.asset(r)
	if err != nil {
		return err
	}
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok || claims.Subject == "" {
		return httpx.Unauthorized("authentication required")
	}
	var body approveRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	decision, perr := common.ParseAssetApproval(body.Approval)
	if perr != nil {
		return httpx.Unprocessable("approval must be approved, retired or candidate")
	}
	reason := strings.TrimSpace(body.Reason)

	id := rec.Asset.ID
	var asset common.TestAsset
	switch decision {
	case common.AssetApprovalApproved:
		asset, err = h.cfg.Engine.Approve(r.Context(), id, claims.Subject, reason)
	case common.AssetApprovalRetired:
		asset, err = h.cfg.Engine.Retire(r.Context(), id, claims.Subject, reason)
	default:
		asset, err = h.cfg.Engine.Reinstate(r.Context(), id, claims.Subject, reason)
	}
	if err != nil {
		if asset.ID == "" {
			return decisionError(err)
		}
		// The decision is stored and audited; only its bus event failed. The
		// caller sees the stored state, and the failure is logged for the operator.
		l := log.FromCtx(r.Context())
		l.Error().Err(err).Str("asset_id", id).Msg("library_asset_event_publish_failed")
	}
	return write(w, http.StatusOK, itemOf(asset, rec.Version))
}

// asset loads the asset named by the path and answers 404 when it does not
// exist or belongs to another project.
func (h handlers) asset(r *http.Request) (lib.Record, error) {
	project, err := projectOf(r)
	if err != nil {
		return lib.Record{}, err
	}
	rec, err := h.cfg.Store.Get(r.Context(), chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return lib.Record{}, errAssetNotFound()
	case err != nil:
		return lib.Record{}, err
	case rec.Asset.ProjectID != project:
		return lib.Record{}, errAssetNotFound()
	}
	return rec, nil
}

func (h handlers) latestVersions(ctx context.Context, project string) (map[string]int, error) {
	recs, err := h.cfg.Store.List(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(recs))
	for _, rec := range recs {
		out[rec.Asset.ID] = rec.Version
	}
	return out, nil
}

func projectOf(r *http.Request) (string, error) {
	project := auth.ProjectFrom(r.Context())
	if project == "" {
		return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return project, nil
}

func errAssetNotFound() error { return httpx.NotFound("asset not found") }

// decisionError maps what the engine returns for a refused decision.
func decisionError(err error) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return errAssetNotFound()
	case errors.Is(err, ports.ErrInvalidState):
		return httpx.Conflict(stateMessage(err))
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(invalidMessage(err))
	default:
		return err
	}
}

func stateMessage(err error) string { return trimSentinel(err, ports.ErrInvalidState) }

func invalidMessage(err error) string { return trimSentinel(err, ports.ErrInvalid) }

// trimSentinel returns the message of err without the sentinel prefix the
// engine wraps it in, so the body says "retire needs a reason" and not
// "ports: invalid argument: ...".
func trimSentinel(err, sentinel error) string {
	return strings.TrimPrefix(err.Error(), sentinel.Error()+": ")
}

func write(w http.ResponseWriter, status int, v any) error {
	_ = httpx.WriteJSON(w, status, v)
	return nil
}
