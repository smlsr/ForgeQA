// Package memory holds the HTTP handlers of the project memory and the scout:
// the entries people read, add, edit, confirm and retire, the MEMORY.md render,
// import and repository sync, and the scout run that proposes entries, areas
// and environments from the repository.
//
// The handlers sit over pkg/lib/memory (W-024) and pkg/lib/scout (W-025) and
// reach them through the narrow interfaces Entries, ScoutStore and Applier, so
// the routes are tested with the in-memory engines. NewEntries adapts a
// *memory.Engine and its Store; MemScoutStore and MemApplier are the in-memory
// ScoutStore and Applier. Tenant and project come from the token and the
// X-Forge-Project header, never from a body.
package memory

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Route patterns of the memory and scout API, as registered on the router.
const (
	EntriesPath     = "/v1/memory/entries"
	EntryPath       = "/v1/memory/entries/{id}"
	ConfirmPath     = "/v1/memory/entries/{id}/confirm"
	RenderPath      = "/v1/memory/render"
	ImportPath      = "/v1/memory/import"
	SyncPath        = "/v1/memory/sync"
	ScoutPath       = "/v1/scout"
	ScoutRunPath    = "/v1/scout/{id}"
	ScoutApplyPath  = "/v1/scout/{id}/apply"
	codeSection     = "section_restricted"
	codeBusDown     = "bus_unavailable"
	codeScoutBusy   = "scout_pending"
	codeBadSection  = "invalid_section"
	codeBadDecision = "invalid_decision"
	codeUnknownProp = "unknown_proposal"
	codeSyncOff     = "sync_off"
	codeNoRepo      = "no_repo"
	codeNotProposed = "not_proposed"
	codeRetired     = "retired"
)

// maxJSONBytes bounds a JSON request body; maxMarkdownBytes bounds an imported MEMORY.md.
const (
	maxJSONBytes     = 64 << 10
	maxMarkdownBytes = 1 << 20
)

// DefaultQAEditableSections are the memory sections a caller who only holds the
// qa role may add to and edit (config memory.qaEditableSections).
var DefaultQAEditableSections = []common.MemorySection{
	common.MemorySectionBuildRun,
	common.MemorySectionTestCommands,
	common.MemorySectionKnownFlakes,
}

// Config is what Mount needs. Memory and Scout are optional halves: a nil
// Entries leaves the memory routes unmounted and a nil ScoutStore leaves the
// scout routes unmounted.
type Config struct {
	// Claims returns the caller's claims, put on the context by UnpackToken.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project returns the project id the project middleware verified.
	Project func(ctx context.Context) string
	// Entries is the memory engine behind the entry routes.
	Entries Entries
	// QAEditableSections lists the sections a qa-only caller may write; nil
	// means DefaultQAEditableSections.
	QAEditableSections []common.MemorySection
	// ScoutStore holds the scout runs.
	ScoutStore ScoutStore
	// Applier creates the non-memory rows of an applied scout proposal. Nil
	// leaves such proposals unappliable: apply answers 422 for them.
	Applier Applier
	// Bus carries com.forgeqa.scout.requested. A nil Bus refuses POST /v1/scout.
	Bus bus.Publisher
	// Clock stamps scout runs; nil means the wall clock.
	Clock clock.Clock
	// NewID makes scout run ids; nil means ULIDs.
	NewID func() string
}

type api struct {
	cfg      Config
	editable map[common.MemorySection]bool
}

// Mount registers the memory routes on r, which must sit inside the auth
// middleware group. Entries and ScoutStore mount their halves independently.
func Mount(r chi.Router, cfg Config) {
	if cfg.Claims == nil || cfg.Project == nil {
		return
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.NewID == nil {
		cfg.NewID = ids.New
	}
	sections := cfg.QAEditableSections
	if sections == nil {
		sections = DefaultQAEditableSections
	}
	a := &api{cfg: cfg, editable: map[common.MemorySection]bool{}}
	for _, s := range sections {
		a.editable[s] = true
	}
	if cfg.Entries != nil {
		r.Get(EntriesPath, httpx.Handle(a.listEntries))
		r.Post(EntriesPath, httpx.Handle(a.addEntry))
		r.Put(EntryPath, httpx.Handle(a.updateEntry))
		r.Delete(EntryPath, httpx.Handle(a.retireEntry))
		r.Post(ConfirmPath, httpx.Handle(a.decideEntry))
		r.Get(RenderPath, httpx.Handle(a.render))
		r.Post(ImportPath, httpx.Handle(a.importMarkdown))
		r.Post(SyncPath, httpx.Handle(a.sync))
	}
	if cfg.ScoutStore != nil {
		r.Post(ScoutPath, httpx.Handle(a.requestScout))
		r.Get(ScoutPath, httpx.Handle(a.listScouts))
		r.Get(ScoutRunPath, httpx.Handle(a.getScout))
		r.Post(ScoutApplyPath, httpx.Handle(a.applyScout))
	}
}

// caller is the verified identity of one request.
type caller struct {
	claims  common.Claims
	project string
}

func (a *api) caller(r *http.Request) (caller, error) {
	claims, ok := a.cfg.Claims(r.Context())
	if !ok {
		return caller{}, httpx.Unauthorized("authentication required")
	}
	project := a.cfg.Project(r.Context())
	if project == "" {
		return caller{}, httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return caller{claims: claims, project: project}, nil
}

// decider reports whether the caller may confirm, reject, import, sync and
// apply: approver and every role above it. A caller that is not a decider but
// holds qa is limited to the editable sections.
func (c caller) decider() bool {
	for _, role := range []common.Role{common.RoleApprover, common.RoleProjectAdmin, common.RoleTenantAdmin, common.RolePlatformAdmin} {
		if c.claims.HasRole(role) {
			return true
		}
	}
	return false
}

// mayWrite reports whether the caller may add or edit an entry of section.
func (a *api) mayWrite(c caller, section common.MemorySection) bool {
	return c.decider() || a.editable[section]
}

func restricted(section common.MemorySection) error {
	return &httpx.Error{Status: http.StatusForbidden, Code: codeSection, Message: "the qa role may not change section " + string(section)}
}

func apiError(status int, code, msg string) error {
	return &httpx.Error{Status: status, Code: code, Message: msg}
}

// mapErr turns an engine error into an API error; anything unknown is left
// for httpx to log and answer as 500.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("not found")
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(err.Error())
	}
	return err
}

func validSection(s common.MemorySection) bool { return s.Valid() }
