// Package projects holds the HTTP handlers of the project, member, tenant and
// audit routes of qa-api. A handler decodes, calls one method of
// pkg/lib/projects and writes the result; authentication, project membership
// and the role of the route are decided by the middleware chain before it runs
// (pkg/lib/auth), and the tenant always comes from the token.
//
//	POST   /v1/projects                           create (Idempotency-Key honoured)
//	GET    /v1/projects                           list the projects the caller may see
//	GET    /v1/projects/{projectId}               read one
//	PUT    /v1/projects/{projectId}               change name or settings
//	POST   /v1/projects/{projectId}/archive       archive (idempotent)
//	GET    /v1/projects/{projectId}/members       list members
//	POST   /v1/projects/{projectId}/members       add a member
//	DELETE /v1/projects/{projectId}/members/{subject}  remove a member
//	GET    /v1/tenants, POST /v1/tenants          platform_admin only
//	GET    /v1/audit                              audit log, project scoped or tenant wide
package projects

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

// Route patterns, exactly as registered and as listed in pkg/lib/auth/routes.go.
const (
	PathProjects = "/v1/projects"
	PathProject  = "/v1/projects/{projectId}"
	PathArchive  = "/v1/projects/{projectId}/archive"
	PathMembers  = "/v1/projects/{projectId}/members"
	PathMember   = "/v1/projects/{projectId}/members/{subject}"
	PathTenants  = "/v1/tenants"
	PathAudit    = "/v1/audit"

	maxBodyBytes = 256 << 10
	maxKeyLen    = 255
)

// Config is what Mount needs.
type Config struct {
	// Service is the logic behind the routes.
	Service *lib.Service
}

// Mount registers the routes on r, which must sit inside the auth middleware
// group so the claims and the verified project are on the request context.
func Mount(r chi.Router, cfg Config) {
	h := &handlers{svc: cfg.Service}
	r.Post(PathProjects, httpx.Handle(h.create))
	r.Get(PathProjects, httpx.Handle(h.list))
	r.Get(PathProject, httpx.Handle(h.get))
	r.Put(PathProject, httpx.Handle(h.update))
	r.Post(PathArchive, httpx.Handle(h.archive))
	r.Get(PathMembers, httpx.Handle(h.members))
	r.Post(PathMembers, httpx.Handle(h.addMember))
	r.Delete(PathMember, httpx.Handle(h.removeMember))
	r.Get(PathTenants, httpx.Handle(h.tenants))
	r.Post(PathTenants, httpx.Handle(h.createTenant))
	r.Get(PathAudit, httpx.Handle(h.audit))
}

type handlers struct {
	svc *lib.Service
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) error {
	var in lib.CreateInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	in.IdempotencyKey = r.Header.Get(auth.HeaderIdempotencyKey)
	if len(in.IdempotencyKey) > maxKeyLen {
		return httpx.BadRequest("Idempotency-Key is too long")
	}
	p, replayed, err := h.svc.Create(r.Context(), in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", PathProjects+"/"+p.ID)
	if replayed {
		w.Header().Set(auth.HeaderIdempotentReplayed, "true")
	}
	return httpx.WriteJSON(w, http.StatusCreated, p)
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, next, err := h.svc.List(r.Context(), cursor, limit)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) error {
	p, err := h.svc.Get(r.Context(), chi.URLParam(r, "projectId"))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) error {
	var in lib.UpdateInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	p, err := h.svc.Update(r.Context(), chi.URLParam(r, "projectId"), in)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *handlers) archive(w http.ResponseWriter, r *http.Request) error {
	p, err := h.svc.Archive(r.Context(), chi.URLParam(r, "projectId"))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *handlers) members(w http.ResponseWriter, r *http.Request) error {
	ms, err := h.svc.Members(r.Context(), chi.URLParam(r, "projectId"))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(ms, ""))
}

func (h *handlers) addMember(w http.ResponseWriter, r *http.Request) error {
	var in lib.MemberInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	m, err := h.svc.AddMember(r.Context(), chi.URLParam(r, "projectId"), in)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusCreated, m)
}

func (h *handlers) removeMember(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.RemoveMember(r.Context(), chi.URLParam(r, "projectId"), chi.URLParam(r, "subject")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) tenants(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, next, err := h.svc.Tenants(r.Context(), cursor, limit)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h *handlers) createTenant(w http.ResponseWriter, r *http.Request) error {
	var in lib.TenantInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	t, err := h.svc.CreateTenant(r.Context(), in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", PathTenants+"/"+t.ID)
	return httpx.WriteJSON(w, http.StatusCreated, t)
}

func (h *handlers) audit(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	from, err := parseTime(q.Get("from"), "from")
	if err != nil {
		return err
	}
	to, err := parseTime(q.Get("to"), "to")
	if err != nil {
		return err
	}
	projectID := strings.TrimSpace(q.Get("projectId"))
	if projectID == "" {
		projectID = auth.ProjectFrom(r.Context())
	}
	items, next, err := h.svc.Audit(r.Context(), lib.AuditQuery{
		Actor: q.Get("actor"), Action: q.Get("action"), From: from, To: to,
		ProjectID: projectID, Cursor: cursor, Limit: limit,
	})
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse[audit.Entry](items, next))
}

func parseTime(raw, name string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, httpx.BadRequest(name + " must be an RFC 3339 timestamp")
	}
	return t, nil
}
