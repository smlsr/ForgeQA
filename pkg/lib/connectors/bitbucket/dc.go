package bitbucket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const dcPageLimit = 500

// dc talks to the Bitbucket Data Center REST API 1.0.
type dc struct {
	a         *api
	root      string
	origin    string
	project   string
	repo      string
	reviewers []string
	local     func(ctx context.Context, query string) ([]common.RepoFile, error)
}

func newDC(cfg Config, secret connectors.Secret, hc *connectors.HTTPClient, local func(context.Context, string) ([]common.RepoFile, error)) (*dc, error) {
	if cfg.BaseURL == "" || cfg.ProjectKey == "" || cfg.Repo == "" {
		return nil, fmt.Errorf("%w: bitbucket_dc: baseUrl, projectKey and repo are required", ports.ErrInvalid)
	}
	origin := strings.TrimRight(cfg.BaseURL, "/")
	return &dc{
		a:         &api{hc: hc, base: origin, auth: func(r *http.Request) { authHeader(r, "", secret.Reveal()) }},
		root:      origin + "/rest/api/1.0/projects/" + url.PathEscape(cfg.ProjectKey) + "/repos/" + url.PathEscape(cfg.Repo),
		origin:    origin,
		project:   cfg.ProjectKey,
		repo:      cfg.Repo,
		reviewers: cfg.Reviewers,
		local:     local,
	}, nil
}

func (d *dc) repoName() string { return d.project + "/" + d.repo }

type dcPage[T any] struct {
	Values        []T  `json:"values"`
	IsLastPage    bool `json:"isLastPage"`
	NextPageStart int  `json:"nextPageStart"`
}

// dcAll follows start/limit paging. u carries its own query string.
func dcAll[T any](ctx context.Context, a *api, u string) ([]T, error) {
	var out []T
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	start := 0
	for page := 0; page < maxPages; page++ {
		var p dcPage[T]
		if err := a.get(ctx, u+sep+"limit="+strconv.Itoa(dcPageLimit)+"&start="+strconv.Itoa(start), &p); err != nil {
			return nil, err
		}
		out = append(out, p.Values...)
		if p.IsLastPage || p.NextPageStart <= start {
			break
		}
		start = p.NextPageStart
	}
	return out, nil
}

func (d *dc) at(ref string) string { return "at=" + url.QueryEscape(ref) }

func (d *dc) listFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	if ref == "" {
		return nil, fmt.Errorf("%w: ListFiles needs a ref", ports.ErrInvalid)
	}
	dir := strings.Trim(path, "/")
	if dir == "." {
		dir = ""
	}
	u := d.root + "/browse"
	if e := escPath(dir); e != "" {
		u += "/" + e
	}
	type entry struct {
		Path struct {
			Name string `json:"name"`
		} `json:"path"`
		Type string `json:"type"`
		Size int64  `json:"size"`
	}
	var out []common.RepoFile
	start := 0
	for page := 0; page < maxPages; page++ {
		var r struct {
			Children *dcPage[entry] `json:"children"`
		}
		if err := d.a.get(ctx, u+"?"+d.at(ref)+"&limit="+strconv.Itoa(dcPageLimit)+"&start="+strconv.Itoa(start), &r); err != nil {
			return nil, err
		}
		if r.Children == nil {
			return nil, fmt.Errorf("%w: %s is not a directory", ports.ErrInvalid, path)
		}
		for _, e := range r.Children.Values {
			p := e.Path.Name
			if dir != "" {
				p = dir + "/" + p
			}
			out = append(out, common.RepoFile{Path: p, Size: e.Size, IsDir: e.Type == "DIRECTORY"})
		}
		if r.Children.IsLastPage || r.Children.NextPageStart <= start {
			break
		}
		start = r.Children.NextPageStart
	}
	return out, nil
}

func (d *dc) getFile(ctx context.Context, ref, path string) ([]byte, error) {
	if ref == "" || escPath(path) == "" {
		return nil, fmt.Errorf("%w: GetFile needs a ref and a path", ports.ErrInvalid)
	}
	data, _, err := d.a.send(ctx, http.MethodGet, d.root+"/raw/"+escPath(path)+"?"+d.at(ref), nil, "*/*")
	return data, err
}

func (d *dc) blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if ref == "" || escPath(path) == "" {
		return nil, fmt.Errorf("%w: Blame needs a ref and a path", ports.ErrInvalid)
	}
	type span struct {
		Author struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		} `json:"author"`
		CommitHash  string `json:"commitHash"`
		CommitID    string `json:"commitId"`
		LineNumber  int    `json:"lineNumber"`
		SpannedLine int    `json:"spannedLines"`
	}
	var out []common.BlameLine
	start := 0
	u := d.root + "/browse/" + escPath(path) + "?" + d.at(ref) + "&blame=true&noContent=true&limit=5000"
	for page := 0; page < maxPages; page++ {
		var r struct {
			Blame         []span `json:"blame"`
			IsLastPage    bool   `json:"isLastPage"`
			NextPageStart int    `json:"nextPageStart"`
		}
		if err := d.a.get(ctx, u+"&start="+strconv.Itoa(start), &r); err != nil {
			return nil, err
		}
		for _, s := range r.Blame {
			author := s.Author.DisplayName
			if author == "" {
				author = s.Author.Name
			}
			commit := s.CommitHash
			if commit == "" {
				commit = s.CommitID
			}
			n := max(s.SpannedLine, 1)
			for i := 0; i < n; i++ {
				out = append(out, common.BlameLine{Line: s.LineNumber + i, Author: author, Commit: commit})
			}
		}
		if r.IsLastPage || r.NextPageStart <= start {
			break
		}
		start = r.NextPageStart
	}
	return out, nil
}

type dcChange struct {
	Path struct {
		ToString string `json:"toString"`
	} `json:"path"`
	SrcPath *struct {
		ToString string `json:"toString"`
	} `json:"srcPath"`
	Type string `json:"type"`
}

func (c dcChange) changed() common.ChangedFile {
	f := common.ChangedFile{Path: c.Path.ToString}
	switch c.Type {
	case "ADD", "COPY":
		f.Status = "added"
	case "DELETE":
		f.Status = "deleted"
	case "MOVE":
		f.Status = "renamed"
		if c.SrcPath != nil {
			f.OldPath = c.SrcPath.ToString
		}
	default:
		f.Status = "modified"
	}
	return f
}

func (d *dc) diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	q := "from=" + url.QueryEscape(base) + "&to=" + url.QueryEscape(head)
	changes, err := dcAll[dcChange](ctx, d.a, d.root+"/compare/changes?"+q)
	if err != nil {
		return common.DiffResult{}, err
	}
	patch, _, err := d.a.send(ctx, http.MethodGet, d.root+"/compare/diff?"+q, nil, "text/plain")
	if err != nil {
		return common.DiffResult{}, err
	}
	res := common.DiffResult{Patch: string(patch)}
	for _, c := range changes {
		res.Files = append(res.Files, c.changed())
	}
	return res, nil
}

type dcPR struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	CreatedDate int64  `json:"createdDate"`
	UpdatedDate int64  `json:"updatedDate"`
	Author      struct {
		User struct {
			DisplayName string `json:"displayName"`
		} `json:"user"`
	} `json:"author"`
	FromRef struct {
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

func millis(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func (p dcPR) info() prInfo {
	link := ""
	if len(p.Links.Self) > 0 {
		link = p.Links.Self[0].Href
	}
	return prInfo{
		PullRequest: common.PullRequest{
			ID:      strconv.Itoa(p.ID),
			Title:   p.Title,
			Head:    p.FromRef.DisplayID,
			Base:    p.ToRef.DisplayID,
			HeadSHA: p.FromRef.LatestCommit,
			URL:     link,
			State:   strings.ToLower(p.State),
		},
		Description: p.Description,
		Author:      p.Author.User.DisplayName,
		CreatedAt:   millis(p.CreatedDate),
		UpdatedAt:   millis(p.UpdatedDate),
	}
}

func (d *dc) listPRs(ctx context.Context) ([]prInfo, error) {
	prs, err := dcAll[dcPR](ctx, d.a, d.root+"/pull-requests?state=OPEN&order=NEWEST")
	if err != nil {
		return nil, err
	}
	out := make([]prInfo, len(prs))
	for i, p := range prs {
		out[i] = p.info()
	}
	return out, nil
}

func (d *dc) getPR(ctx context.Context, id string) (prInfo, error) {
	id, err := prPath(id)
	if err != nil {
		return prInfo{}, err
	}
	var p dcPR
	if err := d.a.get(ctx, d.root+"/pull-requests/"+id, &p); err != nil {
		return prInfo{}, err
	}
	return p.info(), nil
}

func (d *dc) prFiles(ctx context.Context, id string) ([]common.ChangedFile, error) {
	id, err := prPath(id)
	if err != nil {
		return nil, err
	}
	changes, err := dcAll[dcChange](ctx, d.a, d.root+"/pull-requests/"+id+"/changes")
	if err != nil {
		return nil, err
	}
	out := make([]common.ChangedFile, len(changes))
	for i, c := range changes {
		out[i] = c.changed()
	}
	return out, nil
}

func (d *dc) prComments(ctx context.Context, id string) ([]Comment, error) {
	id, err := prPath(id)
	if err != nil {
		return nil, err
	}
	type activity struct {
		Action  string `json:"action"`
		Comment *struct {
			ID      int    `json:"id"`
			Version int    `json:"version"`
			Text    string `json:"text"`
			Author  struct {
				DisplayName string `json:"displayName"`
			} `json:"author"`
		} `json:"comment"`
	}
	acts, err := dcAll[activity](ctx, d.a, d.root+"/pull-requests/"+id+"/activities")
	if err != nil {
		return nil, err
	}
	var out []Comment
	for _, a := range acts {
		if a.Action != "COMMENTED" || a.Comment == nil {
			continue
		}
		c := a.Comment
		out = append(out, Comment{ID: strconv.Itoa(c.ID), Author: c.Author.DisplayName, Body: c.Text, Marker: markerOf(c.Text), Version: c.Version})
	}
	return out, nil
}

func (d *dc) prCommits(ctx context.Context, id string) ([]commitInfo, error) {
	id, err := prPath(id)
	if err != nil {
		return nil, err
	}
	type commit struct {
		ID              string `json:"id"`
		AuthorTimestamp int64  `json:"authorTimestamp"`
	}
	commits, err := dcAll[commit](ctx, d.a, d.root+"/pull-requests/"+id+"/commits")
	if err != nil {
		return nil, err
	}
	out := make([]commitInfo, len(commits))
	for i, c := range commits {
		out[i] = commitInfo{SHA: c.ID, Date: millis(c.AuthorTimestamp)}
	}
	return out, nil
}

func (d *dc) addComment(ctx context.Context, prID, text string) (string, error) {
	id, err := prPath(prID)
	if err != nil {
		return "", err
	}
	var created struct {
		ID int `json:"id"`
	}
	if err := d.a.json(ctx, http.MethodPost, d.root+"/pull-requests/"+id+"/comments", map[string]string{"text": text}, &created); err != nil {
		return "", err
	}
	return strconv.Itoa(created.ID), nil
}

func (d *dc) editComment(ctx context.Context, prID string, c Comment, text string) error {
	id, err := prPath(prID)
	if err != nil {
		return err
	}
	body := map[string]any{"text": text, "version": c.Version}
	return d.a.json(ctx, http.MethodPut, d.root+"/pull-requests/"+id+"/comments/"+url.PathEscape(c.ID), body, nil)
}

// setStatus publishes through the build-status plugin API. Data Center has no
// STOPPED state: a stopped (RISK) run is FAILED with the reason in the description.
func (d *dc) setStatus(ctx context.Context, sha, state, name, link, desc string) error {
	if state == StateStopped {
		state = StateFailed
		desc = truncate("risk: "+desc, maxStatusDescription)
	}
	body := struct {
		State       string `json:"state"`
		Key         string `json:"key"`
		Name        string `json:"name"`
		URL         string `json:"url"`
		Description string `json:"description,omitempty"`
	}{State: state, Key: name, Name: name, URL: link, Description: desc}
	return d.a.json(ctx, http.MethodPost, d.origin+"/rest/build-status/1.0/commits/"+url.PathEscape(sha), body, nil)
}

func (d *dc) createBranch(ctx context.Context, name, fromRef string) error {
	type branch struct {
		DisplayID string `json:"displayId"`
	}
	existing, err := dcAll[branch](ctx, d.a, d.root+"/branches?filterText="+url.QueryEscape(name))
	if err != nil {
		return err
	}
	for _, b := range existing {
		if b.DisplayID == name {
			return nil
		}
	}
	err = d.a.json(ctx, http.MethodPost, d.root+"/branches", map[string]string{"name": name, "startPoint": fromRef}, nil)
	var he *HTTPError
	if errors.As(err, &he) && he.Status == http.StatusConflict {
		return nil
	}
	return err
}

func (d *dc) refSpec(branch string) map[string]any {
	return map[string]any{
		"id": "refs/heads/" + branch,
		"repository": map[string]any{
			"slug":    d.repo,
			"project": map[string]string{"key": d.project},
		},
	}
}

func (d *dc) openPR(ctx context.Context, head, base, title, body string) (prInfo, error) {
	q := "state=OPEN&direction=OUTGOING&at=" + url.QueryEscape("refs/heads/"+head)
	existing, err := dcAll[dcPR](ctx, d.a, d.root+"/pull-requests?"+q)
	if err != nil {
		return prInfo{}, err
	}
	for _, p := range existing {
		if p.FromRef.DisplayID == head && p.ToRef.DisplayID == base {
			return p.info(), nil
		}
	}
	req := map[string]any{
		"title":       title,
		"description": body,
		"state":       "OPEN",
		"fromRef":     d.refSpec(head),
		"toRef":       d.refSpec(base),
	}
	if len(d.reviewers) > 0 {
		rs := make([]map[string]any, len(d.reviewers))
		for i, r := range d.reviewers {
			rs[i] = map[string]any{"user": map[string]string{"name": r}}
		}
		req["reviewers"] = rs
	}
	var created dcPR
	if err := d.a.json(ctx, http.MethodPost, d.root+"/pull-requests", req, &created); err != nil {
		return prInfo{}, err
	}
	return created.info(), nil
}

// search has no server-side code search on Data Center: it greps the local clone.
func (d *dc) search(ctx context.Context, query string) ([]common.RepoFile, error) {
	return d.local(ctx, query)
}

func (d *dc) probe(ctx context.Context) error { return d.a.get(ctx, d.root, nil) }
