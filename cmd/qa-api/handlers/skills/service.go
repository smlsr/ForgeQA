package skills

import (
	"context"
	"encoding/base64"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Route patterns of the skills API, exactly as registered with Chi and as
// listed in pkg/lib/auth/routes.go.
const (
	CatalogPath        = "/v1/skills/catalog"
	ListPath           = "/v1/skills"
	ImportPath         = "/v1/skills/import"
	SkillPath          = "/v1/skills/{skillKey}"
	SelfTestPath       = "/v1/skills/{skillKey}/selftest"
	SelfTestEventsPath = "/v1/skills/{skillKey}/selftest/events"
	ManifestPath       = "/v1/skills/{skillKey}/manifest"
)

const (
	maxPatchBytes = 4 << 10
	// selfTestTimeout bounds one self-test run, whatever the skill manifest says.
	selfTestTimeout = 30 * time.Minute
	// defaultCostCeiling applies when a project sets no skills.costCeiling: a
	// high-cost skill then needs an approval.
	defaultCostCeiling = common.CostClassMedium
)

// Service is everything the handlers need. Store, Validator, Runtime and
// Publisher are required; the rest degrade as noted.
type Service struct {
	// Store is qa_skills, qa_project_skills and qa_skill_selftests.
	Store Store
	// Validator checks imported folders.
	Validator Validator
	// Fetcher clones git imports. Nil makes a git import a 501.
	Fetcher Fetcher
	// Runtime runs a skill's self-test in the sandbox.
	Runtime ports.Skills
	// Approvals records the approval of a costly skill. Nil skips it.
	Approvals ports.Approvals
	// Config reads skills.costCeiling. Nil means the default ceiling.
	Config ports.ConfigReader
	// Publisher publishes com.forgeqa.skill.changed.
	Publisher bus.Publisher
	// NewID makes row ids; nil uses ids.New.
	NewID func() string
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
	// Go starts a background job; nil uses a goroutine. Tests run it inline.
	Go func(func())

	hub *hub
}

// Mount registers the skills routes on r, which must sit inside the auth
// middleware group. A nil service mounts nothing, so a process that has not
// wired the skills store answers 404 for these paths.
func Mount(r chi.Router, s *Service) {
	if s == nil {
		return
	}
	s.hub = newHub()
	r.Get(CatalogPath, httpx.Handle(s.catalog))
	r.Get(ListPath, httpx.Handle(s.list))
	r.Post(ImportPath, httpx.Handle(s.importSkill))
	r.Patch(SkillPath, httpx.Handle(s.patch))
	r.Delete(SkillPath, httpx.Handle(s.remove))
	r.Post(SelfTestPath, httpx.Handle(s.startSelfTest))
	r.Get(SelfTestPath, httpx.Handle(s.latestSelfTest))
	r.Get(SelfTestEventsPath, httpx.Handle(s.selfTestEvents))
	r.Get(ManifestPath, httpx.Handle(s.manifest))
}

func (s *Service) newID() string {
	if s.NewID != nil {
		return s.NewID()
	}
	return ids.New()
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) spawn(fn func()) {
	if s.Go != nil {
		s.Go(fn)
		return
	}
	go fn()
}

// Enabled reports whether the project has pinned and enabled the skill. An
// unknown skill is false, not an error. It is the voice gate of A-018 and the
// console: Enabled(ctx, project, TwowayKey).
func (s *Service) Enabled(ctx context.Context, projectID, key string) (bool, error) {
	return enabled(ctx, s.Store, projectID, key)
}

func enabled(ctx context.Context, st Store, projectID, key string) (bool, error) {
	pins, err := st.Pins(ctx, projectID)
	if err != nil {
		return false, err
	}
	for _, p := range pins {
		if p.Key == key {
			return p.Enabled, nil
		}
	}
	return false, nil
}

// Enabler answers whether a project may use a skill. *Service and ports.Skills
// both satisfy it.
type Enabler interface {
	Enabled(ctx context.Context, projectID, key string) (bool, error)
}

// RequireEnabled is route middleware that answers 403 {"code":"skill_disabled"}
// unless the request's project has the skill enabled. Voice routes use it with
// TwowayKey, so disabling twoway hides voice everywhere.
func RequireEnabled(e Enabler, key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			on, err := e.Enabled(r.Context(), auth.ProjectFrom(r.Context()), key)
			if err != nil {
				httpx.WriteErr(w, r, err)
				return
			}
			if !on {
				httpx.WriteError(w, http.StatusForbidden, CodeSkillDisabled, "skill "+key+" is disabled for this project")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Error codes of the skills API beyond pkg/lib/httpx.
const (
	CodeSkillDisabled   = "skill_disabled"
	CodeReferenced      = "referenced"
	CodeBundled         = "bundled"
	CodeDuplicate       = "duplicate"
	CodeUnknownVersion  = "unknown_version"
	CodeInvalidManifest = "invalid_manifest"
	CodeNotConfigured   = "not_configured"
	CodeFetchFailed     = "fetch_failed"
)

// respond writes an error response that carries more than code and message.
func respond(w http.ResponseWriter, status int, body any) error {
	_ = httpx.WriteJSON(w, status, body)
	return nil
}

func (s *Service) project(r *http.Request) (string, error) {
	id := auth.ProjectFrom(r.Context())
	if id == "" {
		return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return id, nil
}

func isPlatformAdmin(r *http.Request) bool {
	c, ok := auth.ClaimsFrom(r.Context())
	return ok && c.HasRole(common.RolePlatformAdmin)
}

func subject(r *http.Request) string {
	c, _ := auth.ClaimsFrom(r.Context())
	return c.Subject
}

func (s *Service) publish(r *http.Request, projectID, key, action, version string) error {
	err := s.Publisher.Publish(r.Context(), bus.Event{
		Type: bus.TypeSkillChanged,
		Data: map[string]any{"projectId": projectID, "skillKey": key, "action": action, "version": version},
	})
	if err != nil {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "bus_unavailable", Message: "skill change could not be announced; retry the request"}
	}
	return nil
}

// paginate returns the page that follows the item the cursor names, and the
// next cursor. The cursor is the base64 of that item's key.
func paginate[T any](items []T, keyOf func(T) string, limit int, cursor string) ([]T, string, error) {
	after := ""
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return nil, "", httpx.BadRequest("cursor is not valid")
		}
		after = string(raw)
	}
	start := 0
	if cursor != "" {
		found := false
		for i, it := range items {
			if keyOf(it) == after {
				start, found = i+1, true
				break
			}
		}
		if !found {
			return nil, "", httpx.BadRequest("cursor is not valid")
		}
	}
	items = items[start:]
	if len(items) <= limit {
		return items, "", nil
	}
	items = items[:limit]
	return items, base64.RawURLEncoding.EncodeToString([]byte(keyOf(items[limit-1]))), nil
}
