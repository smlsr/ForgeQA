package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// StatusName is the commit status context the verdict is published under.
const StatusName = "forge-qa"

const maxSearchHits = 1000

type glMR struct {
	IID          int    `json:"iid"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	State        string `json:"state"`
	SourceBranch string `json:"source_branch"`
	TargetBranch string `json:"target_branch"`
	SHA          string `json:"sha"`
	WebURL       string `json:"web_url"`
}

func (m glMR) pr() common.PullRequest {
	return common.PullRequest{
		ID:      strconv.Itoa(m.IID),
		Title:   m.Title,
		Head:    m.SourceBranch,
		Base:    m.TargetBranch,
		HeadSHA: m.SHA,
		URL:     m.WebURL,
		State:   prState(m.State),
	}
}

// prState maps GitLab's opened/closed/merged/locked to the port's open/closed/merged.
func prState(s string) string {
	switch s {
	case "opened", "locked":
		return "open"
	}
	return s
}

type glDiff struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	NewFile     bool   `json:"new_file"`
	RenamedFile bool   `json:"renamed_file"`
	DeletedFile bool   `json:"deleted_file"`
	Diff        string `json:"diff"`
}

func (d glDiff) changed() common.ChangedFile {
	f := common.ChangedFile{Path: d.NewPath, Status: "modified"}
	switch {
	case d.NewFile:
		f.Status = "added"
	case d.DeletedFile:
		f.Status = "deleted"
	case d.RenamedFile:
		f.Status = "renamed"
		f.OldPath = d.OldPath
	}
	return f
}

func (d glDiff) patch() string {
	from, to := "a/"+d.OldPath, "b/"+d.NewPath
	if d.NewFile {
		from = "/dev/null"
	}
	if d.DeletedFile {
		to = "/dev/null"
	}
	var b strings.Builder
	b.WriteString("diff --git a/" + d.OldPath + " b/" + d.NewPath + "\n")
	b.WriteString("--- " + from + "\n+++ " + to + "\n")
	b.WriteString(d.Diff)
	if d.Diff != "" && !strings.HasSuffix(d.Diff, "\n") {
		b.WriteString("\n")
	}
	return b.String()
}

func diffResult(ds []glDiff) common.DiffResult {
	var out common.DiffResult
	var patch strings.Builder
	for _, d := range ds {
		out.Files = append(out.Files, d.changed())
		patch.WriteString(d.patch())
	}
	out.Patch = patch.String()
	return out
}

func refOrHead(ref string) string {
	if ref == "" {
		return "HEAD"
	}
	return ref
}

func (a *Adapter) filePath(path string) string {
	return a.projectPath("/repository/files/", url.PathEscape(strings.TrimPrefix(path, "/")))
}

// ListFiles implements ports.Scm with the repository tree API. Directories come
// back with IsDir set; GitLab does not report sizes in a listing.
func (a *Adapter) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	if p := strings.Trim(path, "/"); p != "" {
		q.Set("path", p)
	}
	type node struct {
		Path string `json:"path"`
		Type string `json:"type"`
	}
	nodes, err := getAll[node](ctx, a, endpoint{path: a.projectPath("/repository/tree"), query: q})
	if err != nil {
		return nil, err
	}
	out := make([]common.RepoFile, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, common.RepoFile{Path: n.Path, IsDir: n.Type == "tree"})
	}
	return out, nil
}

// GetFile implements ports.Scm with the raw files API.
func (a *Adapter) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	if strings.Trim(path, "/") == "" {
		return nil, fmt.Errorf("%w: gitlab GetFile needs a path", ports.ErrInvalid)
	}
	r, err := a.do(ctx, endpoint{
		method: http.MethodGet,
		path:   a.filePath(path) + "/raw",
		query:  url.Values{"ref": {refOrHead(ref)}},
	})
	if err != nil {
		return nil, err
	}
	return r.body, nil
}

// Blame implements ports.Scm with the blame API. Each range GitLab returns is
// expanded to one entry per line.
func (a *Adapter) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	var ranges []struct {
		Commit struct {
			ID         string `json:"id"`
			AuthorName string `json:"author_name"`
		} `json:"commit"`
		Lines []string `json:"lines"`
	}
	_, err := a.getJSON(ctx, endpoint{
		path:  a.filePath(path) + "/blame",
		query: url.Values{"ref": {refOrHead(ref)}},
	}, &ranges)
	if err != nil {
		return nil, err
	}
	var out []common.BlameLine
	for _, r := range ranges {
		for range r.Lines {
			out = append(out, common.BlameLine{Line: len(out) + 1, Author: r.Commit.AuthorName, Commit: r.Commit.ID})
		}
	}
	return out, nil
}

// Diff implements ports.Scm with the compare API (merge-base semantics, like a
// merge request). The patch is rebuilt as git headers plus GitLab's hunks.
func (a *Adapter) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	var cmp struct {
		Diffs []glDiff `json:"diffs"`
	}
	_, err := a.getJSON(ctx, endpoint{
		path:  a.projectPath("/repository/compare"),
		query: url.Values{"from": {base}, "to": {head}},
	}, &cmp)
	if err != nil {
		return common.DiffResult{}, err
	}
	return diffResult(cmp.Diffs), nil
}

func (a *Adapter) listMRs(ctx context.Context, q url.Values) ([]glMR, error) {
	q.Set("state", "opened")
	return getAll[glMR](ctx, a, endpoint{path: a.projectPath("/merge_requests"), query: q})
}

// ListPRs implements ports.Scm: the project's open merge requests.
func (a *Adapter) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	mrs, err := a.listMRs(ctx, url.Values{})
	if err != nil {
		return nil, err
	}
	out := make([]common.PullRequest, 0, len(mrs))
	for _, m := range mrs {
		out = append(out, m.pr())
	}
	return out, nil
}

func iidOf(id string) (string, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return "", fmt.Errorf("%w: gitlab merge request %q", ports.ErrNotFound, id)
	}
	return strconv.Itoa(n), nil
}

func (a *Adapter) mrPath(iid string, tail string) string {
	return a.projectPath("/merge_requests/", iid, tail)
}

// GetPR implements ports.Scm: one merge request by iid. An unknown iid returns
// ports.ErrNotFound. GetMergeRequest adds the changes and the notes.
func (a *Adapter) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	m, err := a.getMR(ctx, id)
	if err != nil {
		return common.PullRequest{}, err
	}
	return m.pr(), nil
}

func (a *Adapter) getMR(ctx context.Context, id string) (glMR, error) {
	iid, err := iidOf(id)
	if err != nil {
		return glMR{}, err
	}
	var m glMR
	if _, err := a.getJSON(ctx, endpoint{path: a.mrPath(iid, "")}, &m); err != nil {
		return glMR{}, err
	}
	return m, nil
}

// Note is one merge request note. System notes (label changes, pushes) are
// included with System set.
type Note struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Body   string `json:"body"`
	System bool   `json:"system"`
}

// MergeRequest is a merge request with what a stage needs to review it.
type MergeRequest struct {
	common.PullRequest
	// IID is the project-scoped merge request number.
	IID int `json:"iid"`
	// Description is the merge request body.
	Description string `json:"description,omitempty"`
	// Changes lists the changed paths, rename aware.
	Changes []common.ChangedFile `json:"changes"`
	// Notes are the existing notes, oldest first.
	Notes []Note `json:"notes"`
}

// GetMergeRequest reads a merge request together with its changed files and its
// notes (merge request, diffs and notes endpoints).
func (a *Adapter) GetMergeRequest(ctx context.Context, id string) (MergeRequest, error) {
	m, err := a.getMR(ctx, id)
	if err != nil {
		return MergeRequest{}, err
	}
	iid := strconv.Itoa(m.IID)
	diffs, err := getAll[glDiff](ctx, a, endpoint{path: a.mrPath(iid, "/diffs")})
	if err != nil {
		return MergeRequest{}, err
	}
	notes, err := a.notes(ctx, iid)
	if err != nil {
		return MergeRequest{}, err
	}
	mr := MergeRequest{PullRequest: m.pr(), IID: m.IID, Description: m.Description, Notes: notes}
	for _, d := range diffs {
		mr.Changes = append(mr.Changes, d.changed())
	}
	return mr, nil
}

type glNote struct {
	ID     int    `json:"id"`
	Body   string `json:"body"`
	System bool   `json:"system"`
	Author struct {
		Username string `json:"username"`
	} `json:"author"`
}

func (a *Adapter) notes(ctx context.Context, iid string) ([]Note, error) {
	raw, err := getAll[glNote](ctx, a, endpoint{
		path:  a.mrPath(iid, "/notes"),
		query: url.Values{"sort": {"asc"}, "order_by": {"created_at"}},
	})
	if err != nil {
		return nil, err
	}
	out := make([]Note, 0, len(raw))
	for _, n := range raw {
		out = append(out, Note{ID: strconv.Itoa(n.ID), Author: n.Author.Username, Body: n.Body, System: n.System})
	}
	return out, nil
}

// MarkerComment is the first line of a note written by UpsertPRComment.
func MarkerComment(marker string) string { return "<!-- " + marker + " -->" }

// UpsertPRComment implements ports.Scm. The note starts with the HTML comment
// <!-- marker -->, which GitLab renders as nothing; the same marker finds that
// note again and updates it in place. It returns the note id.
func (a *Adapter) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	if strings.TrimSpace(marker) == "" {
		return "", fmt.Errorf("%w: gitlab UpsertPRComment needs a marker", ports.ErrInvalid)
	}
	iid, err := iidOf(prID)
	if err != nil {
		return "", err
	}
	tag := MarkerComment(marker)
	existing, err := a.notes(ctx, iid)
	if err != nil {
		return "", err
	}
	payload := map[string]string{"body": tag + "\n" + body}
	for _, n := range existing {
		if n.System || !strings.Contains(n.Body, tag) {
			continue
		}
		if _, err := a.do(ctx, endpoint{method: http.MethodPut, path: a.mrPath(iid, "/notes/"+n.ID), body: payload}); err != nil {
			return "", err
		}
		return n.ID, nil
	}
	r, err := a.do(ctx, endpoint{method: http.MethodPost, path: a.mrPath(iid, "/notes"), body: payload})
	if err != nil {
		return "", err
	}
	var created glNote
	if err := decode(r.body, &created); err != nil {
		return "", err
	}
	return strconv.Itoa(created.ID), nil
}

// StatusState maps a state to GitLab's commit status state. It takes the port
// states (pending, success, failure, error) and the verdict words (pass, fail,
// risk). error and risk are canceled: the run did not give a pass or a fail.
func StatusState(state string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "pending", "running":
		return strings.ToLower(strings.TrimSpace(state)), nil
	case "success", "pass", "passed":
		return "success", nil
	case "failure", "failed", "fail":
		return "failed", nil
	case "error", "canceled", "cancelled", "risk":
		return "canceled", nil
	}
	return "", fmt.Errorf("%w: gitlab status state %q", ports.ErrInvalid, state)
}

// SetStatus implements ports.Scm with the commit statuses API. An empty name is
// published as "forge-qa". A repeat of the state a commit already has is not an
// error.
func (a *Adapter) SetStatus(ctx context.Context, sha, name, state, targetURL, desc string) error {
	if strings.TrimSpace(sha) == "" {
		return fmt.Errorf("%w: gitlab SetStatus needs a commit sha", ports.ErrInvalid)
	}
	st, err := StatusState(state)
	if err != nil {
		return err
	}
	if name == "" {
		name = StatusName
	}
	body := map[string]string{"state": st, "name": name}
	if targetURL != "" {
		body["target_url"] = targetURL
	}
	if desc != "" {
		body["description"] = desc
	}
	_, err = a.do(ctx, endpoint{method: http.MethodPost, path: a.projectPath("/statuses/", url.PathEscape(sha)), body: body})
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusBadRequest && strings.Contains(ae.Message, "Cannot transition status") {
		return nil
	}
	return err
}

// CreateBranch implements ports.Scm. A branch that already exists is left as is.
func (a *Adapter) CreateBranch(ctx context.Context, name, fromRef string) error {
	if name == "" || fromRef == "" {
		return fmt.Errorf("%w: gitlab CreateBranch needs a name and a ref", ports.ErrInvalid)
	}
	_, err := a.do(ctx, endpoint{
		method: http.MethodPost,
		path:   a.projectPath("/repository/branches"),
		body:   map[string]string{"branch": name, "ref": fromRef},
	})
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusBadRequest && strings.Contains(strings.ToLower(ae.Message), "already exists") {
		return nil
	}
	return err
}

// OpenPR implements ports.Scm. An open merge request for the same source and
// target branch is returned instead of a second one.
func (a *Adapter) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if head == "" || base == "" {
		return common.PullRequest{}, fmt.Errorf("%w: gitlab OpenPR needs a head and a base branch", ports.ErrInvalid)
	}
	find := func() (common.PullRequest, bool, error) {
		mrs, err := a.listMRs(ctx, url.Values{"source_branch": {head}, "target_branch": {base}})
		if err != nil || len(mrs) == 0 {
			return common.PullRequest{}, false, err
		}
		return mrs[0].pr(), true, nil
	}
	if pr, ok, err := find(); err != nil || ok {
		return pr, err
	}
	r, err := a.do(ctx, endpoint{
		method: http.MethodPost,
		path:   a.projectPath("/merge_requests"),
		body:   map[string]string{"source_branch": head, "target_branch": base, "title": title, "description": body},
	})
	var ae *APIError
	if errors.As(err, &ae) && ae.Status == http.StatusConflict {
		if pr, ok, ferr := find(); ferr == nil && ok {
			return pr, nil
		}
	}
	if err != nil {
		return common.PullRequest{}, err
	}
	var m glMR
	if err := decode(r.body, &m); err != nil {
		return common.PullRequest{}, err
	}
	return m.pr(), nil
}

// Runner runs a command in dir and returns its standard output. The default
// runner treats exit status 1 as "no output" because ripgrep uses it for "no match".
type Runner func(ctx context.Context, dir, name string, args ...string) ([]byte, error)

func execRunner(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return nil, nil
	}
	return out, err
}

// Search implements ports.Scm. With AdvancedSearch it calls GitLab's blob
// search; otherwise it greps the local clone (CloneDir) with ripgrep. Both look
// for the literal query in the default branch.
func (a *Adapter) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("%w: gitlab Search needs a query", ports.ErrInvalid)
	}
	if a.cfg.AdvancedSearch {
		return a.searchRemote(ctx, query)
	}
	if a.cfg.CloneDir == "" {
		return nil, fmt.Errorf("%w: gitlab Search needs advancedSearch or a cloneDir", ports.ErrInvalid)
	}
	return a.searchClone(ctx, query)
}

func (a *Adapter) searchRemote(ctx context.Context, query string) ([]common.RepoFile, error) {
	type blob struct {
		Path     string `json:"path"`
		Filename string `json:"filename"`
	}
	blobs, err := getAll[blob](ctx, a, endpoint{
		path:  a.projectPath("/search"),
		query: url.Values{"scope": {"blobs"}, "search": {query}},
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []common.RepoFile
	for _, b := range blobs {
		p := b.Path
		if p == "" {
			p = b.Filename
		}
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, common.RepoFile{Path: p})
		if len(out) >= maxSearchHits {
			break
		}
	}
	return out, nil
}

func (a *Adapter) searchClone(ctx context.Context, query string) ([]common.RepoFile, error) {
	out, err := a.run(ctx, a.cfg.CloneDir, "rg", "--files-with-matches", "--null", "--fixed-strings", "--hidden", "--glob", "!.git", "-e", query, "--", ".")
	if err != nil {
		return nil, fmt.Errorf("gitlab: clone search with ripgrep: %w", err)
	}
	var files []common.RepoFile
	for _, p := range strings.Split(string(out), "\x00") {
		p = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "./")
		if p == "" {
			continue
		}
		f := common.RepoFile{Path: p}
		if st, err := os.Stat(filepath.Join(a.cfg.CloneDir, filepath.FromSlash(p))); err == nil {
			f.Size = st.Size()
		}
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) > maxSearchHits {
		files = files[:maxSearchHits]
	}
	return files, nil
}
