// Package repo holds the repository routes of qa-api: a read-only view of the
// code under test (tree, file, blame, pull requests, search) and one write,
// the proposal of a test-path patch as a pull request.
//
//	GET  /v1/repo/tree?ref=&path=&repo=
//	GET  /v1/repo/file?ref=&path=&repo=
//	GET  /v1/repo/blame?ref=&path=&repo=
//	GET  /v1/repo/prs?repo=
//	GET  /v1/repo/pr/{id}?repo=
//	GET  /v1/repo/search?q=&repo=
//	POST /v1/repo/propose
//
// Every route acts in the project of the request (X-Forge-Project). A Resolver
// turns the project and the optional ?repo= into a Repo: the SCM port, the
// write-scope policy and the few capabilities ports.Scm does not have.
package repo

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Route paths.
const (
	TreePath    = "/v1/repo/tree"
	FilePath    = "/v1/repo/file"
	BlamePath   = "/v1/repo/blame"
	PRsPath     = "/v1/repo/prs"
	PRPath      = "/v1/repo/pr/{id}"
	SearchPath  = "/v1/repo/search"
	ProposePath = "/v1/repo/propose"
)

// Limits of the API.
const (
	// MaxFileBytes is the most content GET /v1/repo/file returns.
	MaxFileBytes = 1 << 20
	// MaxProposeBytes is the most content one proposal may carry in total.
	MaxProposeBytes = 2 << 20
	// MaxSearchHits is the most hits one search returns.
	MaxSearchHits = 200
	// CacheTTL is how long a read is served from memory.
	CacheTTL = 60 * time.Second
	// Redacted replaces the content of a file whose path matches a mask glob.
	Redacted = "[redacted by policy]"
	// ProposeBranchPrefix starts the branch of every proposal.
	ProposeBranchPrefix = "qa/propose/"
	// EnvCacheDir names the folder of the shallow clones searches may use.
	EnvCacheDir = "QA_REPO_CACHE_DIR"
	// DefaultCacheDir is the value of QA_REPO_CACHE_DIR when it is unset.
	DefaultCacheDir = "/var/lib/forge-qa/repos"

	maxQueryLen = 256
)

// CacheDir returns QA_REPO_CACHE_DIR, or DefaultCacheDir when it is unset.
// Resolvers that keep a shallow clone use it as their root.
func CacheDir(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if dir := getenv(EnvCacheDir); dir != "" {
		return dir
	}
	return DefaultCacheDir
}

// builtinMasks always apply, whatever the project configures.
var builtinMasks = []string{".env", ".env.*", "*.pem"}

// File is one file of a proposal.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Hit is one search result.
type Hit struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Snippet string `json:"snippet,omitempty"`
	Size    int64  `json:"size,omitempty"`
}

// PRComment is a comment FORGE-QA wrote on a pull request.
type PRComment struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

// Writer commits files to a branch of the repository. ports.Scm cannot write
// file content, so the repository layer supplies it.
type Writer interface {
	// Commit adds files to branch (which exists) in one commit with message and
	// trailers, pushes it, and returns the commit sha.
	Commit(ctx context.Context, branch string, files []File, message string, trailers map[string]string) (sha string, err error)
}

// Searcher searches file content at the default branch, for example with
// ripgrep on a shallow clone. It returns at most limit hits.
type Searcher interface {
	Search(ctx context.Context, query string, limit int) ([]Hit, error)
}

// PRMeta reads what only FORGE-QA knows about a pull request.
type PRMeta interface {
	// CheckStatus is the state of the forge-qa commit status at sha: pending,
	// success, failure or error. "" means no status was published.
	CheckStatus(ctx context.Context, sha string) (string, error)
	// Comments lists the comments FORGE-QA wrote on pull request id.
	Comments(ctx context.Context, id string) ([]PRComment, error)
}

// Repo is one repository of a project.
type Repo struct {
	// Name is the repository name inside the project, echoed to the caller.
	Name string
	// DefaultBranch is used when a request has no ref. Empty means "main".
	DefaultBranch string
	// Scm reads the repository and opens pull requests.
	Scm ports.Scm
	// Policy decides whether a path may be written. A nil Policy refuses every write.
	Policy ports.Policy
	// Writer commits a proposal. A nil Writer makes propose a 503.
	Writer Writer
	// Searcher serves search. Nil falls back to Scm.Search.
	Searcher Searcher
	// Meta adds check status and comments to pull requests. Nil leaves them empty.
	Meta PRMeta
	// MaskGlobs is repo.maskGlobs of the project config. Files that match are
	// never returned, in addition to .env, .env.* and *.pem.
	MaskGlobs []string
}

// Resolver finds the repository of a project. name is the ?repo= parameter;
// empty selects the first repository in the project settings. An unknown
// project or name returns an error wrapping ports.ErrNotFound.
type Resolver interface {
	Resolve(ctx context.Context, projectID, name string) (Repo, error)
}

// Config is what Mount needs.
type Config struct {
	// Repos resolves repositories. Nil answers every route with 503
	// repo_unavailable.
	Repos Resolver
	// Claims returns the caller's claims. Nil uses auth.ClaimsFrom.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project returns the project the auth middleware verified. Nil uses
	// auth.ProjectFrom.
	Project func(ctx context.Context) string
	// NewID makes the unique part of a proposal branch. Nil makes a ULID.
	NewID func() string
	// Now is the clock of the cache. Nil uses time.Now.
	Now func() time.Time
}

type handler struct {
	cfg   Config
	cache *cache
}

// Mount registers the repository routes on r.
func Mount(r chi.Router, cfg Config) {
	if cfg.Claims == nil {
		cfg.Claims = auth.ClaimsFrom
	}
	if cfg.Project == nil {
		cfg.Project = auth.ProjectFrom
	}
	if cfg.NewID == nil {
		cfg.NewID = ids.New
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	h := &handler{cfg: cfg, cache: newCache(cfg.Now)}
	r.Get(TreePath, httpx.Handle(h.tree))
	r.Get(FilePath, httpx.Handle(h.file))
	r.Get(BlamePath, httpx.Handle(h.blame))
	r.Get(PRsPath, httpx.Handle(h.prs))
	r.Get(PRPath, httpx.Handle(h.pr))
	r.Get(SearchPath, httpx.Handle(h.search))
	r.Post(ProposePath, httpx.Handle(h.propose))
}

// scope is the resolved caller, project and repository of one request.
type scope struct {
	tenant, project string
	repo            Repo
	masks           []string
}

func (h *handler) scope(r *http.Request) (scope, error) {
	var s scope
	claims, ok := h.cfg.Claims(r.Context())
	if !ok {
		return s, httpx.Unauthorized("authentication required")
	}
	s.tenant = claims.TenantID
	s.project = h.cfg.Project(r.Context())
	if s.project == "" {
		return s, httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	if h.cfg.Repos == nil {
		return s, errUnavailable
	}
	repo, err := h.cfg.Repos.Resolve(r.Context(), s.project, r.URL.Query().Get("repo"))
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return s, httpx.NotFound("repository not found")
	case err != nil:
		return s, scmError(r.Context(), "repository could not be resolved", err)
	case repo.Scm == nil:
		return s, errUnavailable
	}
	if repo.DefaultBranch == "" {
		repo.DefaultBranch = "main"
	}
	s.repo = repo
	s.masks = append(append([]string(nil), builtinMasks...), repo.MaskGlobs...)
	return s, nil
}

func (s scope) masked(p string) bool { return matchAny(s.masks, p) }

// key builds the cache key of one read. The tenant is part of it so two
// tenants that reuse a project id never share an entry.
func (s scope) key(kind string, parts ...string) string {
	k := kind + "\x00" + s.tenant + "\x00" + s.project + "\x00" + s.repo.Name
	for _, p := range parts {
		k += "\x00" + p
	}
	return k
}

var errUnavailable = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "repo_unavailable", Message: "repository access is not configured"}

// scmError maps a failure of the SCM port to the API error of the response.
func scmError(ctx context.Context, what string, err error) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound(what + ": not found")
	case errors.Is(err, ports.ErrInvalid):
		return httpx.BadRequest(what + ": invalid request")
	}
	l := log.FromCtx(ctx)
	l.Error().Err(err).Msg("repo_scm_failed")
	return &httpx.Error{Status: http.StatusBadGateway, Code: "scm_unavailable", Message: what + ": the source host did not answer"}
}
