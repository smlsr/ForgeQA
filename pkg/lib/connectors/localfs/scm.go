package localfs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/git"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

// StoreDir is the folder, at the root of the repository, that holds pull
// request and status records.
const StoreDir = ".forge-qa"

const (
	prDir     = "prs"
	statusDir = "statuses"
	prOpen    = "open"
)

// ErrWebhookUnsupported is returned by WebhookVerify: a local repository has no
// hosting service to call back, so changes are found by polling.
var ErrWebhookUnsupported = fmt.Errorf("localfs: webhooks are not supported, poll the repository instead: %w", ports.ErrInvalid)

var (
	prIDRE   = regexp.MustCompile(`^[0-9]{1,9}$`)
	shaHexRE = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	slugRE   = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	states   = map[string]bool{"pending": true, "success": true, "failure": true, "error": true}
)

// Scm implements ports.Scm over a local git repository. It is safe for
// concurrent use inside one process.
type Scm struct {
	root string
	git  *git.Client

	mu sync.Mutex
}

var _ ports.Scm = (*Scm)(nil)

// Option tunes New.
type Option func(*Scm)

// WithGit sets the git client; the default is git.New(git.Config{}).
func WithGit(c *git.Client) Option { return func(s *Scm) { s.git = c } }

// New returns the connector for the repository at location, a path or a
// file:// URL. The location must exist; it is checked to be a repository by
// Probe, not here, so a row can be created before the repository is cloned.
func New(location string, opts ...Option) (*Scm, error) {
	root, err := resolveLocation(location)
	if err != nil {
		return nil, err
	}
	s := &Scm{root: root}
	for _, o := range opts {
		o(s)
	}
	if s.git == nil {
		s.git = git.New(git.Config{})
	}
	return s, nil
}

func resolveLocation(location string) (string, error) {
	location = strings.TrimSpace(location)
	if location == "" {
		return "", fmt.Errorf("%w: local_fs needs a path", ports.ErrInvalid)
	}
	if strings.HasPrefix(location, "file://") {
		u, err := url.Parse(location)
		if err != nil || u.Path == "" || (u.Host != "" && u.Host != "localhost") {
			return "", fmt.Errorf("%w: invalid file:// url", ports.ErrInvalid)
		}
		location = u.Path
	}
	abs, err := filepath.Abs(location)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	return abs, nil
}

// Root returns the absolute path of the repository.
func (s *Scm) Root() string { return s.root }

// Factory builds the connector from a qa_connectors row whose config is {"path": ...}.
func Factory(_ context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
	var cfg struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(spec.Config, &cfg); err != nil {
		return nil, fmt.Errorf("%w: local_fs config: %v", ports.ErrInvalid, err)
	}
	return New(cfg.Path)
}

// Register makes the registry build local_fs rows with Factory.
func Register(r *connectors.Registry) {
	r.Register(connectors.Registration{Kind: string(common.ConnectorLocalFs), Scm: Factory})
}

// ListFiles implements ports.Scm.
func (s *Scm) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	return s.git.ListTree(ctx, s.root, ref, path)
}

// GetFile implements ports.Scm.
func (s *Scm) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	b, err := s.git.ReadBlob(ctx, s.root, ref, path)
	if errors.Is(err, git.ErrNotAFile) {
		return nil, fmt.Errorf("%w: %v", ports.ErrNotFound, err)
	}
	return b, err
}

// Blame implements ports.Scm.
func (s *Scm) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	return s.git.Blame(ctx, s.root, ref, path)
}

// Diff implements ports.Scm.
func (s *Scm) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	return s.git.Diff(ctx, s.root, base, head)
}

// Search implements ports.Scm over the commit HEAD points to, the default branch.
func (s *Scm) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	hits, err := s.git.Grep(ctx, s.root, "HEAD", query)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	return hits, err
}

// CreateBranch implements ports.Scm. The branch is created without switching the
// working copy to it.
func (s *Scm) CreateBranch(ctx context.Context, name, fromRef string) error {
	_, err := s.git.CreateBranchAt(ctx, s.root, name, fromRef)
	return err
}

// WebhookVerify implements ports.Scm and always refuses.
func (s *Scm) WebhookVerify(context.Context, *http.Request) (common.ScmEvent, error) {
	return common.ScmEvent{}, ErrWebhookUnsupported
}

// Probe implements ports.Scm: the location must be a repository.
func (s *Scm) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	start := time.Now()
	info, err := s.git.Inspect(ctx, s.root)
	if err != nil {
		return common.ConnectorProbe{Detail: "not a readable git repository", LatencyMs: time.Since(start).Milliseconds()}, nil
	}
	detail := "git repository (working copy)"
	if info.Bare {
		detail = "git repository (bare)"
	}
	return common.ConnectorProbe{OK: true, Detail: detail, LatencyMs: time.Since(start).Milliseconds()}, nil
}

// record is the JSON file of one pull request: the PullRequest the port returns
// plus its comments.
type record struct {
	common.PullRequest
	Body     string    `json:"body,omitempty"`
	Comments []comment `json:"comments,omitempty"`
}

type comment struct {
	ID     string `json:"id"`
	Marker string `json:"marker"`
	Body   string `json:"body"`
}

// statusRecord is the JSON file of one commit status.
type statusRecord struct {
	SHA         string `json:"sha"`
	Name        string `json:"name"`
	State       string `json:"state"`
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
}

func (s *Scm) recordPath(id string) string {
	return filepath.Join(s.root, StoreDir, prDir, id+".json")
}

// ensureStore creates .forge-qa and keeps it out of a working copy's `git status`.
func (s *Scm) ensureStore(ctx context.Context, sub string) (string, error) {
	dir := filepath.Join(s.root, StoreDir, sub)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("localfs: %w", err)
	}
	info, err := s.git.Inspect(ctx, s.root)
	if err != nil {
		return "", err
	}
	if !info.Bare {
		exclude := filepath.Join(info.GitDir, "info", "exclude")
		cur, _ := os.ReadFile(exclude)
		if !strings.Contains("\n"+string(cur), "\n/"+StoreDir+"/\n") {
			if err := os.MkdirAll(filepath.Dir(exclude), 0o750); err != nil {
				return "", fmt.Errorf("localfs: %w", err)
			}
			body := string(cur)
			if body != "" && !strings.HasSuffix(body, "\n") {
				body += "\n"
			}
			if err := fsx.AtomicWrite(exclude, []byte(body+"/"+StoreDir+"/\n"), 0o644); err != nil {
				return "", fmt.Errorf("localfs: %w", err)
			}
		}
	}
	return dir, nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("localfs: %w", err)
	}
	return fsx.AtomicWrite(path, append(b, '\n'), 0o640)
}

func (s *Scm) load(id string) (record, error) {
	if !prIDRE.MatchString(id) {
		return record{}, fmt.Errorf("%w: pull request %q", ports.ErrNotFound, id)
	}
	b, err := os.ReadFile(s.recordPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return record{}, fmt.Errorf("%w: pull request %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return record{}, fmt.Errorf("localfs: %w", err)
	}
	var r record
	if err := json.Unmarshal(b, &r); err != nil {
		return record{}, fmt.Errorf("localfs: pull request %s is not valid json: %w", id, err)
	}
	return r, nil
}

// all returns every record, ordered by numeric id.
func (s *Scm) all() ([]record, error) {
	files, err := filepath.Glob(filepath.Join(s.root, StoreDir, prDir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("localfs: %w", err)
	}
	ids := make([]int, 0, len(files))
	for _, f := range files {
		if n, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			ids = append(ids, n)
		}
	}
	sort.Ints(ids)
	out := make([]record, 0, len(ids))
	for _, n := range ids {
		r, err := s.load(strconv.Itoa(n))
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// withLiveHead refreshes HeadSHA from the branch, so a PR always shows the tip.
func (s *Scm) withLiveHead(ctx context.Context, r record) common.PullRequest {
	pr := r.PullRequest
	if sha, err := s.git.ResolveRef(ctx, s.root, "refs/heads/"+pr.Head); err == nil {
		pr.HeadSHA = sha
	}
	return pr
}

// ListPRs implements ports.Scm.
func (s *Scm) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.all()
	if err != nil {
		return nil, err
	}
	var out []common.PullRequest
	for _, r := range recs {
		if r.State == prOpen {
			out = append(out, s.withLiveHead(ctx, r))
		}
	}
	return out, nil
}

// GetPR implements ports.Scm.
func (s *Scm) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.load(id)
	if err != nil {
		return common.PullRequest{}, err
	}
	return s.withLiveHead(ctx, r), nil
}

// OpenPR implements ports.Scm. A missing head branch is created from base, and
// the open record of the same head and base is returned instead of a second one.
func (s *Scm) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if head == base {
		return common.PullRequest{}, fmt.Errorf("%w: head and base are both %s", ports.ErrInvalid, head)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok, err := s.git.BranchExists(ctx, s.root, base); err != nil {
		return common.PullRequest{}, err
	} else if !ok {
		return common.PullRequest{}, fmt.Errorf("%w: branch %s", ports.ErrNotFound, base)
	}
	if _, err := s.git.CreateBranchAt(ctx, s.root, head, base); err != nil {
		return common.PullRequest{}, err
	}
	recs, err := s.all()
	if err != nil {
		return common.PullRequest{}, err
	}
	next := 1
	for _, r := range recs {
		if r.State == prOpen && r.Head == head && r.Base == base {
			return s.withLiveHead(ctx, r), nil
		}
		if n, _ := strconv.Atoi(r.ID); n >= next {
			next = n + 1
		}
	}
	if _, err := s.ensureStore(ctx, prDir); err != nil {
		return common.PullRequest{}, err
	}
	id := strconv.Itoa(next)
	rec := record{PullRequest: common.PullRequest{ID: id, Title: title, Head: head, Base: base, State: prOpen}, Body: body}
	rec.URL = fileURL(s.recordPath(id))
	if err := writeJSON(s.recordPath(id), rec); err != nil {
		return common.PullRequest{}, err
	}
	return s.withLiveHead(ctx, rec), nil
}

// UpsertPRComment implements ports.Scm. The same marker rewrites its comment.
func (s *Scm) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	if strings.TrimSpace(marker) == "" {
		return "", fmt.Errorf("%w: empty comment marker", ports.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.load(prID)
	if err != nil {
		return "", err
	}
	id := ""
	for i := range r.Comments {
		if r.Comments[i].Marker == marker {
			r.Comments[i].Body = body
			id = r.Comments[i].ID
		}
	}
	if id == "" {
		id = "c" + strconv.Itoa(len(r.Comments)+1)
		r.Comments = append(r.Comments, comment{ID: id, Marker: marker, Body: body})
	}
	if _, err := s.ensureStore(ctx, prDir); err != nil {
		return "", err
	}
	return id, writeJSON(s.recordPath(prID), r)
}

// SetStatus implements ports.Scm. The status of one sha and name is overwritten.
func (s *Scm) SetStatus(ctx context.Context, sha, name, state, url, desc string) error {
	switch {
	case !states[state]:
		return fmt.Errorf("%w: status state %q", ports.ErrInvalid, state)
	case !shaHexRE.MatchString(sha):
		return fmt.Errorf("%w: status sha %q", ports.ErrInvalid, sha)
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("%w: empty status name", ports.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.ensureStore(ctx, statusDir)
	if err != nil {
		return err
	}
	file := strings.ToLower(sha) + "--" + strings.Trim(slugRE.ReplaceAllString(name, "_"), "._") + ".json"
	return writeJSON(filepath.Join(dir, file), statusRecord{SHA: strings.ToLower(sha), Name: name, State: state, URL: url, Description: desc})
}

func fileURL(path string) string { return "file://" + filepath.ToSlash(path) }
