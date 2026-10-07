package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Note is one comment on a merge request.
type Note struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	Author    string    `json:"author,omitempty"`
	System    bool      `json:"system,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// MergeRequest is a merge request with what the pipeline reads beyond
// common.PullRequest: its iid, description, changed files and notes. PullRequest
// holds the iid as ID, the source branch as Head and the head commit as HeadSHA.
type MergeRequest struct {
	common.PullRequest
	IID         int
	Description string
	Changes     []common.ChangedFile
	Notes       []Note
}

type mrJSON struct {
	IID          int       `json:"iid"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	State        string    `json:"state"`
	SourceBranch string    `json:"source_branch"`
	TargetBranch string    `json:"target_branch"`
	SHA          string    `json:"sha"`
	WebURL       string    `json:"web_url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	DiffRefs     struct {
		HeadSHA string `json:"head_sha"`
	} `json:"diff_refs"`
}

func (m mrJSON) headSHA() string {
	if m.DiffRefs.HeadSHA != "" {
		return m.DiffRefs.HeadSHA
	}
	return m.SHA
}

func (m mrJSON) pr() common.PullRequest {
	return common.PullRequest{
		ID:      strconv.Itoa(m.IID),
		Title:   m.Title,
		Head:    m.SourceBranch,
		Base:    m.TargetBranch,
		HeadSHA: m.headSHA(),
		URL:     m.WebURL,
		State:   prState(m.State),
	}
}

func prState(s string) string {
	switch s {
	case "opened", "locked":
		return "open"
	}
	return s
}

type noteJSON struct {
	ID     int    `json:"id"`
	System bool   `json:"system"`
	Body   string `json:"body"`
	Author struct {
		Username string `json:"username"`
	} `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (n noteJSON) note() Note {
	return Note{ID: strconv.Itoa(n.ID), Body: n.Body, Author: n.Author.Username, System: n.System, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt}
}

// mrIID parses a merge request id: digits, with an optional leading "!".
func mrIID(id string) (string, error) {
	s := strings.TrimPrefix(id, "!")
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return "", fmt.Errorf("%w: merge request %q", ports.ErrNotFound, id)
	}
	return strconv.Itoa(n), nil
}

// ListPRs lists the open merge requests, oldest first.
func (a *Adapter) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	mrs, err := a.listOpenMRs(ctx, url.Values{})
	if err != nil {
		return nil, err
	}
	out := make([]common.PullRequest, len(mrs))
	for i, m := range mrs {
		out[i] = m.pr()
	}
	return out, nil
}

func (a *Adapter) listOpenMRs(ctx context.Context, q url.Values) ([]mrJSON, error) {
	q.Set("state", "opened")
	q.Set("order_by", "created_at")
	q.Set("sort", "asc")
	return listAll[mrJSON](ctx, a, "list merge requests", "/merge_requests", q)
}

func (a *Adapter) getMR(ctx context.Context, iid string) (mrJSON, error) {
	var m mrJSON
	_, err := a.call(ctx, "get merge request", http.MethodGet, a.projectURL("/merge_requests/"+iid, nil), nil, &m)
	return m, err
}

// GetPR reads one merge request by iid. An unknown iid is ErrNotFound.
func (a *Adapter) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	iid, err := mrIID(id)
	if err != nil {
		return common.PullRequest{}, err
	}
	m, err := a.getMR(ctx, iid)
	if err != nil {
		return common.PullRequest{}, err
	}
	return m.pr(), nil
}

// GetMergeRequest reads a merge request with its changed files and every note.
func (a *Adapter) GetMergeRequest(ctx context.Context, id string) (MergeRequest, error) {
	iid, err := mrIID(id)
	if err != nil {
		return MergeRequest{}, err
	}
	m, err := a.getMR(ctx, iid)
	if err != nil {
		return MergeRequest{}, err
	}
	var ch struct {
		Changes []fileDiff `json:"changes"`
	}
	if _, err := a.call(ctx, "get merge request changes", http.MethodGet, a.projectURL("/merge_requests/"+iid+"/changes", nil), nil, &ch); err != nil {
		return MergeRequest{}, err
	}
	notes, err := a.listNotes(ctx, iid)
	if err != nil {
		return MergeRequest{}, err
	}
	out := MergeRequest{PullRequest: m.pr(), IID: m.IID, Description: m.Description, Notes: notes}
	for _, d := range ch.Changes {
		out.Changes = append(out.Changes, d.changed())
	}
	return out, nil
}

func (a *Adapter) listNotes(ctx context.Context, iid string) ([]Note, error) {
	raw, err := listAll[noteJSON](ctx, a, "list merge request notes", "/merge_requests/"+iid+"/notes",
		url.Values{"order_by": {"created_at"}, "sort": {"asc"}})
	if err != nil {
		return nil, err
	}
	out := make([]Note, len(raw))
	for i, n := range raw {
		out[i] = n.note()
	}
	return out, nil
}

// markerTag is the hidden tag that identifies the note a marker owns.
func markerTag(marker string) (string, error) {
	if strings.TrimSpace(marker) == "" || strings.Contains(marker, "-->") || strings.ContainsAny(marker, "\r\n") {
		return "", fmt.Errorf("%w: comment marker", ports.ErrInvalid)
	}
	return "<!-- " + marker + " -->", nil
}

// UpsertPRComment writes body as the merge request note tagged marker. The tag
// is a hidden HTML comment on the first line, so the note that carries it is
// found again and edited in place; a note that already says the same is left
// alone. The note id is returned.
func (a *Adapter) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	iid, err := mrIID(prID)
	if err != nil {
		return "", err
	}
	tag, err := markerTag(marker)
	if err != nil {
		return "", err
	}
	full := body
	if !strings.Contains(body, tag) {
		full = tag + "\n" + body
	}
	notes, err := a.listNotes(ctx, iid)
	if err != nil {
		return "", err
	}
	for _, n := range notes {
		if n.System || !strings.Contains(n.Body, tag) {
			continue
		}
		if n.Body == full {
			return n.ID, nil
		}
		var out noteJSON
		u := a.projectURL("/merge_requests/"+iid+"/notes/"+n.ID, nil)
		if _, err := a.call(ctx, "update merge request note", http.MethodPut, u, map[string]string{"body": full}, &out); err != nil {
			return "", err
		}
		return strconv.Itoa(out.ID), nil
	}
	var out noteJSON
	u := a.projectURL("/merge_requests/"+iid+"/notes", nil)
	if _, err := a.call(ctx, "create merge request note", http.MethodPost, u, map[string]string{"body": full}, &out); err != nil {
		return "", err
	}
	return strconv.Itoa(out.ID), nil
}

// CreateBranch creates name at fromRef. A branch that exists is left alone.
func (a *Adapter) CreateBranch(ctx context.Context, name, fromRef string) error {
	if name == "" || fromRef == "" {
		return fmt.Errorf("%w: a branch name and a source ref are required", ports.ErrInvalid)
	}
	_, err := a.call(ctx, "create branch", http.MethodPost, a.projectURL("/repository/branches", nil),
		map[string]string{"branch": name, "ref": fromRef}, nil)
	if ae, ok := asAPIError(err); ok && ae.status == http.StatusBadRequest {
		switch {
		case strings.Contains(ae.msg, "already exists"):
			return nil
		case strings.Contains(ae.msg, "Invalid reference name"):
			return fmt.Errorf("%w: ref %q", ports.ErrNotFound, fromRef)
		}
	}
	return err
}

// OpenPR opens a merge request from head into base, or returns the open one for
// the same pair.
func (a *Adapter) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if head == "" || base == "" || title == "" {
		return common.PullRequest{}, fmt.Errorf("%w: head, base and title are required", ports.ErrInvalid)
	}
	existing := func() (common.PullRequest, bool, error) {
		mrs, err := a.listOpenMRs(ctx, url.Values{"source_branch": {head}, "target_branch": {base}})
		if err != nil || len(mrs) == 0 {
			return common.PullRequest{}, false, err
		}
		return mrs[0].pr(), true, nil
	}
	if pr, ok, err := existing(); err != nil || ok {
		return pr, err
	}
	var m mrJSON
	_, err := a.call(ctx, "open merge request", http.MethodPost, a.projectURL("/merge_requests", nil), map[string]string{
		"source_branch": head, "target_branch": base, "title": title, "description": body,
	}, &m)
	if ae, ok := asAPIError(err); ok && ae.status == http.StatusConflict {
		if pr, found, lerr := existing(); lerr == nil && found {
			return pr, nil
		}
	}
	if err != nil {
		return common.PullRequest{}, err
	}
	return m.pr(), nil
}
