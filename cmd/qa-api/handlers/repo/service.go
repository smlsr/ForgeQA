package repo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Limits of the API.
const (
	// MaxFileBytes is how much of a file the file route returns.
	MaxFileBytes = 1 << 20
	// MaxProposeBytes is the most content one propose call may carry.
	MaxProposeBytes = 2 << 20
	// MaxSearchHits is the most hits one search returns.
	MaxSearchHits = 200
	// Redacted replaces the content of a masked file.
	Redacted = "[redacted by policy]"
	// CheckName is the commit status context FORGE-QA publishes.
	CheckName = "forge-qa"
	// ProposeBranchPrefix starts every proposal branch.
	ProposeBranchPrefix = "qa/propose/"
	// TicketTrailer is the commit trailer that carries ticketRef.
	TicketTrailer = "Forge-Ticket"

	maxLineChars = 240
)

// DefaultMaskGlobs name the files whose content is never returned.
var DefaultMaskGlobs = []string{"**/.env*", "**/*.pem", "**/*.key", "**/secrets/**"}

var (
	refPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/@+-]*$`)
	ticketPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	segmentUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

type apiError struct {
	status  int
	code    string
	message string
	path    string
}

func (e *apiError) Error() string { return e.code + ": " + e.message }

func fail(status int, code, message string) *apiError {
	return &apiError{status: status, code: code, message: message}
}

// Entry is one child of a folder.
type Entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size,omitempty"`
}

// TreeResult is the answer of the tree route.
type TreeResult struct {
	Repo    string  `json:"repo"`
	Ref     string  `json:"ref"`
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
}

// FileResult is the answer of the file route. Content is empty for a binary
// file, is the first MaxFileBytes of a larger one (Truncated), and is Redacted
// for a masked path (Masked).
type FileResult struct {
	Repo      string `json:"repo"`
	Ref       string `json:"ref"`
	Path      string `json:"path"`
	Language  string `json:"language,omitempty"`
	Size      int64  `json:"size"`
	Content   string `json:"content,omitempty"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Masked    bool   `json:"masked"`
}

// BlameResult is the answer of the blame route.
type BlameResult struct {
	Repo  string             `json:"repo"`
	Ref   string             `json:"ref"`
	Path  string             `json:"path"`
	Lines []common.BlameLine `json:"lines"`
}

// PRSummary is one open pull request with its forge-qa check.
type PRSummary struct {
	common.PullRequest
	CheckStatus string `json:"checkStatus"`
}

// PRList is the answer of the prs route.
type PRList struct {
	Repo  string      `json:"repo"`
	Items []PRSummary `json:"items"`
}

// Comment is a pull request comment written by FORGE-QA.
type Comment struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

// PRDetail is the answer of the pr route.
type PRDetail struct {
	Repo        string               `json:"repo"`
	PR          common.PullRequest   `json:"pr"`
	CheckStatus string               `json:"checkStatus"`
	Files       []common.ChangedFile `json:"files"`
	Comments    []Comment            `json:"comments"`
}

// Hit is one search result. Line and Text are empty when the connector only
// names files.
type Hit struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
	Text string `json:"text,omitempty"`
}

// SearchResult is the answer of the search route.
type SearchResult struct {
	Repo      string `json:"repo"`
	Query     string `json:"query"`
	Hits      []Hit  `json:"hits"`
	Truncated bool   `json:"truncated"`
}

// ProposeFile is one file of a proposal.
type ProposeFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// ProposeRequest is the body of the propose route.
type ProposeRequest struct {
	Paths     []ProposeFile `json:"paths"`
	Message   string        `json:"message"`
	Base      string        `json:"base,omitempty"`
	TicketRef string        `json:"ticketRef,omitempty"`
}

// ProposeResult is the 201 body of the propose route.
type ProposeResult struct {
	PRURL  string `json:"prUrl"`
	PRID   string `json:"prId"`
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

// service answers the routes from one repository binding.
type service struct {
	cfg   Config
	cache *cache
}

func (s *service) defaultRef(b Binding, ref string) (string, *apiError) {
	if ref == "" {
		ref = b.DefaultBranch
	}
	if ref == "" {
		ref = "main"
	}
	if !refPattern.MatchString(ref) || strings.Contains(ref, "..") {
		return "", fail(400, "bad_request", "ref is not a valid branch, tag or commit")
	}
	return ref, nil
}

func (s *service) masked(p string) bool { return matchAny(s.cfg.MaskGlobs, p) }

func scmError(err error) *apiError {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return fail(404, "not_found", "not found in the repository")
	case errors.Is(err, ports.ErrInvalid):
		return fail(400, "bad_request", "the repository host refused the request")
	default:
		return fail(502, "scm_unavailable", "the repository host did not answer")
	}
}

func (s *service) tree(ctx context.Context, project string, b Binding, ref, p string) (TreeResult, error) {
	ref, aerr := s.defaultRef(b, ref)
	if aerr != nil {
		return TreeResult{}, aerr
	}
	p, ok := cleanPath(p)
	if !ok {
		return TreeResult{}, fail(400, "bad_request", "path must be relative and stay inside the repository")
	}
	return cached(s.cache, cacheKey(project, b.Name, "tree", ref, p), func() (TreeResult, error) {
		files, err := b.Scm.ListFiles(ctx, ref, p)
		if err != nil {
			return TreeResult{}, scmError(err)
		}
		out := TreeResult{Repo: b.Name, Ref: ref, Path: p, Entries: make([]Entry, 0, len(files))}
		for _, f := range files {
			e := Entry{Name: path.Base(f.Path), Path: f.Path, Type: "file", Size: f.Size}
			if f.IsDir {
				e.Type, e.Size = "dir", 0
			}
			out.Entries = append(out.Entries, e)
		}
		sort.SliceStable(out.Entries, func(i, j int) bool {
			a, c := out.Entries[i], out.Entries[j]
			if (a.Type == "dir") != (c.Type == "dir") {
				return a.Type == "dir"
			}
			return a.Path < c.Path
		})
		return out, nil
	})
}

func (s *service) file(ctx context.Context, project string, b Binding, ref, p string) (FileResult, error) {
	ref, aerr := s.defaultRef(b, ref)
	if aerr != nil {
		return FileResult{}, aerr
	}
	p, ok := cleanPath(p)
	if !ok || p == "" {
		return FileResult{}, fail(400, "bad_request", "path must name a file inside the repository")
	}
	return cached(s.cache, cacheKey(project, b.Name, "file", ref, p), func() (FileResult, error) {
		res := FileResult{Repo: b.Name, Ref: ref, Path: p}
		if s.masked(p) {
			res.Masked, res.Content = true, Redacted
			return res, nil
		}
		raw, err := b.Scm.GetFile(ctx, ref, p)
		if err != nil {
			return FileResult{}, scmError(err)
		}
		res.Size = int64(len(raw))
		res.Language = guessLanguage(p, raw[:min(len(raw), 128)])
		if isBinary(raw) {
			res.Binary = true
			return res, nil
		}
		if len(raw) > MaxFileBytes {
			res.Truncated = true
		}
		res.Content = string(truncateUTF8(raw, MaxFileBytes))
		return res, nil
	})
}

func (s *service) blame(ctx context.Context, project string, b Binding, ref, p string) (BlameResult, error) {
	ref, aerr := s.defaultRef(b, ref)
	if aerr != nil {
		return BlameResult{}, aerr
	}
	p, ok := cleanPath(p)
	if !ok || p == "" {
		return BlameResult{}, fail(400, "bad_request", "path must name a file inside the repository")
	}
	if s.masked(p) {
		return BlameResult{}, fail(403, "masked", "blame is not available for a path hidden by policy")
	}
	return cached(s.cache, cacheKey(project, b.Name, "blame", ref, p), func() (BlameResult, error) {
		lines, err := b.Scm.Blame(ctx, ref, p)
		if err != nil {
			return BlameResult{}, scmError(err)
		}
		if lines == nil {
			lines = []common.BlameLine{}
		}
		return BlameResult{Repo: b.Name, Ref: ref, Path: p, Lines: lines}, nil
	})
}

func (s *service) checkStatus(ctx context.Context, b Binding, sha string) string {
	cr, ok := b.Scm.(CheckReader)
	if !ok || sha == "" {
		return "unknown"
	}
	st, err := cr.CheckStatus(ctx, sha)
	if err != nil || st == "" {
		return "unknown"
	}
	return st
}

func (s *service) prs(ctx context.Context, project string, b Binding) (PRList, error) {
	return cached(s.cache, cacheKey(project, b.Name, "prs"), func() (PRList, error) {
		prs, err := b.Scm.ListPRs(ctx)
		if err != nil {
			return PRList{}, scmError(err)
		}
		out := PRList{Repo: b.Name, Items: []PRSummary{}}
		for _, pr := range prs {
			if pr.State != "" && pr.State != "open" {
				continue
			}
			out.Items = append(out.Items, PRSummary{PullRequest: pr, CheckStatus: s.checkStatus(ctx, b, pr.HeadSHA)})
		}
		return out, nil
	})
}

func (s *service) pr(ctx context.Context, project string, b Binding, id string) (PRDetail, error) {
	return cached(s.cache, cacheKey(project, b.Name, "pr", id), func() (PRDetail, error) {
		pr, err := b.Scm.GetPR(ctx, id)
		if err != nil {
			return PRDetail{}, scmError(err)
		}
		out := PRDetail{Repo: b.Name, PR: pr, CheckStatus: s.checkStatus(ctx, b, pr.HeadSHA), Files: []common.ChangedFile{}, Comments: []Comment{}}
		diff, err := b.Scm.Diff(ctx, pr.Base, pr.Head)
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			return PRDetail{}, scmError(err)
		}
		if err == nil && diff.Files != nil {
			out.Files = diff.Files
		}
		if cr, ok := b.Scm.(CommentReader); ok {
			comments, err := cr.ForgeQAComments(ctx, id)
			if err != nil {
				return PRDetail{}, scmError(err)
			}
			if comments != nil {
				out.Comments = comments
			}
		}
		return out, nil
	})
}

func (s *service) search(ctx context.Context, project string, b Binding, q string) (SearchResult, error) {
	if strings.TrimSpace(q) == "" {
		return SearchResult{}, fail(400, "bad_request", "q is required")
	}
	return cached(s.cache, cacheKey(project, b.Name, "search", q), func() (SearchResult, error) {
		res := SearchResult{Repo: b.Name, Query: q, Hits: []Hit{}}
		dir := s.cacheDir(project, b)
		local := dir != "" && dirExists(dir)
		files, err := b.Scm.Search(ctx, q)
		if err != nil && !local {
			return SearchResult{}, scmError(err)
		}
		for _, f := range files {
			if f.IsDir || s.masked(f.Path) {
				continue
			}
			if len(res.Hits) == MaxSearchHits {
				res.Truncated = true
				break
			}
			res.Hits = append(res.Hits, Hit{Path: f.Path})
		}
		if len(res.Hits) > 0 || !local {
			return res, nil
		}
		hits, truncated, err := s.scan(dir, q)
		if err != nil {
			return SearchResult{}, fail(500, "internal", "search failed")
		}
		res.Hits, res.Truncated = hits, truncated
		return res, nil
	})
}

func (s *service) cacheDir(project string, b Binding) string {
	if b.CacheDir != "" {
		return b.CacheDir
	}
	if s.cfg.CacheDir == "" {
		return ""
	}
	return filepath.Join(s.cfg.CacheDir, segmentUnsafe.ReplaceAllString(project, "_"), segmentUnsafe.ReplaceAllString(b.Name, "_"))
}

func dirExists(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}

// scan finds q in the text files of a cached clone, in path order, skipping .git,
// masked paths and files that are binary or larger than MaxFileBytes.
func (s *service) scan(root, q string) (hits []Hit, truncated bool, err error) {
	hits = []Hit{}
	errStop := errors.New("search limit reached")
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || s.masked(rel) {
			return nil
		}
		found, more, err := scanFile(p, rel, q, MaxSearchHits+1-len(hits))
		if err != nil {
			return nil
		}
		hits = append(hits, found...)
		if len(hits) > MaxSearchHits || more {
			truncated = true
			return errStop
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errStop) {
		return nil, false, walkErr
	}
	if len(hits) > MaxSearchHits {
		hits, truncated = hits[:MaxSearchHits], true
	}
	return hits, truncated, nil
}

func scanFile(abs, rel, q string, room int) (hits []Hit, more bool, err error) {
	st, err := os.Stat(abs)
	if err != nil || st.Size() > MaxFileBytes {
		return nil, false, err
	}
	raw, err := os.ReadFile(abs) //nolint:gosec // abs is built from a directory walk of the cache root
	if err != nil || isBinary(raw) {
		return nil, false, err
	}
	for i, text := range strings.Split(string(raw), "\n") {
		if !strings.Contains(text, q) {
			continue
		}
		if len(hits) >= room {
			return hits, true, nil
		}
		hits = append(hits, Hit{Path: rel, Line: i + 1, Text: clip(text)})
	}
	return hits, false, nil
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLineChars {
		return s
	}
	return string(truncateUTF8([]byte(s), maxLineChars)) + "…"
}

// firstLine returns the first non-empty line of s, at most 200 runes.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) > 200 {
		line = string([]rune(line)[:200])
	}
	return line
}

func (s *service) propose(ctx context.Context, project string, b Binding, req ProposeRequest) (ProposeResult, error) {
	if len(req.Paths) == 0 {
		return ProposeResult{}, fail(422, "unprocessable", "paths must name at least one file")
	}
	if strings.TrimSpace(req.Message) == "" {
		return ProposeResult{}, fail(422, "unprocessable", "message is required")
	}
	if req.TicketRef != "" && !ticketPattern.MatchString(req.TicketRef) {
		return ProposeResult{}, fail(422, "unprocessable", "ticketRef is not a valid ticket reference")
	}
	base, aerr := s.defaultRef(b, req.Base)
	if aerr != nil {
		return ProposeResult{}, fail(422, "unprocessable", "base is not a valid branch")
	}

	files := make([]ProposeFile, 0, len(req.Paths))
	seen := map[string]bool{}
	var total int
	for _, f := range req.Paths {
		p, ok := cleanPath(f.Path)
		if !ok || p == "" {
			e := fail(422, "invalid_path", "path must be relative and stay inside the repository")
			e.path = f.Path
			return ProposeResult{}, e
		}
		if seen[p] {
			return ProposeResult{}, fail(422, "unprocessable", "path listed twice: "+p)
		}
		seen[p] = true
		total += len(f.Content)
		files = append(files, ProposeFile{Path: p, Content: f.Content})
	}

	for _, f := range files {
		dec, err := s.cfg.Policy.Evaluate(ctx, common.PolicyInput{
			Kind: "write", Path: f.Path, RealPath: f.Path,
			Run: common.PolicyRun{ProjectID: project, TicketRef: req.TicketRef},
		})
		if err != nil {
			return ProposeResult{}, fail(503, "policy_unavailable", "the write scope could not be checked")
		}
		if !dec.Allow {
			e := fail(422, "outside_write_scope", "path is outside the write scope: "+f.Path)
			e.path = f.Path
			return ProposeResult{}, e
		}
	}
	if total > MaxProposeBytes {
		return ProposeResult{}, fail(422, "too_large", fmt.Sprintf("content is %d bytes, the limit is %d", total, MaxProposeBytes))
	}
	if b.Git == nil || b.CloneURL == "" {
		return ProposeResult{}, fail(503, "repo_unavailable", "this repository cannot take proposals")
	}

	branch := ProposeBranchPrefix + ids.New()
	if err := b.Scm.CreateBranch(ctx, branch, base); err != nil {
		return ProposeResult{}, scmError(err)
	}
	work, err := os.MkdirTemp("", "qa-propose-")
	if err != nil {
		return ProposeResult{}, fail(500, "internal", "workspace could not be created")
	}
	defer func() { _ = os.RemoveAll(work) }()

	sha, err := s.commitAndPush(ctx, b, work, branch, files, req)
	if err != nil {
		return ProposeResult{}, err
	}
	pr, err := b.Scm.OpenPR(ctx, branch, base, firstLine(req.Message), req.Message)
	if err != nil {
		return ProposeResult{}, scmError(err)
	}
	s.cache.invalidate(project, b.Name)
	return ProposeResult{PRURL: pr.URL, PRID: pr.ID, Branch: branch, Commit: sha}, nil
}

func (s *service) commitAndPush(ctx context.Context, b Binding, work, branch string, files []ProposeFile, req ProposeRequest) (string, error) {
	if err := b.Git.Clone(ctx, b.CloneURL, work, branch); err != nil {
		return "", scmError(err)
	}
	realWork, err := fsx.RealPath(work)
	if err != nil {
		return "", fail(500, "internal", "workspace could not be resolved")
	}
	rels := make([]string, 0, len(files))
	for _, f := range files {
		target := filepath.Join(work, filepath.FromSlash(f.Path))
		real, err := fsx.RealPath(target)
		if err != nil || !strings.HasPrefix(real, realWork+string(filepath.Separator)) {
			e := fail(422, "outside_write_scope", "path is outside the write scope: "+f.Path)
			e.path = f.Path
			return "", e
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return "", fail(500, "internal", "file could not be written")
		}
		if err := os.WriteFile(target, []byte(f.Content), 0o600); err != nil {
			return "", fail(500, "internal", "file could not be written")
		}
		rels = append(rels, f.Path)
	}
	if err := b.Git.Add(ctx, work, rels...); err != nil {
		return "", scmError(err)
	}
	var trailers map[string]string
	if req.TicketRef != "" {
		trailers = map[string]string{TicketTrailer: req.TicketRef}
	}
	sha, err := b.Git.Commit(ctx, work, strings.TrimSpace(req.Message), trailers)
	if errors.Is(err, ports.ErrNothingToCommit) {
		return "", fail(422, "nothing_to_commit", "the files are identical to the base")
	}
	if err != nil {
		return "", scmError(err)
	}
	if err := b.Git.Push(ctx, work, "origin", branch); err != nil {
		return "", scmError(err)
	}
	return sha, nil
}
