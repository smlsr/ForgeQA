// Package library holds the /v1/library handlers of qa-api: list, detail,
// search by criterion text, approve and retire, and version history of the
// approved test library (pkg/lib/library).
//
// Every route acts inside the project the auth middleware verified
// (X-Forge-Project); an asset of another project answers 404 exactly like an
// asset that does not exist.
package library

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Route patterns, exactly as registered; pkg/lib/auth/routes.go holds a rule for each.
const (
	ListPath     = "/v1/library"
	DetailPath   = "/v1/library/{id}"
	SearchPath   = "/v1/library/search"
	ApprovePath  = "/v1/library/{id}/approve"
	VersionsPath = "/v1/library/{id}/versions"

	maxBodyBytes = 64 << 10
	// EventDecided is the log event written when a person changes an approval.
	EventDecided = "library_asset_decided"
)

// Reader is the read side of the library store the handlers need. Every
// lib.Store satisfies it.
type Reader interface {
	Get(ctx context.Context, assetID string) (lib.Record, error)
	List(ctx context.Context, projectID string) ([]lib.Record, error)
}

// Engine is the part of *lib.Library the handlers call.
type Engine interface {
	Search(ctx context.Context, projectID string, q lib.Query) ([]lib.Match, error)
	Approve(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error)
	Retire(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error)
	Reinstate(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error)
	Versions(ctx context.Context, assetID string) ([]lib.Version, error)
}

// Backend is what Mount needs: where assets are read and which engine decides.
type Backend struct {
	Store  Reader
	Engine Engine
}

// Mount registers the library routes on r, which must sit inside the auth
// middleware group. A Backend without a Store or an Engine mounts nothing.
func Mount(r chi.Router, b Backend) {
	if b.Store == nil || b.Engine == nil {
		return
	}
	h := handlers{b}
	r.Get(ListPath, httpx.Handle(h.list))
	r.Post(SearchPath, httpx.Handle(h.search))
	r.Get(DetailPath, httpx.Handle(h.detail))
	r.Post(ApprovePath, httpx.Handle(h.approve))
	r.Get(VersionsPath, httpx.Handle(h.versions))
}

type handlers struct{ b Backend }

// provenanceView is the provenance of an asset; it is always an object.
type provenanceView struct {
	RunID     string   `json:"runId,omitempty"`
	TicketRef string   `json:"ticketRef,omitempty"`
	StepsRev  int      `json:"stepsRev,omitempty"`
	ACIDs     []string `json:"acIds"`
}

// assetView is one library item.
type assetView struct {
	ID            string               `json:"id"`
	SkillKey      string               `json:"skillKey"`
	Kind          common.AssetKind     `json:"kind"`
	Path          string               `json:"path"`
	Name          string               `json:"name"`
	Approval      common.AssetApproval `json:"approval"`
	Reusable      bool                 `json:"reusable"`
	Stats         common.AssetStats    `json:"stats"`
	Provenance    provenanceView       `json:"provenance"`
	LatestVersion int                  `json:"latestVersion"`
}

// detailView is GET /v1/library/{id}: the item plus everything provenance needs.
type detailView struct {
	assetView
	Origin      common.AssetOrigin `json:"origin,omitempty"`
	Fingerprint string             `json:"fingerprint,omitempty"`
	ObjectKey   string             `json:"objectKey,omitempty"`
	Versions    []versionView      `json:"versions"`
}

type versionView struct {
	ID          string    `json:"id"`
	Version     int       `json:"version"`
	Fingerprint string    `json:"fingerprint"`
	Supersedes  string    `json:"supersedes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// searchItem is an item of POST /v1/library/search.
type searchItem struct {
	assetView
	Score     float64  `json:"score"`
	MatchedOn []string `json:"matchedOn"`
}

type searchResponse struct {
	Items []searchItem `json:"items"`
	// Method is embedding, or trigram when the embedder was unavailable.
	Method string `json:"method"`
}

func viewOf(rec lib.Record) assetView {
	a := rec.Asset
	v := assetView{
		ID: a.ID, SkillKey: a.SkillKey, Kind: a.Kind, Path: a.Path, Name: a.Name,
		Approval: a.Approval, Reusable: a.Reusable, LatestVersion: rec.Version,
		Provenance: provenanceView{ACIDs: []string{}},
	}
	if v.Kind == "" {
		v.Kind = common.AssetKindTest
	}
	if v.Approval == "" {
		v.Approval = common.AssetApprovalCandidate
	}
	if a.Stats != nil {
		v.Stats = *a.Stats
	}
	if p := a.Provenance; p != nil {
		v.Provenance = provenanceView{RunID: p.RunID, TicketRef: p.TicketRef, StepsRev: p.StepsRev, ACIDs: append([]string{}, p.ACIDs...)}
	}
	return v
}

func versionsOf(vs []lib.Version) []versionView {
	out := make([]versionView, 0, len(vs))
	for _, v := range vs {
		out = append(out, versionView{ID: v.ID, Version: v.Version, Fingerprint: v.Fingerprint, Supersedes: v.Supersedes, CreatedAt: v.CreatedAt})
	}
	return out
}

// projectOf returns the project the auth middleware verified.
func projectOf(r *http.Request) (string, error) {
	id := auth.ProjectFrom(r.Context())
	if id == "" {
		return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return id, nil
}

// load returns the record of the {id} path parameter when it belongs to the
// request's project; any other case is the same 404.
func (h handlers) load(r *http.Request) (lib.Record, error) {
	project, err := projectOf(r)
	if err != nil {
		return lib.Record{}, err
	}
	rec, err := h.b.Store.Get(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, ports.ErrNotFound) || (err == nil && rec.Asset.ProjectID != project) {
		return lib.Record{}, httpx.NotFound("library asset not found")
	}
	return rec, err
}

type listFilter struct {
	areas  []string
	skill  string
	ac     string
	status common.AssetApproval
	kind   common.AssetKind
}

func parseListFilter(r *http.Request) (listFilter, error) {
	q := r.URL.Query()
	f := listFilter{skill: q.Get("skill"), ac: q.Get("ac")}
	if a := strings.Trim(q.Get("area"), "/"); a != "" {
		f.areas = []string{a}
	}
	if s := q.Get("status"); s != "" {
		v, err := common.ParseAssetApproval(s)
		if err != nil {
			return f, httpx.BadRequest("status must be candidate, approved or retired")
		}
		f.status = v
	}
	if k := q.Get("kind"); k != "" {
		v, err := common.ParseAssetKind(k)
		if err != nil {
			return f, httpx.BadRequest("kind is not a declared asset kind")
		}
		f.kind = v
	}
	return f, nil
}

func (f listFilter) matches(rec lib.Record) bool {
	v := viewOf(rec)
	switch {
	case f.status != "" && v.Approval != f.status:
		return false
	case f.status == "" && v.Approval == common.AssetApprovalRetired:
		return false
	case f.skill != "" && v.SkillKey != f.skill:
		return false
	case f.kind != "" && v.Kind != f.kind:
		return false
	case len(f.areas) > 0 && !inAreas(v.Path, f.areas):
		return false
	case f.ac != "" && !slices.ContainsFunc(v.Provenance.ACIDs, func(id string) bool { return strings.EqualFold(id, f.ac) }):
		return false
	}
	return true
}

// inAreas is true when path starts with an area slug or holds it as a path segment.
func inAreas(path string, areas []string) bool {
	trimmed := strings.Trim(path, "/")
	padded := "/" + trimmed + "/"
	for _, a := range areas {
		if a != "" && (strings.HasPrefix(trimmed, a) || strings.Contains(padded, "/"+a+"/")) {
			return true
		}
	}
	return false
}

// order is the list order and the cursor key: path, then name.
func less(a, b lib.Record) bool {
	if a.Asset.Path != b.Asset.Path {
		return a.Asset.Path < b.Asset.Path
	}
	return a.Asset.Name < b.Asset.Name
}

const cursorSep = "\x00"

func encodeCursor(rec lib.Record) string {
	return base64.RawURLEncoding.EncodeToString([]byte(rec.Asset.Path + cursorSep + rec.Asset.Name))
}

func decodeCursor(c string) (path, name string, err error) {
	raw, decErr := base64.RawURLEncoding.DecodeString(c)
	p, n, ok := strings.Cut(string(raw), cursorSep)
	if decErr != nil || !ok {
		return "", "", httpx.BadRequest("cursor is not valid")
	}
	return p, n, nil
}

// list answers GET /v1/library.
func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	f, err := parseListFilter(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	recs, err := h.b.Store.List(r.Context(), project)
	if err != nil {
		return err
	}
	var kept []lib.Record
	for _, rec := range recs {
		if rec.Asset.ProjectID == project && f.matches(rec) {
			kept = append(kept, rec)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return less(kept[i], kept[j]) })

	if cursor != "" {
		path, name, err := decodeCursor(cursor)
		if err != nil {
			return err
		}
		after := lib.Record{Asset: common.TestAsset{Path: path, Name: name}}
		kept = kept[sort.Search(len(kept), func(i int) bool { return less(after, kept[i]) }):]
	}
	next := ""
	if len(kept) > limit {
		kept = kept[:limit]
		next = encodeCursor(kept[limit-1])
	}
	items := make([]assetView, 0, len(kept))
	for _, rec := range kept {
		items = append(items, viewOf(rec))
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

// detail answers GET /v1/library/{id}.
func (h handlers) detail(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.load(r)
	if err != nil {
		return err
	}
	vs, err := h.b.Engine.Versions(r.Context(), rec.Asset.ID)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, detailView{
		assetView: viewOf(rec), Origin: rec.Asset.Origin, Fingerprint: rec.Asset.Fingerprint,
		ObjectKey: rec.Asset.ObjectKey, Versions: versionsOf(vs),
	})
}

// versions answers GET /v1/library/{id}/versions, oldest first.
func (h handlers) versions(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.load(r)
	if err != nil {
		return err
	}
	vs, err := h.b.Engine.Versions(r.Context(), rec.Asset.ID)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": versionsOf(vs)})
}

type searchRequest struct {
	ACText   string   `json:"acText"`
	Areas    []string `json:"areas"`
	SkillKey string   `json:"skillKey"`
}

// search answers POST /v1/library/search.
func (h handlers) search(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	var body searchRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes); err != nil {
		return err
	}
	if strings.TrimSpace(body.ACText) == "" {
		return httpx.Unprocessable("acText is required")
	}
	areas := make([]string, 0, len(body.Areas))
	for _, a := range body.Areas {
		if a = strings.Trim(a, "/"); a != "" {
			areas = append(areas, a)
		}
	}
	matches, err := h.b.Engine.Search(r.Context(), project, lib.Query{ACText: body.ACText, Areas: areas, SkillKey: body.SkillKey})
	if err != nil {
		return err
	}
	versions := map[string]int{}
	if recs, err := h.b.Store.List(r.Context(), project); err == nil {
		for _, rec := range recs {
			versions[rec.Asset.ID] = rec.Version
		}
	}
	resp := searchResponse{Items: make([]searchItem, 0, len(matches)), Method: lib.MethodNone}
	for _, m := range matches {
		item := searchItem{assetView: viewOf(lib.Record{Asset: m.Asset, Version: versions[m.Asset.ID]}), Score: m.Score, MatchedOn: matchedOn(m, len(areas) > 0, body.SkillKey != "")}
		resp.Items = append(resp.Items, item)
		resp.Method = m.Method
	}
	return httpx.WriteJSON(w, http.StatusOK, resp)
}

// matchedOn names what of the request an item answers: the criterion text
// (the engine saw shared words or a positive similarity), the area and the
// skill filters, which every returned item satisfies.
func matchedOn(m lib.Match, byArea, bySkill bool) []string {
	out := []string{}
	if m.Score > 0 || len(m.MatchedOn) > 0 {
		out = append(out, "acText")
	}
	if byArea {
		out = append(out, "area")
	}
	if bySkill {
		out = append(out, "skill")
	}
	return out
}

type approveRequest struct {
	Approval common.AssetApproval `json:"approval"`
	Reason   string               `json:"reason"`
}

// approve answers POST /v1/library/{id}/approve.
func (h handlers) approve(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.load(r)
	if err != nil {
		return err
	}
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	var body approveRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes); err != nil {
		return err
	}
	if !body.Approval.Valid() {
		return httpx.BadRequest("approval must be approved, retired or candidate")
	}
	current := viewOf(rec).Approval
	if body.Approval == common.AssetApprovalCandidate && current == common.AssetApprovalApproved {
		return httpx.Conflict("an approved asset cannot return to candidate; retire it, then reinstate it")
	}
	if current != body.Approval {
		if err := h.decide(r.Context(), rec.Asset.ID, claims.Subject, body); err != nil {
			return mapEngineError(err)
		}
		logger := log.FromCtx(r.Context())
		logger.Info().Str("asset_id", rec.Asset.ID).Str("from", string(current)).Str("to", string(body.Approval)).Msg(EventDecided)
	}
	updated, err := h.b.Store.Get(r.Context(), rec.Asset.ID)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, viewOf(updated))
}

func (h handlers) decide(ctx context.Context, id, actor string, body approveRequest) error {
	var err error
	switch body.Approval {
	case common.AssetApprovalApproved:
		_, err = h.b.Engine.Approve(ctx, id, actor, body.Reason)
	case common.AssetApprovalRetired:
		_, err = h.b.Engine.Retire(ctx, id, actor, body.Reason)
	default:
		_, err = h.b.Engine.Reinstate(ctx, id, actor, body.Reason)
	}
	return err
}

// mapEngineError turns the engine's sentinel errors into HTTP errors; anything
// else stays an error and becomes a 500.
func mapEngineError(err error) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("library asset not found")
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(strings.TrimPrefix(err.Error(), ports.ErrInvalid.Error()+": "))
	case errors.Is(err, ports.ErrInvalidState):
		return httpx.Conflict(strings.TrimPrefix(err.Error(), ports.ErrInvalidState.Error()+": "))
	}
	return err
}
