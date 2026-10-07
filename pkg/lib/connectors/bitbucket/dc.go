package bitbucket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DC is the Bitbucket Data Center (REST 1.0) adapter.
type DC struct {
	*client
	site string
	repo string
}

var _ Adapter = (*DC)(nil)

// NewDC builds the adapter of one Data Center repository from a connector row.
func NewDC(spec connectors.Spec, secrets ports.SecretResolver, opts ...Option) (*DC, error) {
	c, err := newClient(spec, secrets, opts)
	if err != nil {
		return nil, err
	}
	if c.cfg.BaseURL == "" || c.cfg.ProjectKey == "" || c.cfg.Repo == "" {
		return nil, fmt.Errorf("%w: bitbucket_dc needs baseUrl, projectKey and repo", ports.ErrInvalid)
	}
	site := strings.TrimRight(c.cfg.BaseURL, "/")
	return &DC{client: c, site: site, repo: site + "/rest/api/1.0/projects/" + url.PathEscape(c.cfg.ProjectKey) + "/repos/" + url.PathEscape(c.cfg.Repo)}, nil
}

type dcPage struct {
	Values        []json.RawMessage `json:"values"`
	IsLastPage    bool              `json:"isLastPage"`
	NextPageStart int               `json:"nextPageStart"`
}

// pages walks a paged collection. first may carry a query already; each returns
// false to stop early.
func (a *DC) pages(ctx context.Context, first string, each func(json.RawMessage) (bool, error)) error {
	return a.walk(ctx, first, "", each)
}

// walk is pages for a collection nested under a JSON key (browse puts it in "children").
func (a *DC) walk(ctx context.Context, first, nested string, each func(json.RawMessage) (bool, error)) error {
	sep := "?"
	if strings.Contains(first, "?") {
		sep = "&"
	}
	start := 0
	for i := 0; i < maxPages; i++ {
		u := first
		if start > 0 {
			u += sep + "start=" + strconv.Itoa(start)
		}
		data, err := a.send(ctx, http.MethodGet, u, "", nil)
		if err != nil {
			return err
		}
		var p dcPage
		if nested == "" {
			err = decode(data, &p)
		} else {
			var wrap map[string]json.RawMessage
			if err = decode(data, &wrap); err == nil {
				raw, ok := wrap[nested]
				if !ok {
					return fmt.Errorf("%w: %s is not a directory", ports.ErrInvalid, u)
				}
				err = decode(raw, &p)
			}
		}
		if err != nil {
			return err
		}
		for _, v := range p.Values {
			more, err := each(v)
			if err != nil {
				return err
			}
			if !more {
				return nil
			}
		}
		if p.IsLastPage || p.NextPageStart <= start {
			return nil
		}
		start = p.NextPageStart
	}
	return nil
}

type dcPR struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	CreatedDate int64  `json:"createdDate"`
	UpdatedDate int64  `json:"updatedDate"`
	FromRef     struct {
		DisplayID    string `json:"displayId"`
		LatestCommit string `json:"latestCommit"`
	} `json:"fromRef"`
	ToRef struct {
		DisplayID string `json:"displayId"`
	} `json:"toRef"`
	Links struct {
		Self []struct {
			Href string `json:"href"`
		} `json:"self"`
	} `json:"links"`
}

func (p dcPR) port() common.PullRequest {
	out := common.PullRequest{
		ID: strconv.Itoa(p.ID), Title: p.Title, Head: p.FromRef.DisplayID, Base: p.ToRef.DisplayID,
		HeadSHA: p.FromRef.LatestCommit, State: lowerState(p.State),
	}
	if len(p.Links.Self) > 0 {
		out.URL = p.Links.Self[0].Href
	}
	return out
}

type dcPath struct {
	ToString string `json:"toString"`
}

func at(ref string) string { return "at=" + url.QueryEscape(ref) }

// ListFiles lists the entries of a directory at ref.
func (a *DC) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	if err := validateRef("ref", ref); err != nil {
		return nil, err
	}
	dir := strings.Trim(path, "/")
	first := a.repo + "/browse/"
	if dir != "" {
		first += escapePath(dir)
	}
	first += "?" + at(ref) + "&limit=1000"
	var out []common.RepoFile
	err := a.walk(ctx, first, "children", func(raw json.RawMessage) (bool, error) {
		var e struct {
			Path dcPath `json:"path"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		full := e.Path.ToString
		if dir != "" {
			full = dir + "/" + full
		}
		out = append(out, common.RepoFile{Path: full, Size: e.Size, IsDir: e.Type == "DIRECTORY"})
		return true, nil
	})
	return out, err
}

// GetFile returns the content of path at ref.
func (a *DC) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	if err := validateRef("ref", ref); err != nil {
		return nil, err
	}
	if err := validateRef("path", path); err != nil {
		return nil, err
	}
	return a.send(ctx, http.MethodGet, a.repo+"/raw/"+escapePath(path)+"?"+at(ref), "*/*", nil)
}

// Blame attributes each line of path at ref to a commit.
func (a *DC) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if err := validateRef("ref", ref); err != nil {
		return nil, err
	}
	if err := validateRef("path", path); err != nil {
		return nil, err
	}
	u := a.repo + "/browse/" + escapePath(path) + "?" + at(ref) + "&blame=true&noContent=true&limit=10000"
	var out []common.BlameLine
	start := 0
	for i := 0; i < maxPages; i++ {
		page := u
		if start > 0 {
			page += "&start=" + strconv.Itoa(start)
		}
		var resp struct {
			Blame []struct {
				CommitID       string `json:"commitId"`
				FromLineNumber int    `json:"fromLineNumber"`
				SpannedLines   int    `json:"spannedLines"`
				Author         struct {
					Name        string `json:"name"`
					DisplayName string `json:"displayName"`
				} `json:"author"`
			} `json:"blame"`
			IsLastPage    bool `json:"isLastPage"`
			NextPageStart int  `json:"nextPageStart"`
		}
		if err := a.getJSON(ctx, page, &resp); err != nil {
			return nil, err
		}
		for _, b := range resp.Blame {
			name := b.Author.DisplayName
			if name == "" {
				name = b.Author.Name
			}
			n := b.SpannedLines
			if n < 1 {
				n = 1
			}
			for l := 0; l < n; l++ {
				out = append(out, common.BlameLine{Line: b.FromLineNumber + l, Author: name, Commit: b.CommitID})
			}
		}
		if resp.IsLastPage || resp.NextPageStart <= start {
			break
		}
		start = resp.NextPageStart
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out, nil
}

// Diff returns the patch and the changed files from base to head.
func (a *DC) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	if err := validateRef("base", base); err != nil {
		return common.DiffResult{}, err
	}
	if err := validateRef("head", head); err != nil {
		return common.DiffResult{}, err
	}
	q := "from=" + url.QueryEscape(base) + "&to=" + url.QueryEscape(head)
	patch, err := a.send(ctx, http.MethodGet, a.repo+"/compare/diff?"+q, "text/plain", nil)
	if err != nil {
		return common.DiffResult{}, err
	}
	files, err := a.changes(ctx, a.repo+"/compare/changes?"+q+"&limit=1000")
	if err != nil {
		return common.DiffResult{}, err
	}
	return common.DiffResult{Patch: string(patch), Files: files}, nil
}

func (a *DC) changes(ctx context.Context, first string) ([]common.ChangedFile, error) {
	var out []common.ChangedFile
	err := a.pages(ctx, first, func(raw json.RawMessage) (bool, error) {
		var e struct {
			Path    dcPath  `json:"path"`
			SrcPath *dcPath `json:"srcPath"`
			Type    string  `json:"type"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		f := common.ChangedFile{Path: e.Path.ToString, Status: changeStatus(e.Type)}
		if f.Status == "renamed" && e.SrcPath != nil {
			f.OldPath = e.SrcPath.ToString
		}
		out = append(out, f)
		return true, nil
	})
	return out, err
}

// ListPRs lists the open pull requests.
func (a *DC) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	var out []common.PullRequest
	err := a.pages(ctx, a.repo+"/pull-requests?state=OPEN&limit=50", func(raw json.RawMessage) (bool, error) {
		var p dcPR
		if err := decode(raw, &p); err != nil {
			return false, err
		}
		out = append(out, p.port())
		return true, nil
	})
	return out, err
}

// GetPR reads one pull request.
func (a *DC) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	n, err := prNumber(id)
	if err != nil {
		return common.PullRequest{}, err
	}
	p, err := a.pr(ctx, n)
	if err != nil {
		return common.PullRequest{}, err
	}
	return p.port(), nil
}

func (a *DC) pr(ctx context.Context, n string) (dcPR, error) {
	var p dcPR
	err := a.getJSON(ctx, a.repo+"/pull-requests/"+n, &p)
	return p, err
}

type dcComment struct {
	ID      int
	Version int
	Text    string
}

// comments calls each for the top-level comments of a pull request, from its
// activity stream. each returns false to stop.
func (a *DC) comments(ctx context.Context, n string, each func(dcComment) bool) error {
	return a.pages(ctx, a.repo+"/pull-requests/"+n+"/activities?limit=100", func(raw json.RawMessage) (bool, error) {
		var e struct {
			Action  string `json:"action"`
			Comment *struct {
				ID      int    `json:"id"`
				Version int    `json:"version"`
				Text    string `json:"text"`
			} `json:"comment"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		if e.Action != "COMMENTED" || e.Comment == nil {
			return true, nil
		}
		return each(dcComment{ID: e.Comment.ID, Version: e.Comment.Version, Text: e.Comment.Text}), nil
	})
}

// GetPRDetail reads a pull request with its changed files and forge-qa comments.
func (a *DC) GetPRDetail(ctx context.Context, id string) (PullRequestDetail, error) {
	n, err := prNumber(id)
	if err != nil {
		return PullRequestDetail{}, err
	}
	p, err := a.pr(ctx, n)
	if err != nil {
		return PullRequestDetail{}, err
	}
	d := PullRequestDetail{PullRequest: p.port(), Description: p.Description}
	if d.Files, err = a.changes(ctx, a.repo+"/pull-requests/"+n+"/changes?limit=1000"); err != nil {
		return PullRequestDetail{}, err
	}
	err = a.comments(ctx, n, func(c dcComment) bool {
		if pc, ok := parseComment(strconv.Itoa(c.ID), c.Text); ok {
			d.Comments = append(d.Comments, pc)
		}
		return true
	})
	return d, err
}

// UpsertPRComment updates the comment that starts with the marker, or adds one.
func (a *DC) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	n, err := prNumber(prID)
	if err != nil {
		return "", err
	}
	tag, err := markerTag(marker)
	if err != nil {
		return "", err
	}
	var found *dcComment
	err = a.comments(ctx, n, func(c dcComment) bool {
		if hasMarker(tag, c.Text) {
			found = &c
			return false
		}
		return true
	})
	if err != nil {
		return "", err
	}
	text := withMarker(tag, body)
	base := a.repo + "/pull-requests/" + n + "/comments"
	if found != nil {
		payload := map[string]any{"version": found.Version, "text": text}
		if err := a.sendJSON(ctx, http.MethodPut, base+"/"+strconv.Itoa(found.ID), payload, nil); err != nil {
			return "", err
		}
		return strconv.Itoa(found.ID), nil
	}
	var out struct {
		ID int `json:"id"`
	}
	if err := a.sendJSON(ctx, http.MethodPost, base, map[string]string{"text": text}, &out); err != nil {
		return "", err
	}
	return strconv.Itoa(out.ID), nil
}

// SetStatus publishes the build status of a commit. Data Center has no stopped
// state, so a stopped (risk) status goes out as failed with its description.
func (a *DC) SetStatus(ctx context.Context, sha, name, state, link, desc string) error {
	if err := validateRef("sha", sha); err != nil {
		return err
	}
	st, err := buildState(state)
	if err != nil {
		return err
	}
	if st == stateStopped {
		st = stateFailed
	}
	key := statusName(name)
	payload := map[string]string{"key": key, "name": key, "state": st, "url": link, "description": truncate(desc, maxDescription)}
	return a.sendJSON(ctx, http.MethodPost, a.site+"/rest/build-status/1.0/commits/"+url.PathEscape(sha), payload, nil)
}

func (a *DC) branchExists(ctx context.Context, name string) (bool, error) {
	var found bool
	q := "?filterText=" + url.QueryEscape(name) + "&limit=100"
	err := a.pages(ctx, a.repo+"/branches"+q, func(raw json.RawMessage) (bool, error) {
		var b struct {
			DisplayID string `json:"displayId"`
		}
		if err := decode(raw, &b); err != nil {
			return false, err
		}
		found = b.DisplayID == name
		return !found, nil
	})
	return found, err
}

// CreateBranch creates name at fromRef. An existing branch is left as is.
func (a *DC) CreateBranch(ctx context.Context, name, fromRef string) error {
	if err := validateRef("name", name); err != nil {
		return err
	}
	if err := validateRef("fromRef", fromRef); err != nil {
		return err
	}
	if ok, err := a.branchExists(ctx, name); err != nil || ok {
		return err
	}
	return a.sendJSON(ctx, http.MethodPost, a.repo+"/branches", map[string]string{"name": name, "startPoint": fromRef}, nil)
}

func (a *DC) refSpec(branch string) map[string]any {
	return map[string]any{
		"id":         "refs/heads/" + branch,
		"repository": map[string]any{"slug": a.cfg.Repo, "project": map[string]string{"key": a.cfg.ProjectKey}},
	}
}

// OpenPR opens a pull request, or returns the open one for the same pair.
func (a *DC) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if err := validateRef("head", head); err != nil {
		return common.PullRequest{}, err
	}
	if err := validateRef("base", base); err != nil {
		return common.PullRequest{}, err
	}
	var found *dcPR
	q := "?state=OPEN&direction=OUTGOING&limit=50&at=" + url.QueryEscape("refs/heads/"+head)
	err := a.pages(ctx, a.repo+"/pull-requests"+q, func(raw json.RawMessage) (bool, error) {
		var p dcPR
		if err := decode(raw, &p); err != nil {
			return false, err
		}
		if p.FromRef.DisplayID == head && p.ToRef.DisplayID == base {
			found = &p
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		return common.PullRequest{}, err
	}
	if found != nil {
		return found.port(), nil
	}
	payload := map[string]any{
		"title": title, "description": body, "state": "OPEN",
		"fromRef": a.refSpec(head), "toRef": a.refSpec(base),
	}
	if len(a.cfg.Reviewers) > 0 {
		rs := make([]map[string]any, len(a.cfg.Reviewers))
		for i, r := range a.cfg.Reviewers {
			rs[i] = map[string]any{"user": map[string]string{"name": r}}
		}
		payload["reviewers"] = rs
	}
	var p dcPR
	if err := a.sendJSON(ctx, http.MethodPost, a.repo+"/pull-requests", payload, &p); err != nil {
		return common.PullRequest{}, err
	}
	return p.port(), nil
}

// Search greps a local clone of the default branch with ripgrep: Data Center has
// no code search API.
func (a *DC) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if err := validateRef("query", query); err != nil {
		return nil, err
	}
	return a.search.search(ctx, query)
}

// Probe reads the repository to check the credentials.
func (a *DC) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	return probe(func() error { return a.getJSON(ctx, a.repo, &struct{}{}) })
}

// Poll lists the open pull requests changed since the watermark. Data Center
// orders by creation, so every open pull request is read.
func (a *DC) Poll(ctx context.Context, since time.Time) (PollResult, error) {
	res := PollResult{Watermark: since}
	var prs []dcPR
	err := a.pages(ctx, a.repo+"/pull-requests?state=OPEN&order=NEWEST&limit=50", func(raw json.RawMessage) (bool, error) {
		var p dcPR
		if err := decode(raw, &p); err != nil {
			return false, err
		}
		upd := time.UnixMilli(p.UpdatedDate).UTC()
		if !upd.After(since) {
			return true, nil
		}
		if upd.After(res.Watermark) {
			res.Watermark = upd
		}
		prs = append(prs, p)
		return true, nil
	})
	if err != nil {
		return PollResult{}, err
	}
	sort.SliceStable(prs, func(i, j int) bool { return prs[i].ID < prs[j].ID })
	for _, p := range prs {
		sha := p.FromRef.LatestCommit
		var tip struct {
			Values []struct {
				ID string `json:"id"`
			} `json:"values"`
		}
		q := a.repo + "/commits?limit=1&until=" + url.QueryEscape(p.FromRef.DisplayID)
		if err := a.getJSON(ctx, q, &tip); err == nil && len(tip.Values) > 0 && tip.Values[0].ID != "" {
			sha = tip.Values[0].ID
		} else if err != nil && !isStatus(err, http.StatusNotFound) {
			return PollResult{}, err
		}
		kind := "pr_updated"
		if time.UnixMilli(p.CreatedDate).UTC().After(since) {
			kind = "pr_opened"
		}
		res.Events = append(res.Events, Event{
			Kind: kind, Repo: a.cfg.ProjectKey + "/" + a.cfg.Repo, PRID: strconv.Itoa(p.ID), HeadSHA: sha,
			Branch: p.FromRef.DisplayID, Base: p.ToRef.DisplayID, Title: p.Title,
			TicketKey: ExtractTicketKey(a.cfg.JiraKey, p.FromRef.DisplayID, p.Title, p.Description),
		})
	}
	return res, nil
}
