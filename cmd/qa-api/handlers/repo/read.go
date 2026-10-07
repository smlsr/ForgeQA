package repo

import (
	"encoding/json"
	"net/http"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// Entry is one row of a tree listing.
type Entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// Type is "dir" or "file".
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
}

// TreeResponse is the body of GET /v1/repo/tree.
type TreeResponse struct {
	Repo    string  `json:"repo,omitempty"`
	Ref     string  `json:"ref"`
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
}

// FileResponse is the body of GET /v1/repo/file.
type FileResponse struct {
	Repo      string `json:"repo,omitempty"`
	Ref       string `json:"ref"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Language  string `json:"language,omitempty"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Redacted  bool   `json:"redacted,omitempty"`
	Content   string `json:"content,omitempty"`
}

// BlameResponse is the body of GET /v1/repo/blame.
type BlameResponse struct {
	Repo  string             `json:"repo,omitempty"`
	Ref   string             `json:"ref"`
	Path  string             `json:"path"`
	Lines []common.BlameLine `json:"lines"`
}

// PRSummary is one open pull request with its forge-qa check status.
type PRSummary struct {
	common.PullRequest
	// CheckStatus is pending, success, failure, error, or none.
	CheckStatus string `json:"checkStatus"`
}

// PRListResponse is the body of GET /v1/repo/prs.
type PRListResponse struct {
	Items []PRSummary `json:"items"`
}

// PRDetailResponse is the body of GET /v1/repo/pr/{id}.
type PRDetailResponse struct {
	PR       PRSummary            `json:"pr"`
	Files    []common.ChangedFile `json:"files"`
	Comments []PRComment          `json:"comments"`
}

// SearchResponse is the body of GET /v1/repo/search.
type SearchResponse struct {
	Query     string `json:"q"`
	Items     []Hit  `json:"items"`
	Truncated bool   `json:"truncated"`
}

// cleanPath normalises a repository path from a request. "" is the root.
func cleanPath(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") {
		return "", httpx.BadRequest("path must be relative to the repository root")
	}
	clean := path.Clean(raw)
	if clean == "." {
		return "", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", httpx.BadRequest("path must stay inside the repository")
	}
	return clean, nil
}

// refAndPath reads ?ref= (default branch when absent) and ?path=.
func refAndPath(r *http.Request, s scope) (ref, p string, err error) {
	ref = r.URL.Query().Get("ref")
	if ref == "" {
		ref = s.repo.DefaultBranch
	}
	p, err = cleanPath(r.URL.Query().Get("path"))
	return ref, p, err
}

// serve answers from the cache or builds the response with build, then keeps
// it for CacheTTL. Only a successful response is cached.
func (h *handler) serve(w http.ResponseWriter, s scope, key string, build func() (any, error)) error {
	body, ok := h.cache.get(key)
	if !ok {
		v, err := build()
		if err != nil {
			return err
		}
		if body, err = json.Marshal(v); err != nil {
			return httpx.Internal("response could not be encoded")
		}
		h.cache.put(s.project, key, body)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return nil
}

func (h *handler) tree(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	ref, p, err := refAndPath(r, s)
	if err != nil {
		return err
	}
	return h.serve(w, s, s.key("tree", ref, p), func() (any, error) {
		files, err := s.repo.Scm.ListFiles(r.Context(), ref, p)
		if err != nil {
			return nil, scmError(r.Context(), "tree", err)
		}
		out := TreeResponse{Repo: s.repo.Name, Ref: ref, Path: p, Entries: make([]Entry, 0, len(files))}
		for _, f := range files {
			e := Entry{Name: path.Base(f.Path), Path: f.Path, Type: "file", Size: f.Size}
			if f.IsDir {
				e.Type, e.Size = "dir", 0
			}
			out.Entries = append(out.Entries, e)
		}
		return out, nil
	})
}

func (h *handler) file(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	ref, p, err := refAndPath(r, s)
	if err != nil {
		return err
	}
	if p == "" {
		return httpx.BadRequest("path is required")
	}
	return h.serve(w, s, s.key("file", ref, p), func() (any, error) {
		out := FileResponse{Repo: s.repo.Name, Ref: ref, Path: p, Language: guessLanguage(p)}
		if s.masked(p) {
			out.Redacted, out.Content = true, Redacted
			return out, nil
		}
		content, err := s.repo.Scm.GetFile(r.Context(), ref, p)
		if err != nil {
			return nil, scmError(r.Context(), "file", err)
		}
		out.Size = int64(len(content))
		if looksBinary(content) {
			out.Binary = true
			return out, nil
		}
		if len(content) > MaxFileBytes {
			content, out.Truncated = truncateUTF8(content, MaxFileBytes), true
		}
		out.Content = string(content)
		return out, nil
	})
}

func (h *handler) blame(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	ref, p, err := refAndPath(r, s)
	if err != nil {
		return err
	}
	if p == "" {
		return httpx.BadRequest("path is required")
	}
	return h.serve(w, s, s.key("blame", ref, p), func() (any, error) {
		lines, err := s.repo.Scm.Blame(r.Context(), ref, p)
		if err != nil {
			return nil, scmError(r.Context(), "blame", err)
		}
		if lines == nil {
			lines = []common.BlameLine{}
		}
		return BlameResponse{Repo: s.repo.Name, Ref: ref, Path: p, Lines: lines}, nil
	})
}

func (h *handler) summarize(r *http.Request, s scope, pr common.PullRequest) (PRSummary, error) {
	out := PRSummary{PullRequest: pr, CheckStatus: "none"}
	if s.repo.Meta == nil || pr.HeadSHA == "" {
		return out, nil
	}
	state, err := s.repo.Meta.CheckStatus(r.Context(), pr.HeadSHA)
	if err != nil {
		return out, scmError(r.Context(), "check status", err)
	}
	if state != "" {
		out.CheckStatus = state
	}
	return out, nil
}

func (h *handler) prs(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	return h.serve(w, s, s.key("prs"), func() (any, error) {
		list, err := s.repo.Scm.ListPRs(r.Context())
		if err != nil {
			return nil, scmError(r.Context(), "pull requests", err)
		}
		out := PRListResponse{Items: []PRSummary{}}
		for _, pr := range list {
			if pr.State != "" && pr.State != "open" {
				continue
			}
			sum, err := h.summarize(r, s, pr)
			if err != nil {
				return nil, err
			}
			out.Items = append(out.Items, sum)
		}
		return out, nil
	})
}

func (h *handler) pr(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	id := chi.URLParam(r, "id")
	return h.serve(w, s, s.key("pr", id), func() (any, error) {
		pr, err := s.repo.Scm.GetPR(r.Context(), id)
		if err != nil {
			return nil, scmError(r.Context(), "pull request", err)
		}
		sum, err := h.summarize(r, s, pr)
		if err != nil {
			return nil, err
		}
		diff, err := s.repo.Scm.Diff(r.Context(), pr.Base, pr.Head)
		if err != nil {
			return nil, scmError(r.Context(), "pull request diff", err)
		}
		out := PRDetailResponse{PR: sum, Files: diff.Files, Comments: []PRComment{}}
		if out.Files == nil {
			out.Files = []common.ChangedFile{}
		}
		if s.repo.Meta != nil {
			comments, err := s.repo.Meta.Comments(r.Context(), id)
			if err != nil {
				return nil, scmError(r.Context(), "pull request comments", err)
			}
			if comments != nil {
				out.Comments = comments
			}
		}
		return out, nil
	})
}

func (h *handler) search(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scope(r)
	if err != nil {
		return err
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	switch {
	case q == "":
		return httpx.BadRequest("q is required")
	case len(q) > maxQueryLen:
		return httpx.BadRequest("q is too long")
	}
	return h.serve(w, s, s.key("search", q), func() (any, error) {
		hits, err := h.runSearch(r, s, q)
		if err != nil {
			return nil, err
		}
		out := SearchResponse{Query: q, Items: make([]Hit, 0, len(hits)), Truncated: len(hits) > MaxSearchHits}
		for _, hit := range hits {
			if s.masked(hit.Path) {
				continue
			}
			if len(out.Items) == MaxSearchHits {
				out.Truncated = true
				break
			}
			out.Items = append(out.Items, hit)
		}
		return out, nil
	})
}

// runSearch asks for one hit more than the cap so truncation can be reported.
func (h *handler) runSearch(r *http.Request, s scope, q string) ([]Hit, error) {
	limit := MaxSearchHits + 1
	if s.repo.Searcher != nil {
		hits, err := s.repo.Searcher.Search(r.Context(), q, limit)
		if err != nil {
			return nil, scmError(r.Context(), "search", err)
		}
		return hits, nil
	}
	files, err := s.repo.Scm.Search(r.Context(), q)
	if err != nil {
		return nil, scmError(r.Context(), "search", err)
	}
	hits := make([]Hit, 0, len(files))
	for _, f := range files {
		if !f.IsDir {
			hits = append(hits, Hit{Path: f.Path, Size: f.Size})
		}
	}
	return hits, nil
}
