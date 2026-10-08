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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
)

// StateDir is the folder inside the repository that holds the recorded
// pull requests and statuses.
const StateDir = ".forge-qa"

// ErrWebhookUnsupported is returned by WebhookVerify: a local repository has
// no host to call back, so the poller reads it instead.
var ErrWebhookUnsupported = errors.New("local_fs: webhooks are not supported, poll the repository")

var (
	numericID = regexp.MustCompile(`^[0-9]+$`)
	shaLike   = regexp.MustCompile(`^[0-9A-Za-z]{4,64}$`)
)

var validStates = map[string]bool{"pending": true, "success": true, "failure": true, "error": true}

// Adapter implements ports.Scm over one local repository. It is safe for
// concurrent use inside one process; pull request records are written
// atomically, ids are claimed with O_EXCL.
type Adapter struct {
	root  string
	git   *git.Client
	clock clock.Clock

	mu sync.Mutex
}

var _ connectors.ScmAdapter = (*Adapter)(nil)

// Option tunes New.
type Option func(*Adapter)

// WithGit sets the git client, default git.New().
func WithGit(g *git.Client) Option { return func(a *Adapter) { a.git = g } }

// WithClock sets the clock that stamps records.
func WithClock(c clock.Clock) Option { return func(a *Adapter) { a.clock = c } }

// New returns an adapter for the repository at location, a path or a file://
// URL. A location that is not the root of a git repository returns an error.
func New(ctx context.Context, location string, opts ...Option) (*Adapter, error) {
	root, err := resolve(location)
	if err != nil {
		return nil, err
	}
	a := &Adapter{root: root, git: git.New(), clock: clock.Real{}}
	for _, o := range opts {
		o(a)
	}
	if _, err := a.git.IsBare(ctx, root); err != nil {
		return nil, fmt.Errorf("local_fs: %w", err)
	}
	return a, nil
}

func resolve(location string) (string, error) {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return "", fmt.Errorf("%w: local_fs: path is empty", ports.ErrInvalid)
	}
	if strings.HasPrefix(loc, "file://") {
		u, err := url.Parse(loc)
		if err != nil || (u.Host != "" && u.Host != "localhost") || u.Path == "" {
			return "", fmt.Errorf("%w: local_fs: %q is not a file:// URL of a local path", ports.ErrInvalid, location)
		}
		loc = u.Path
	}
	abs, err := filepath.Abs(loc)
	if err != nil {
		return "", fmt.Errorf("%w: local_fs: %v", ports.ErrInvalid, err)
	}
	return abs, nil
}

type config struct {
	Path string `json:"path"`
}

// Factory builds an adapter from a connector row whose config is {"path": ...}.
func Factory(ctx context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
	var cfg config
	if err := json.Unmarshal(spec.Config, &cfg); err != nil {
		return nil, fmt.Errorf("%w: local_fs: config: %v", ports.ErrInvalid, err)
	}
	return New(ctx, cfg.Path)
}

// Registration binds the local_fs connector kind to Factory.
func Registration() connectors.Registration {
	return connectors.Registration{Kind: string(common.ConnectorLocalFs), Scm: Factory}
}

// ListFiles implements ports.Scm.
func (a *Adapter) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	return a.git.ListTree(ctx, a.root, ref, path)
}

// GetFile implements ports.Scm.
func (a *Adapter) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	return a.git.ShowFile(ctx, a.root, ref, path)
}

// Blame implements ports.Scm.
func (a *Adapter) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	return a.git.Blame(ctx, a.root, ref, path)
}

// Diff implements ports.Scm.
func (a *Adapter) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	return a.git.Diff(ctx, a.root, base, head)
}

// Search implements ports.Scm: a case-insensitive literal search of the text
// files at HEAD. An empty repository has no matches.
func (a *Adapter) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	files, err := a.git.Grep(ctx, a.root, "HEAD", query)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	return files, err
}

// CreateBranch implements ports.Scm. An existing branch is left as it is.
func (a *Adapter) CreateBranch(ctx context.Context, name, fromRef string) error {
	_, err := a.git.EnsureBranch(ctx, a.root, name, fromRef)
	return err
}

// WebhookVerify implements ports.Scm. A local repository has no webhooks.
func (a *Adapter) WebhookVerify(context.Context, *http.Request) (common.ScmEvent, error) {
	return common.ScmEvent{}, ErrWebhookUnsupported
}

// Probe implements ports.Scm: it opens the repository.
func (a *Adapter) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	start := a.clock.Now()
	if _, err := a.git.IsBare(ctx, a.root); err != nil {
		return common.ConnectorProbe{OK: false, Detail: err.Error()}, nil
	}
	return common.ConnectorProbe{OK: true, Detail: "repository " + filepath.Base(a.root), LatencyMs: a.clock.Now().Sub(start).Milliseconds()}, nil
}

type commentRecord struct {
	ID        string    `json:"id"`
	Marker    string    `json:"marker,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type prRecord struct {
	common.PullRequest
	Body      string          `json:"body,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	Comments  []commentRecord `json:"comments"`
}

type statusRecord struct {
	SHA         string    `json:"sha"`
	Name        string    `json:"name"`
	State       string    `json:"state"`
	URL         string    `json:"url,omitempty"`
	Description string    `json:"description,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (a *Adapter) prDir() string { return filepath.Join(a.root, StateDir, "prs") }

func (a *Adapter) ensureState(sub string) (string, error) {
	dir := filepath.Join(a.root, StateDir, sub)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("local_fs: %w", err)
	}
	a.excludeState()
	return dir, nil
}

// excludeState keeps .forge-qa/ out of git status in a non-bare repository.
func (a *Adapter) excludeState() {
	info := filepath.Join(a.root, ".git", "info")
	if fi, err := os.Stat(filepath.Join(a.root, ".git")); err != nil || !fi.IsDir() {
		return
	}
	file := filepath.Join(info, "exclude")
	line := StateDir + "/"
	if b, err := os.ReadFile(file); err == nil && containsLine(string(b), line) {
		return
	}
	if err := os.MkdirAll(info, 0o750); err != nil {
		return
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.WriteString(line + "\n")
}

func containsLine(s, line string) bool {
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

func (a *Adapter) prPath(id string) string { return filepath.Join(a.prDir(), id+".json") }

func (a *Adapter) readPR(id string) (prRecord, error) {
	if !numericID.MatchString(id) {
		return prRecord{}, fmt.Errorf("%w: local_fs: pull request %s", ports.ErrNotFound, id)
	}
	b, err := os.ReadFile(a.prPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return prRecord{}, fmt.Errorf("%w: local_fs: pull request %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return prRecord{}, fmt.Errorf("local_fs: %w", err)
	}
	var rec prRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return prRecord{}, fmt.Errorf("local_fs: pull request %s is corrupt: %w", id, err)
	}
	return rec, nil
}

func (a *Adapter) writePR(rec prRecord) error {
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return fsx.AtomicWrite(a.prPath(rec.ID), append(b, '\n'), 0o600)
}

func (a *Adapter) listPRRecords() ([]prRecord, error) {
	entries, err := os.ReadDir(a.prDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("local_fs: %w", err)
	}
	var out []prRecord
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !numericID.MatchString(id) {
			continue
		}
		rec, err := a.readPR(id)
		if err != nil {
			continue
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool {
		x, _ := strconv.Atoi(out[i].ID)
		y, _ := strconv.Atoi(out[j].ID)
		return x < y
	})
	return out, nil
}

func (a *Adapter) live(ctx context.Context, rec prRecord) common.PullRequest {
	pr := rec.PullRequest
	if sha, err := a.git.RevParse(ctx, a.root, pr.Head); err == nil {
		pr.HeadSHA = sha
	}
	return pr
}

// ListPRs implements ports.Scm: the open pull requests, oldest first.
func (a *Adapter) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	recs, err := a.listPRRecords()
	if err != nil {
		return nil, err
	}
	var out []common.PullRequest
	for _, r := range recs {
		if r.State == "open" {
			out = append(out, a.live(ctx, r))
		}
	}
	return out, nil
}

// GetPR implements ports.Scm.
func (a *Adapter) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec, err := a.readPR(id)
	if err != nil {
		return common.PullRequest{}, err
	}
	return a.live(ctx, rec), nil
}

// OpenPR implements ports.Scm. A head branch that does not exist is created at
// base. The record is .forge-qa/prs/<id>.json.
func (a *Adapter) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if head == "" || base == "" || head == base {
		return common.PullRequest{}, fmt.Errorf("%w: local_fs: a pull request needs different head and base branches", ports.ErrInvalid)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.git.HasBranch(ctx, a.root, base) {
		return common.PullRequest{}, fmt.Errorf("%w: local_fs: base branch %s", ports.ErrNotFound, base)
	}
	recs, err := a.listPRRecords()
	if err != nil {
		return common.PullRequest{}, err
	}
	for _, r := range recs {
		if r.State == "open" && r.Head == head && r.Base == base {
			return a.live(ctx, r), nil
		}
	}
	if _, err := a.git.EnsureBranch(ctx, a.root, head, base); err != nil {
		return common.PullRequest{}, err
	}
	sha, err := a.git.RevParse(ctx, a.root, head)
	if err != nil {
		return common.PullRequest{}, err
	}
	if _, err := a.ensureState("prs"); err != nil {
		return common.PullRequest{}, err
	}
	next := 1
	if n := len(recs); n > 0 {
		next, _ = strconv.Atoi(recs[n-1].ID)
		next++
	}
	for ; ; next++ {
		id := strconv.Itoa(next)
		f, err := os.OpenFile(a.prPath(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return common.PullRequest{}, fmt.Errorf("local_fs: %w", err)
		}
		_ = f.Close()
		rec := prRecord{
			PullRequest: common.PullRequest{ID: id, Title: title, Head: head, Base: base, HeadSHA: sha, State: "open", URL: "file://" + filepath.ToSlash(a.prPath(id))},
			Body:        body,
			CreatedAt:   a.clock.Now().UTC(),
			Comments:    []commentRecord{},
		}
		if err := a.writePR(rec); err != nil {
			_ = os.Remove(a.prPath(id))
			return common.PullRequest{}, fmt.Errorf("local_fs: %w", err)
		}
		return rec.PullRequest, nil
	}
}

// UpsertPRComment implements ports.Scm. A comment with a marker is created
// once; the same marker later replaces its body and keeps its id.
func (a *Adapter) UpsertPRComment(_ context.Context, prID, marker, body string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec, err := a.readPR(prID)
	if err != nil {
		return "", err
	}
	now := a.clock.Now().UTC()
	if marker != "" {
		for i := range rec.Comments {
			if rec.Comments[i].Marker == marker {
				rec.Comments[i].Body, rec.Comments[i].UpdatedAt = body, now
				return rec.Comments[i].ID, a.writePR(rec)
			}
		}
	}
	id := "c" + strconv.Itoa(len(rec.Comments)+1)
	rec.Comments = append(rec.Comments, commentRecord{ID: id, Marker: marker, Body: body, CreatedAt: now, UpdatedAt: now})
	return id, a.writePR(rec)
}

// SetStatus implements ports.Scm: it records the status in
// .forge-qa/statuses/<sha>/<name>.json, replacing the previous one of that name.
func (a *Adapter) SetStatus(_ context.Context, sha, name, state, statusURL, desc string) error {
	if !shaLike.MatchString(sha) {
		return fmt.Errorf("%w: local_fs: %q is not a commit sha", ports.ErrInvalid, sha)
	}
	if name == "" {
		return fmt.Errorf("%w: local_fs: status name is empty", ports.ErrInvalid)
	}
	if !validStates[state] {
		return fmt.Errorf("%w: local_fs: status state %q", ports.ErrInvalid, state)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	dir, err := a.ensureState(filepath.Join("statuses", sha))
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(statusRecord{SHA: sha, Name: name, State: state, URL: statusURL, Description: desc, UpdatedAt: a.clock.Now().UTC()}, "", "  ")
	if err != nil {
		return err
	}
	return fsx.AtomicWrite(filepath.Join(dir, url.PathEscape(name)+".json"), append(b, '\n'), 0o600)
}
