package skills

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	defaultKeepalive       = 15 * time.Second
	defaultSelftestTimeout = 20 * time.Minute
	maxJSONBody            = 64 << 10
)

// Config is what NewService needs. Store, Skills and Publisher are required;
// every other field turns one feature on.
type Config struct {
	// Store is the catalog, pin and self-test persistence.
	Store Store
	// Skills runs a skill's self-test (ports.Skills.SelfTest).
	Skills ports.Skills
	// Publisher sends com.forgeqa.skill.changed.
	Publisher bus.Publisher
	// Config supplies skills.costCeiling. With Approvals set, enabling a
	// costClass high skill above the ceiling records an approval.
	Config ports.ConfigReader
	// Approvals records the costly_skill approval.
	Approvals ports.Approvals
	// Objects keeps the files of imported skills for the runtime and the
	// manifest route. Without it an import stores the catalog row only.
	Objects ports.ObjectStore
	// Git fetches {gitUrl, ref} imports. Without it those imports answer 501.
	Git GitFetcher
	// Bundled is the skills/ folder of the image; the manifest route reads
	// bundled skills from it.
	Bundled fs.FS
	// Claims reads the caller's claims; the default is auth.ClaimsFrom.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project reads the project the middleware resolved; the default is auth.ProjectFrom.
	Project func(ctx context.Context) string
	// Keepalive is the SSE comment interval; the default is 15 s.
	Keepalive time.Duration
	// SelftestTimeout bounds one self-test run; the default is 20 minutes.
	SelftestTimeout time.Duration
}

// Service serves the /v1/skills routes.
type Service struct {
	cfg  Config
	hub  *hub
	wg   sync.WaitGroup
	done chan struct{}
}

// NewService validates cfg and returns the service.
func NewService(cfg Config) (*Service, error) {
	switch {
	case cfg.Store == nil:
		return nil, errors.New("skills: Config.Store is required")
	case cfg.Skills == nil:
		return nil, errors.New("skills: Config.Skills is required")
	case cfg.Publisher == nil:
		return nil, errors.New("skills: Config.Publisher is required")
	}
	if cfg.Claims == nil {
		cfg.Claims = auth.ClaimsFrom
	}
	if cfg.Project == nil {
		cfg.Project = auth.ProjectFrom
	}
	if cfg.Keepalive <= 0 {
		cfg.Keepalive = defaultKeepalive
	}
	if cfg.SelftestTimeout <= 0 {
		cfg.SelftestTimeout = defaultSelftestTimeout
	}
	return &Service{cfg: cfg, hub: newHub(), done: make(chan struct{})}, nil
}

// Close stops open SSE streams and waits for running self-tests to be stored.
func (s *Service) Close() {
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	s.wg.Wait()
}

// Mount registers the routes on r, which must sit inside the auth middleware
// group. Static paths win over {skillKey} in Chi, so /catalog and /import are
// never read as keys.
func (s *Service) Mount(r chi.Router) {
	r.Get("/v1/skills/catalog", httpx.Handle(s.catalog))
	r.Get("/v1/skills", httpx.Handle(s.list))
	r.Post("/v1/skills/import", httpx.Handle(s.importSkill))
	r.Patch("/v1/skills/{skillKey}", httpx.Handle(s.patch))
	r.Delete("/v1/skills/{skillKey}", httpx.Handle(s.remove))
	r.Get("/v1/skills/{skillKey}/manifest", httpx.Handle(s.manifest))
	r.Post("/v1/skills/{skillKey}/selftest", httpx.Handle(s.startSelftest))
	r.Get("/v1/skills/{skillKey}/selftest", httpx.Handle(s.latestSelftest))
	r.Get("/v1/skills/{skillKey}/selftest/events", httpx.Handle(s.selftestEvents))
}

// Enabled reports whether the project may use the skill: the catalog has it and
// the project pins it enabled. An unknown key is false, not an error. Voice
// routes (A-018) and the console call it with VoiceSkillKey.
func Enabled(ctx context.Context, st Store, projectID, key string) (bool, error) {
	pin, ok, err := st.Pin(ctx, projectID, key)
	if err != nil || !ok || !pin.Enabled {
		return false, err
	}
	_, ok, err = st.Skill(ctx, key)
	return ok, err
}

// Enabled is the package function over the service's store.
func (s *Service) Enabled(ctx context.Context, projectID, key string) (bool, error) {
	return Enabled(ctx, s.cfg.Store, projectID, key)
}

// RequireSkill is route middleware that answers 403 {"code":"skill_disabled"}
// when the request's project has not enabled the skill. It runs after the
// project middleware, so a request without a project is a 400.
func (s *Service) RequireSkill(key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
			project, err := s.project(r)
			if err != nil {
				return err
			}
			ok, err := s.Enabled(r.Context(), project, key)
			if err != nil {
				return err
			}
			if !ok {
				return &httpx.Error{Status: http.StatusForbidden, Code: CodeSkillDisabled, Message: "skill " + key + " is disabled for this project"}
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}

// ClonePack gives a new project its base pack: one enabled pin per key at the
// catalog version. VoiceSkillKey is skipped whatever the list says, and a key
// the catalog does not have is skipped too. Existing pins are left alone, so
// calling it twice changes nothing. Project creation calls it.
func (s *Service) ClonePack(ctx context.Context, projectID string, basePack []string) error {
	for _, key := range basePack {
		if key == VoiceSkillKey {
			continue
		}
		e, ok, err := s.cfg.Store.Skill(ctx, key)
		if err != nil {
			return err
		}
		if !ok {
			logFrom(ctx).Warn().Str("skill_key", key).Str("project_id", projectID).Msg("base_pack_skill_missing")
			continue
		}
		if _, exists, err := s.cfg.Store.Pin(ctx, projectID, key); err != nil || exists {
			if err != nil {
				return err
			}
			continue
		}
		if err := s.cfg.Store.SavePin(ctx, Pin{ProjectID: projectID, Key: key, Version: e.Version, Enabled: true, Origin: e.Origin, SourceDigest: e.SourceDigest}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) project(r *http.Request) (string, error) {
	if id := s.cfg.Project(r.Context()); id != "" {
		return id, nil
	}
	return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
}

func (s *Service) claims(r *http.Request) (common.Claims, error) {
	c, ok := s.cfg.Claims(r.Context())
	if !ok {
		return c, httpx.Unauthorized("authentication required")
	}
	return c, nil
}

func (s *Service) publishChanged(ctx context.Context, projectID, key, action string, extra map[string]any) error {
	data := map[string]any{"projectId": projectID, "skillKey": key, "action": action}
	for k, v := range extra {
		data[k] = v
	}
	if err := s.cfg.Publisher.Publish(ctx, bus.Event{Type: bus.TypeSkillChanged, Subject: projectID, Data: data}); err != nil {
		logFrom(ctx).Error().Err(err).Str("skill_key", key).Str("action", action).Msg("skill_changed_publish_failed")
		return &httpx.Error{Status: http.StatusBadGateway, Code: "bus_unavailable", Message: "the change was saved but the event could not be published; retry the request"}
	}
	return nil
}

func apiError(status int, code, msg string) *httpx.Error {
	return &httpx.Error{Status: status, Code: code, Message: msg}
}

// writeBody writes an error body that carries more than code and message.
func writeBody(w http.ResponseWriter, status int, body any) error {
	return httpx.WriteJSON(w, status, body)
}

func logFrom(ctx context.Context) *zerolog.Logger {
	l := log.FromCtx(ctx)
	return &l
}
