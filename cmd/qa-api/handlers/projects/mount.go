package projects

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

// Route patterns. The path parameter is named projectId because auth.Project
// reads it by that name.
const (
	PathProjects = "/v1/projects"
	PathProject  = "/v1/projects/{projectId}"
	PathArchive  = "/v1/projects/{projectId}/archive"
	PathMembers  = "/v1/projects/{projectId}/members"
	PathMember   = "/v1/projects/{projectId}/members/{subject}"
	PathTenants  = "/v1/tenants"
	PathAudit    = "/v1/audit"

	maxBodyBytes = 256 << 10
)

// Config is what Mount needs.
type Config struct {
	// DB is the database every handler works through. Without it Mount
	// registers nothing, so a process without a database answers 404.
	DB *db.DB
	// Options adjust the projects service, for example projects.WithBasePack.
	Options []projects.Option
	// Idempotency stores the first response of POST /v1/projects by tenant and
	// Idempotency-Key. Nil keeps them in memory of this process.
	Idempotency auth.IdempotencyStore
}

type handlers struct {
	db  *db.DB
	svc *projects.Service
}

// Mount registers the routes of this package on r, which must sit inside the
// auth middleware group. Each route needs its rule in pkg/lib/auth/routes.go.
func Mount(r chi.Router, cfg Config) {
	if cfg.DB == nil {
		return
	}
	if cfg.Idempotency == nil {
		cfg.Idempotency = &auth.MemoryIdempotencyStore{}
	}
	h := &handlers{db: cfg.DB, svc: projects.New(cfg.DB, cfg.Options...)}

	r.With(tenantIdempotency(cfg.Idempotency)).Post(PathProjects, httpx.Handle(h.create))
	r.Get(PathProjects, httpx.Handle(h.list))
	r.Get(PathProject, httpx.Handle(h.get))
	r.Put(PathProject, httpx.Handle(h.update))
	r.Post(PathArchive, httpx.Handle(h.archive))
	r.Get(PathMembers, httpx.Handle(h.listMembers))
	r.Post(PathMembers, httpx.Handle(h.addMember))
	r.Delete(PathMember, httpx.Handle(h.removeMember))
	r.Get(PathTenants, httpx.Handle(h.listTenants))
	r.Post(PathTenants, httpx.Handle(h.createTenant))
	r.Get(PathAudit, httpx.Handle(h.audit))
}

func claimsOf(r *http.Request) (common.Claims, error) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		return claims, httpx.Unauthorized("authentication required")
	}
	return claims, nil
}
