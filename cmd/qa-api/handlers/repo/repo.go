package repo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	// EnvCacheDir is the environment key of the shallow clone cache folder.
	EnvCacheDir = "QA_REPO_CACHE_DIR"
	// DefaultCacheDir is the cache folder when EnvCacheDir is not set.
	DefaultCacheDir = "/var/lib/forge-qa/repos"

	proposeBodyLimit = MaxProposeBytes + 1<<20
)

// Binding is one repository of a project.
type Binding struct {
	// Name selects the repository with ?repo=.
	Name string
	// Scm is the host adapter (Bitbucket, GitHub, GitLab, local folder, a fake).
	Scm ports.Scm
	// Git pushes proposals. Nil means the repository takes no proposals.
	Git ports.Git
	// CloneURL is where Git clones the proposal branch from.
	CloneURL string
	// DefaultBranch is the ref used when a request names none. Empty means main.
	DefaultBranch string
	// CacheDir overrides the shallow clone folder that search scans when the
	// connector search finds nothing.
	CacheDir string
}

// Resolver lists the repositories bound to a project, in settings order. The
// first one is the default.
type Resolver interface {
	Repos(ctx context.Context, projectID string) ([]Binding, error)
}

// CheckReader is implemented by an Scm adapter that can read the forge-qa
// commit status of a sha: success, failure, pending or error.
type CheckReader interface {
	CheckStatus(ctx context.Context, sha string) (string, error)
}

// CommentReader is implemented by an Scm adapter that can list the comments
// FORGE-QA wrote on a pull request.
type CommentReader interface {
	ForgeQAComments(ctx context.Context, prID string) ([]Comment, error)
}

// Config is what Mount needs.
type Config struct {
	// Resolver finds the repositories of a project. Nil answers 503 repo_unavailable.
	Resolver Resolver
	// Policy decides which paths a proposal may write. Nil refuses proposals with 503.
	Policy ports.Policy
	// CacheDir is QA_REPO_CACHE_DIR: the folder of shallow clones, one per
	// project and repo, that search scans. Empty turns the local scan off.
	CacheDir string
	// MaskGlobs are the paths whose content is never returned. Nil means DefaultMaskGlobs.
	MaskGlobs []string
	// Clock times the 60 second read cache. Nil means the wall clock.
	Clock clock.Clock
}

// CacheDirFromEnv reads QA_REPO_CACHE_DIR, falling back to DefaultCacheDir.
func CacheDirFromEnv(getenv func(string) string) string {
	if v := getenv(EnvCacheDir); v != "" {
		return v
	}
	return DefaultCacheDir
}

// Handler serves the repository routes.
type Handler struct {
	svc *service
	cfg Config
}

// New builds the handler of cfg.
func New(cfg Config) *Handler {
	if cfg.MaskGlobs == nil {
		cfg.MaskGlobs = DefaultMaskGlobs
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	return &Handler{cfg: cfg, svc: &service{cfg: cfg, cache: newCache(cfg.Clock, CacheTTL)}}
}

// Mount registers the repository routes on r, which sits inside the auth middleware.
func Mount(r chi.Router, cfg Config) {
	New(cfg).Mount(r)
}

// Mount registers the repository routes on r.
func (h *Handler) Mount(r chi.Router) {
	r.Get("/v1/repo/tree", h.tree)
	r.Get("/v1/repo/file", h.file)
	r.Get("/v1/repo/blame", h.blame)
	r.Get("/v1/repo/prs", h.prs)
	r.Get("/v1/repo/pr/{id}", h.pr)
	r.Get("/v1/repo/search", h.search)
	r.Post("/v1/repo/propose", h.propose)
}

// Invalidate drops the cached reads of one repository, for a push webhook.
func (h *Handler) Invalidate(projectID, repoName string) { h.svc.cache.invalidate(projectID, repoName) }

func (h *Handler) binding(r *http.Request) (string, Binding, error) {
	project := auth.ProjectFrom(r.Context())
	if project == "" {
		return "", Binding{}, fail(http.StatusBadRequest, httpx.CodeBadRequest, "project is required")
	}
	if h.cfg.Resolver == nil {
		return "", Binding{}, fail(http.StatusServiceUnavailable, "repo_unavailable", "repository access is not configured")
	}
	repos, err := h.cfg.Resolver.Repos(r.Context(), project)
	if err != nil {
		l := log.FromCtx(r.Context())
		l.Error().Str("module", "repo").Err(err).Msg("repo_resolve_failed")
		return "", Binding{}, fail(http.StatusServiceUnavailable, "repo_unavailable", "repositories could not be listed")
	}
	if len(repos) == 0 {
		return "", Binding{}, fail(http.StatusNotFound, httpx.CodeNotFound, "no repository is bound to this project")
	}
	pick := repos[0]
	if name := r.URL.Query().Get("repo"); name != "" {
		found := false
		for _, b := range repos {
			if b.Name == name {
				pick, found = b, true
				break
			}
		}
		if !found {
			return "", Binding{}, fail(http.StatusNotFound, httpx.CodeNotFound, "repository not found in this project")
		}
	}
	if pick.Scm == nil {
		return "", Binding{}, fail(http.StatusServiceUnavailable, "repo_unavailable", "the repository connector is not available")
	}
	return project, pick, nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, run func(project string, b Binding) (any, error)) {
	project, b, err := h.binding(r)
	if err == nil {
		var out any
		if out, err = run(project, b); err == nil {
			writeJSON(w, http.StatusOK, out)
			return
		}
	}
	writeErr(w, r, err)
}

func (h *Handler) tree(w http.ResponseWriter, r *http.Request) {
	h.get(w, r, func(project string, b Binding) (any, error) {
		return h.svc.tree(r.Context(), project, b, r.URL.Query().Get("ref"), r.URL.Query().Get("path"))
	})
}

func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	h.get(w, r, func(project string, b Binding) (any, error) {
		return h.svc.file(r.Context(), project, b, r.URL.Query().Get("ref"), r.URL.Query().Get("path"))
	})
}

func (h *Handler) blame(w http.ResponseWriter, r *http.Request) {
	h.get(w, r, func(project string, b Binding) (any, error) {
		return h.svc.blame(r.Context(), project, b, r.URL.Query().Get("ref"), r.URL.Query().Get("path"))
	})
}

func (h *Handler) prs(w http.ResponseWriter, r *http.Request) {
	h.get(w, r, func(project string, b Binding) (any, error) {
		return h.svc.prs(r.Context(), project, b)
	})
}

func (h *Handler) pr(w http.ResponseWriter, r *http.Request) {
	h.get(w, r, func(project string, b Binding) (any, error) {
		return h.svc.pr(r.Context(), project, b, chi.URLParam(r, "id"))
	})
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	h.get(w, r, func(project string, b Binding) (any, error) {
		return h.svc.search(r.Context(), project, b, r.URL.Query().Get("q"))
	})
}

func (h *Handler) propose(w http.ResponseWriter, r *http.Request) {
	project, b, err := h.binding(r)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if h.cfg.Policy == nil {
		writeErr(w, r, fail(http.StatusServiceUnavailable, "policy_unavailable", "the write scope could not be checked"))
		return
	}
	var req ProposeRequest
	if err := httpx.DecodeJSON(r, &req, proposeBodyLimit, httpx.Strict()); err != nil {
		writeErr(w, r, err)
		return
	}
	res, err := h.svc.propose(r.Context(), project, b, req)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	l := log.FromCtx(r.Context())
	l.Info().Str("module", "repo").
		Str("repo", b.Name).Str("branch", res.Branch).Int("files", len(req.Paths)).Msg("repo_proposed")
	writeJSON(w, http.StatusCreated, res)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	payload, err := json.Marshal(v)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, httpx.CodeInternal, "response could not be encoded")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// writeErr writes an apiError with its path (when it names one), lets httpx
// write its own errors, and turns anything else into a logged 500.
func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		body := map[string]string{"code": ae.code, "message": ae.message}
		if ae.path != "" {
			body["path"] = ae.path
		}
		if ae.status >= http.StatusInternalServerError {
			l := log.FromCtx(r.Context())
			l.Error().Str("module", "repo").Str("code", ae.code).Msg("repo_request_failed")
		}
		writeJSON(w, ae.status, body)
		return
	}
	httpx.WriteErr(w, r, err)
}
