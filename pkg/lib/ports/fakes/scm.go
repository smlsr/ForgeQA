package fakes

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type scmPR struct {
	pr       common.PullRequest
	comments map[string]string
	order    []string
}

// Status is a commit status the fake Scm received.
type Status struct{ SHA, Name, State, URL, Desc string }

// Scm is an in-memory repository tree with branches, pull requests and
// signed webhooks. The branch main exists and is empty until files are set.
type Scm struct {
	base
	refs     map[string]map[string][]byte
	prs      []*scmPR
	statuses []Status
	secret   string
	probe    common.ConnectorProbe
}

var _ ports.Scm = (*Scm)(nil)

// DefaultWebhookSecret is the signing secret of a new fake Scm.
const DefaultWebhookSecret = "fake-webhook-secret"

// NewScm returns a repository with an empty main branch.
func NewScm() *Scm {
	return &Scm{refs: map[string]map[string][]byte{"main": {}}, secret: DefaultWebhookSecret, probe: common.ConnectorProbe{OK: true, Detail: "fake scm"}}
}

// SetFile writes a file at ref, creating the ref when it does not exist.
func (f *Scm) SetFile(ref, path string, content []byte) *Scm {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refs[ref] == nil {
		f.refs[ref] = map[string][]byte{}
	}
	f.refs[ref][path] = append([]byte(nil), content...)
	return f
}

// WithWebhookSecret sets the secret WebhookVerify checks signatures against.
func (f *Scm) WithWebhookSecret(secret string) *Scm {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secret = secret
	return f
}

// Sign returns the X-Hub-Signature-256 value WebhookVerify accepts for body.
func (f *Scm) Sign(body []byte) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return signBody(f.secret, body)
}

func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Statuses returns every commit status published so far.
func (f *Scm) Statuses() []Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Status(nil), f.statuses...)
}

func (f *Scm) tree(ref string) (map[string][]byte, error) {
	t, ok := f.refs[ref]
	if !ok {
		return nil, fmt.Errorf("%w: ref %s", ports.ErrNotFound, ref)
	}
	return t, nil
}

func refSHA(tree map[string][]byte, ref string) string {
	h := sha256.New()
	h.Write([]byte(ref))
	paths := make([]string, 0, len(tree))
	for p := range tree {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		h.Write([]byte(p))
		h.Write(tree[p])
	}
	return hex.EncodeToString(h.Sum(nil))[:40]
}

// ListFiles implements ports.Scm: the immediate children of path at ref.
func (f *Scm) ListFiles(_ context.Context, ref, path string) ([]common.RepoFile, error) {
	unlock, err := f.begin("ListFiles", ref, path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	t, err := f.tree(ref)
	if err != nil {
		return nil, err
	}
	prefix := strings.Trim(path, "/")
	if prefix != "" {
		prefix += "/"
	}
	seen := map[string]common.RepoFile{}
	for p, c := range t {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		if name, _, nested := strings.Cut(rest, "/"); nested {
			seen[prefix+name] = common.RepoFile{Path: prefix + name, IsDir: true}
		} else {
			seen[p] = common.RepoFile{Path: p, Size: int64(len(c))}
		}
	}
	return sortedFiles(seen), nil
}

func sortedFiles(m map[string]common.RepoFile) []common.RepoFile {
	out := make([]common.RepoFile, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// GetFile implements ports.Scm.
func (f *Scm) GetFile(_ context.Context, ref, path string) ([]byte, error) {
	unlock, err := f.begin("GetFile", ref, path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	t, err := f.tree(ref)
	if err != nil {
		return nil, err
	}
	c, ok := t[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s at %s", ports.ErrNotFound, path, ref)
	}
	return append([]byte(nil), c...), nil
}

// Blame implements ports.Scm: every line is attributed to author fake at the ref's sha.
func (f *Scm) Blame(_ context.Context, ref, path string) ([]common.BlameLine, error) {
	unlock, err := f.begin("Blame", ref, path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	t, err := f.tree(ref)
	if err != nil {
		return nil, err
	}
	c, ok := t[path]
	if !ok {
		return nil, fmt.Errorf("%w: %s at %s", ports.ErrNotFound, path, ref)
	}
	sha := refSHA(t, ref)
	n := strings.Count(string(c), "\n")
	if len(c) > 0 && !strings.HasSuffix(string(c), "\n") {
		n++
	}
	out := make([]common.BlameLine, n)
	for i := range out {
		out[i] = common.BlameLine{Line: i + 1, Author: "fake", Commit: sha}
	}
	return out, nil
}

// Diff implements ports.Scm.
func (f *Scm) Diff(_ context.Context, base, head string) (common.DiffResult, error) {
	unlock, err := f.begin("Diff", base, head)
	if err != nil {
		return common.DiffResult{}, err
	}
	defer unlock()
	a, err := f.tree(base)
	if err != nil {
		return common.DiffResult{}, err
	}
	b, err := f.tree(head)
	if err != nil {
		return common.DiffResult{}, err
	}
	return diffTrees(a, b), nil
}

// diffTrees compares two path-to-content maps and writes a minimal patch.
func diffTrees(a, b map[string][]byte) common.DiffResult {
	paths := map[string]bool{}
	for p := range a {
		paths[p] = true
	}
	for p := range b {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	var d common.DiffResult
	var patch strings.Builder
	for _, p := range sorted {
		old, inA := a[p]
		cur, inB := b[p]
		switch {
		case inA && inB && string(old) == string(cur):
			continue
		case !inA:
			d.Files = append(d.Files, common.ChangedFile{Path: p, Status: "added"})
		case !inB:
			d.Files = append(d.Files, common.ChangedFile{Path: p, Status: "deleted"})
		default:
			d.Files = append(d.Files, common.ChangedFile{Path: p, Status: "modified"})
		}
		fmt.Fprintf(&patch, "--- a/%s\n+++ b/%s\n", p, p)
		for _, line := range strings.Split(strings.TrimSuffix(string(cur), "\n"), "\n") {
			if inB {
				patch.WriteString("+" + line + "\n")
			}
		}
	}
	d.Patch = patch.String()
	return d
}

// ListPRs implements ports.Scm.
func (f *Scm) ListPRs(_ context.Context) ([]common.PullRequest, error) {
	unlock, err := f.begin("ListPRs")
	if err != nil {
		return nil, err
	}
	defer unlock()
	out := make([]common.PullRequest, 0, len(f.prs))
	for _, p := range f.prs {
		out = append(out, p.pr)
	}
	return out, nil
}

func (f *Scm) pr(id string) (*scmPR, error) {
	for _, p := range f.prs {
		if p.pr.ID == id {
			return p, nil
		}
	}
	return nil, fmt.Errorf("%w: pull request %s", ports.ErrNotFound, id)
}

// GetPR implements ports.Scm.
func (f *Scm) GetPR(_ context.Context, id string) (common.PullRequest, error) {
	unlock, err := f.begin("GetPR", id)
	if err != nil {
		return common.PullRequest{}, err
	}
	defer unlock()
	p, err := f.pr(id)
	if err != nil {
		return common.PullRequest{}, err
	}
	return p.pr, nil
}

// UpsertPRComment implements ports.Scm.
func (f *Scm) UpsertPRComment(_ context.Context, prID, marker, body string) (string, error) {
	unlock, err := f.begin("UpsertPRComment", prID, marker)
	if err != nil {
		return "", err
	}
	defer unlock()
	p, err := f.pr(prID)
	if err != nil {
		return "", err
	}
	if marker == "" {
		return "", fmt.Errorf("%w: marker is required", ports.ErrInvalid)
	}
	if _, seen := p.comments[marker]; !seen {
		p.order = append(p.order, marker)
	}
	p.comments[marker] = body
	return prCommentID(prID, marker), nil
}

func prCommentID(pr, marker string) string { return "c-" + pr + "-" + marker }

// PRComment returns the body stored for a marker on a pull request.
func (f *Scm) PRComment(prID, marker string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, err := f.pr(prID)
	if err != nil {
		return "", false
	}
	b, ok := p.comments[marker]
	return b, ok
}

// SetStatus implements ports.Scm.
func (f *Scm) SetStatus(_ context.Context, sha, name, state, url, desc string) error {
	unlock, err := f.begin("SetStatus", sha, name, state)
	if err != nil {
		return err
	}
	defer unlock()
	switch state {
	case "pending", "success", "failure", "error":
	default:
		return fmt.Errorf("%w: status state %q", ports.ErrInvalid, state)
	}
	f.statuses = append(f.statuses, Status{SHA: sha, Name: name, State: state, URL: url, Desc: desc})
	return nil
}

// CreateBranch implements ports.Scm.
func (f *Scm) CreateBranch(_ context.Context, name, fromRef string) error {
	unlock, err := f.begin("CreateBranch", name, fromRef)
	if err != nil {
		return err
	}
	defer unlock()
	if _, exists := f.refs[name]; exists {
		return nil
	}
	src, err := f.tree(fromRef)
	if err != nil {
		return err
	}
	cp := make(map[string][]byte, len(src))
	for p, c := range src {
		cp[p] = c
	}
	f.refs[name] = cp
	return nil
}

// OpenPR implements ports.Scm.
func (f *Scm) OpenPR(_ context.Context, head, base, title, _ string) (common.PullRequest, error) {
	unlock, err := f.begin("OpenPR", head, base)
	if err != nil {
		return common.PullRequest{}, err
	}
	defer unlock()
	ht, err := f.tree(head)
	if err != nil {
		return common.PullRequest{}, err
	}
	if _, err := f.tree(base); err != nil {
		return common.PullRequest{}, err
	}
	for _, p := range f.prs {
		if p.pr.Head == head && p.pr.Base == base && p.pr.State == "open" {
			return p.pr, nil
		}
	}
	id := fmt.Sprint(len(f.prs) + 1)
	pr := common.PullRequest{ID: id, Title: title, Head: head, Base: base, HeadSHA: refSHA(ht, head), URL: "https://scm.fake/pull/" + id, State: "open"}
	f.prs = append(f.prs, &scmPR{pr: pr, comments: map[string]string{}})
	return pr, nil
}

// Search implements ports.Scm: files of main whose content contains query.
func (f *Scm) Search(_ context.Context, query string) ([]common.RepoFile, error) {
	unlock, err := f.begin("Search")
	if err != nil {
		return nil, err
	}
	defer unlock()
	found := map[string]common.RepoFile{}
	for p, c := range f.refs["main"] {
		if strings.Contains(string(c), query) {
			found[p] = common.RepoFile{Path: p, Size: int64(len(c))}
		}
	}
	return sortedFiles(found), nil
}

// WebhookVerify implements ports.Scm: it checks X-Hub-Signature-256 against an
// HMAC-SHA256 of the body and decodes the body as a common.ScmEvent.
func (f *Scm) WebhookVerify(_ context.Context, r *http.Request) (common.ScmEvent, error) {
	unlock, err := f.begin("WebhookVerify")
	if err != nil {
		return common.ScmEvent{}, err
	}
	defer unlock()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return common.ScmEvent{}, err
	}
	got := r.Header.Get("X-Hub-Signature-256")
	if !hmac.Equal([]byte(got), []byte(signBody(f.secret, body))) {
		return common.ScmEvent{}, fmt.Errorf("%w: webhook signature mismatch", ports.ErrInvalid)
	}
	var ev common.ScmEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return common.ScmEvent{}, fmt.Errorf("%w: webhook body: %v", ports.ErrInvalid, err)
	}
	return ev, nil
}

// Probe implements ports.Scm.
func (f *Scm) Probe(_ context.Context) (common.ConnectorProbe, error) {
	unlock, err := f.begin("Probe")
	if err != nil {
		return common.ConnectorProbe{}, err
	}
	defer unlock()
	return f.probe, nil
}
