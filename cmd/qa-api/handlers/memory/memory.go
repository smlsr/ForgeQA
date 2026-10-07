// Package memory holds the project memory and scout routes of qa-api.
//
// Memory: entries (list, add, edit, retire), confirm or reject a proposal, the
// rendered MEMORY.md, import of a MEMORY.md as proposals, and repository sync.
// Scout: start a repository scan on the worker, read the history and one run
// with its proposals compared to the project, and apply the proposals a person
// accepted. The handlers hold no business rules of their own beyond who may
// write which section; entry life cycle, rendering and import are
// pkg/lib/memory, and the scan itself is pkg/lib/scout on the worker.
package memory

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	libmemory "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// CodeSectionRestricted is the error code of a qa caller writing to a section
// outside memory.qaEditableSections.
const CodeSectionRestricted = "section_restricted"

// DefaultQAEditableSections is memory.qaEditableSections when the project sets none.
var DefaultQAEditableSections = []common.MemorySection{
	common.MemorySectionBuildRun,
	common.MemorySectionTestCommands,
	common.MemorySectionKnownFlakes,
}

// Engine is what the handlers use of the memory engine. *libmemory.Engine
// implements it.
type Engine interface {
	Add(ctx context.Context, projectID string, section common.MemorySection, body, actor string) (common.MemoryEntry, error)
	Propose(ctx context.Context, entry common.MemoryEntry) (common.MemoryEntry, error)
	Confirm(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	Reject(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	Retire(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	Render(ctx context.Context, projectID string) (string, error)
	Import(ctx context.Context, projectID, markdown, file string) (libmemory.ImportResult, error)
	SyncFromRepo(ctx context.Context, projectID, ref string) (libmemory.ImportResult, error)
	PushToRepo(ctx context.Context, projectID, baseRef string) (common.PullRequest, error)
	Invalidate(projectID string)
}

var _ Engine = (*libmemory.Engine)(nil)

// Applier creates the non-memory objects a scout proposal stands for: an area,
// an environment, a test command, a connector or a skill. Memory proposals
// never reach it; they become proposed memory entries. The implementation must
// be idempotent: applying a proposal that already exists changes nothing.
type Applier interface {
	Apply(ctx context.Context, projectID, actor string, p Proposal) error
}

// Config wires the routes. Nil Memory and Store leave the matching routes off,
// so a process that has no engine answers 404 for them.
type Config struct {
	// Memory is the memory engine and Entries its store. Both are needed for
	// the memory routes.
	Memory  Engine
	Entries libmemory.Store
	// Scout is the store of qa_scout_runs; Bus carries com.forgeqa.scout.requested.
	// Both are needed for the scout routes.
	Scout ScoutStore
	Bus   bus.Publisher
	// Applier creates area, environment and other non-memory objects.
	// Without it those proposals are skipped with reason not_supported.
	Applier Applier
	// Auditor records the non-memory objects an apply created. Nil records nothing.
	Auditor auth.Auditor
	// QAEditableSections returns memory.qaEditableSections of the project. Nil
	// or an empty answer means DefaultQAEditableSections.
	QAEditableSections func(ctx context.Context, projectID string) []common.MemorySection
	// SCM returns the source-control kind of the project, for the pending
	// scout row. Nil means local_fs.
	SCM func(ctx context.Context, projectID string) common.ScmKind
	// Claims reads the caller's claims; default auth.ClaimsFrom.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project reads the project the middleware verified; default auth.ProjectFrom.
	Project func(ctx context.Context) string
	// Clock stamps edits and scout rows; nil means the wall clock.
	Clock clock.Clock
	// NewID makes scout run ids; nil means ULIDs.
	NewID func() string
}

type handler struct {
	Config
	applyMu sync.Mutex
}

// Mount registers the memory routes and the scout routes on r. r must already
// sit inside the auth middleware group, and every route needs its line in
// auth.Routes.
func Mount(r chi.Router, cfg Config) {
	if cfg.Claims == nil {
		cfg.Claims = auth.ClaimsFrom
	}
	if cfg.Project == nil {
		cfg.Project = auth.ProjectFrom
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.NewID == nil {
		cfg.NewID = ids.New
	}
	h := &handler{Config: cfg}
	if cfg.Memory != nil && cfg.Entries != nil {
		r.Get("/v1/memory/entries", httpx.Handle(h.listEntries))
		r.Post("/v1/memory/entries", httpx.Handle(h.createEntry))
		r.Put("/v1/memory/entries/{id}", httpx.Handle(h.updateEntry))
		r.Delete("/v1/memory/entries/{id}", httpx.Handle(h.retireEntry))
		r.Post("/v1/memory/entries/{id}/confirm", httpx.Handle(h.decideEntry))
		r.Get("/v1/memory/render", httpx.Handle(h.render))
		r.Post("/v1/memory/import", httpx.Handle(h.importMemory))
		r.Post("/v1/memory/sync", httpx.Handle(h.syncMemory))
	}
	if cfg.Scout != nil && cfg.Bus != nil {
		r.Post("/v1/scout", httpx.Handle(h.startScout))
		r.Get("/v1/scout", httpx.Handle(h.listScout))
		r.Get("/v1/scout/{id}", httpx.Handle(h.getScout))
		if cfg.Memory != nil {
			r.Post("/v1/scout/{id}/apply", httpx.Handle(h.applyScout))
		}
	}
}

// caller returns the claims and the verified project of the request.
func (h *handler) caller(r *http.Request) (common.Claims, string, error) {
	claims, ok := h.Claims(r.Context())
	if !ok {
		return claims, "", httpx.Unauthorized("authentication required")
	}
	project := h.Project(r.Context())
	if project == "" {
		return claims, "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return claims, project, nil
}

// elevated reports whether the caller may write any memory section: approver,
// project_admin and the roles above them. A plain qa caller is limited to
// memory.qaEditableSections.
func elevated(c common.Claims) bool {
	for _, role := range []common.Role{common.RoleApprover, common.RoleProjectAdmin, common.RoleTenantAdmin, common.RolePlatformAdmin} {
		if c.HasRole(role) {
			return true
		}
	}
	return false
}

// allowSection refuses a caller who may not write section.
func (h *handler) allowSection(ctx context.Context, c common.Claims, projectID string, section common.MemorySection) error {
	if elevated(c) {
		return nil
	}
	editable := DefaultQAEditableSections
	if h.QAEditableSections != nil {
		if got := h.QAEditableSections(ctx, projectID); len(got) > 0 {
			editable = got
		}
	}
	for _, s := range editable {
		if s == section {
			return nil
		}
	}
	return &httpx.Error{
		Status:  http.StatusForbidden,
		Code:    CodeSectionRestricted,
		Message: "your role may not write the " + string(section) + " section",
	}
}

// apiError maps an engine or store error to the API error the caller sees.
func apiError(err error) error {
	var he *httpx.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &he):
		return err
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("not found")
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(strings.TrimPrefix(err.Error(), ports.ErrInvalid.Error()+": "))
	}
	return err
}
