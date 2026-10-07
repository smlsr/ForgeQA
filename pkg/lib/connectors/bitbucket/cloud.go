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

// Cloud is the Bitbucket Cloud (REST 2.0) adapter.
type Cloud struct {
	*client
	api  string
	repo string
}

var _ Adapter = (*Cloud)(nil)

// NewCloud builds the adapter of one Cloud repository from a connector row.
func NewCloud(spec connectors.Spec, secrets ports.SecretResolver, opts ...Option) (*Cloud, error) {
	c, err := newClient(spec, secrets, opts)
	if err != nil {
		return nil, err
	}
	if c.cfg.Workspace == "" || c.cfg.Repo == "" {
		return nil, fmt.Errorf("%w: bitbucket needs workspace and repo", ports.ErrInvalid)
	}
	api := strings.TrimRight(c.cfg.BaseURL, "/")
	if api == "" {
		api = DefaultCloudAPI
	}
	return &Cloud{client: c, api: api, repo: api + "/repositories/" + url.PathEscape(c.cfg.Workspace) + "/" + url.PathEscape(c.cfg.Repo)}, nil
}

type cloudPage struct {
	Values []json.RawMessage `json:"values"`
	Next   string            `json:"next"`
}

// pages walks a paged collection and calls each for every value. each returns
// false to stop early.
func (a *Cloud) pages(ctx context.Context, first string, each func(json.RawMessage) (bool, error)) error {
	next := first
	for i := 0; next != "" && i < maxPages; i++ {
		if err := sameHost(a.api, next); err != nil {
			return err
		}
		var p cloudPage
		if err := a.getJSON(ctx, next, &p); err != nil {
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
		next = p.Next
	}
	return nil
}

type cloudPR struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	CreatedOn   string `json:"created_on"`
	UpdatedOn   string `json:"updated_on"`
	Source      struct {
		Branch struct {
			Name string `json:"name"`
		} `json:"branch"`
		Commit struct {
			Hash string `json:"hash"`
		} `json:"commit"`
	} `json:"source"`
	Destination struct {
		Branch struct {
			Name string `json:"name"`
		} `json:"branch"`
	} `json:"destination"`
	Links struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
	} `json:"links"`
}

func (p cloudPR) port() common.PullRequest {
	return common.PullRequest{
		ID: strconv.Itoa(p.ID), Title: p.Title, Head: p.Source.Branch.Name, Base: p.Destination.Branch.Name,
		HeadSHA: p.Source.Commit.Hash, URL: p.Links.HTML.Href, State: lowerState(p.State),
	}
}

func srcURL(base, ref, path string) string {
	u := base + "/src/" + escapePath(ref) + "/"
	if p := escapePath(path); p != "" {
		u += p
	}
	return u
}

// ListFiles lists the entries of a directory at ref.
func (a *Cloud) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	if err := validateRef("ref", ref); err != nil {
		return nil, err
	}
	first := srcURL(a.repo, ref, path)
	if !strings.HasSuffix(first, "/") {
		first += "/"
	}
	first += "?pagelen=100"
	var out []common.RepoFile
	err := a.pages(ctx, first, func(raw json.RawMessage) (bool, error) {
		var e struct {
			Type string `json:"type"`
			Path string `json:"path"`
			Size int64  `json:"size"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		out = append(out, common.RepoFile{Path: strings.TrimSuffix(e.Path, "/"), Size: e.Size, IsDir: e.Type == "commit_directory"})
		return true, nil
	})
	return out, err
}

// GetFile returns the content of path at ref.
func (a *Cloud) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	if err := validateRef("ref", ref); err != nil {
		return nil, err
	}
	if err := validateRef("path", path); err != nil {
		return nil, err
	}
	return a.send(ctx, http.MethodGet, srcURL(a.repo, ref, path), "*/*", nil)
}

type cloudCommitAuthor struct {
	Raw  string `json:"raw"`
	User struct {
		DisplayName string `json:"display_name"`
	} `json:"user"`
}

func (c cloudCommitAuthor) name() string {
	if c.User.DisplayName != "" {
		return c.User.DisplayName
	}
	raw := c.Raw
	if i := strings.Index(raw, "<"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

// Blame attributes each line of path at ref to the commit that last changed it.
// Cloud 2.0 has no blame endpoint, so the attribution walks the file history
// newest first and diffs each revision with the one before it.
func (a *Cloud) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if err := validateRef("ref", ref); err != nil {
		return nil, err
	}
	type rev struct{ hash, path, author string }
	var revs []rev
	first := a.repo + "/filehistory/" + escapePath(ref) + "/" + escapePath(path) + "?pagelen=100"
	err := a.pages(ctx, first, func(raw json.RawMessage) (bool, error) {
		var e struct {
			Path   string `json:"path"`
			Commit struct {
				Hash   string            `json:"hash"`
				Author cloudCommitAuthor `json:"author"`
			} `json:"commit"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		p := e.Path
		if p == "" {
			p = path
		}
		revs = append(revs, rev{hash: e.Commit.Hash, path: p, author: e.Commit.Author.name()})
		return len(revs) < maxBlameCommits, nil
	})
	if err != nil {
		return nil, err
	}
	if len(revs) == 0 {
		return nil, fmt.Errorf("%w: no history for %s at %s", ports.ErrNotFound, path, ref)
	}
	contents := make([][]string, len(revs))
	for i, r := range revs {
		b, err := a.GetFile(ctx, r.hash, r.path)
		if err != nil {
			return nil, err
		}
		contents[i] = splitLines(string(b))
	}
	owners := blameOwners(contents)
	out := make([]common.BlameLine, len(owners))
	for i, o := range owners {
		out[i] = common.BlameLine{Line: i + 1, Author: revs[o].author, Commit: revs[o].hash}
	}
	return out, nil
}

// Diff returns the patch and the changed files from base to head. Cloud reads
// "a..b" as the changes of a that b lacks, so head comes first.
func (a *Cloud) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	if err := validateRef("base", base); err != nil {
		return common.DiffResult{}, err
	}
	if err := validateRef("head", head); err != nil {
		return common.DiffResult{}, err
	}
	spec := url.PathEscape(head) + ".." + url.PathEscape(base)
	patch, err := a.send(ctx, http.MethodGet, a.repo+"/diff/"+spec, "text/plain", nil)
	if err != nil {
		return common.DiffResult{}, err
	}
	files, err := a.diffstat(ctx, a.repo+"/diffstat/"+spec+"?pagelen=100")
	if err != nil {
		return common.DiffResult{}, err
	}
	return common.DiffResult{Patch: string(patch), Files: files}, nil
}

func (a *Cloud) diffstat(ctx context.Context, first string) ([]common.ChangedFile, error) {
	var out []common.ChangedFile
	err := a.pages(ctx, first, func(raw json.RawMessage) (bool, error) {
		var e struct {
			Status string `json:"status"`
			Old    *struct {
				Path string `json:"path"`
			} `json:"old"`
			New *struct {
				Path string `json:"path"`
			} `json:"new"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		f := common.ChangedFile{Status: changeStatus(e.Status)}
		switch {
		case e.New != nil:
			f.Path = e.New.Path
			if e.Old != nil && e.Old.Path != e.New.Path {
				f.OldPath = e.Old.Path
				f.Status = "renamed"
			}
		case e.Old != nil:
			f.Path = e.Old.Path
		}
		out = append(out, f)
		return true, nil
	})
	return out, err
}

// ListPRs lists the open pull requests.
func (a *Cloud) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	var out []common.PullRequest
	err := a.pages(ctx, a.repo+"/pullrequests?state=OPEN&pagelen=50", func(raw json.RawMessage) (bool, error) {
		var p cloudPR
		if err := decode(raw, &p); err != nil {
			return false, err
		}
		out = append(out, p.port())
		return true, nil
	})
	return out, err
}

// GetPR reads one pull request.
func (a *Cloud) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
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

func (a *Cloud) pr(ctx context.Context, n string) (cloudPR, error) {
	var p cloudPR
	err := a.getJSON(ctx, a.repo+"/pullrequests/"+n, &p)
	return p, err
}

type cloudComment struct {
	ID      int  `json:"id"`
	Deleted bool `json:"deleted"`
	Content struct {
		Raw string `json:"raw"`
	} `json:"content"`
}

func (a *Cloud) comments(ctx context.Context, n string, each func(cloudComment) bool) error {
	return a.pages(ctx, a.repo+"/pullrequests/"+n+"/comments?pagelen=100", func(raw json.RawMessage) (bool, error) {
		var c cloudComment
		if err := decode(raw, &c); err != nil {
			return false, err
		}
		if c.Deleted {
			return true, nil
		}
		return each(c), nil
	})
}

// GetPRDetail reads a pull request with its changed files and forge-qa comments.
func (a *Cloud) GetPRDetail(ctx context.Context, id string) (PullRequestDetail, error) {
	n, err := prNumber(id)
	if err != nil {
		return PullRequestDetail{}, err
	}
	p, err := a.pr(ctx, n)
	if err != nil {
		return PullRequestDetail{}, err
	}
	d := PullRequestDetail{PullRequest: p.port(), Description: p.Description}
	if d.Files, err = a.diffstat(ctx, a.repo+"/pullrequests/"+n+"/diffstat?pagelen=100"); err != nil {
		return PullRequestDetail{}, err
	}
	err = a.comments(ctx, n, func(c cloudComment) bool {
		if pc, ok := parseComment(strconv.Itoa(c.ID), c.Content.Raw); ok {
			d.Comments = append(d.Comments, pc)
		}
		return true
	})
	return d, err
}

// UpsertPRComment updates the comment that starts with the marker, or adds one.
func (a *Cloud) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	n, err := prNumber(prID)
	if err != nil {
		return "", err
	}
	tag, err := markerTag(marker)
	if err != nil {
		return "", err
	}
	var existing string
	err = a.comments(ctx, n, func(c cloudComment) bool {
		if hasMarker(tag, c.Content.Raw) {
			existing = strconv.Itoa(c.ID)
			return false
		}
		return true
	})
	if err != nil {
		return "", err
	}
	payload := map[string]any{"content": map[string]string{"raw": withMarker(tag, body)}}
	method, target := http.MethodPost, a.repo+"/pullrequests/"+n+"/comments"
	if existing != "" {
		method, target = http.MethodPut, target+"/"+existing
	}
	var out struct {
		ID int `json:"id"`
	}
	if err := a.sendJSON(ctx, method, target, payload, &out); err != nil {
		return "", err
	}
	if existing != "" {
		return existing, nil
	}
	return strconv.Itoa(out.ID), nil
}

// SetStatus publishes the build status of a commit. Posting the same key again
// replaces the earlier status.
func (a *Cloud) SetStatus(ctx context.Context, sha, name, state, link, desc string) error {
	if err := validateRef("sha", sha); err != nil {
		return err
	}
	st, err := buildState(state)
	if err != nil {
		return err
	}
	key := statusName(name)
	payload := map[string]string{"key": key, "name": key, "state": st, "url": link, "description": truncate(desc, maxDescription)}
	return a.sendJSON(ctx, http.MethodPost, a.repo+"/commit/"+url.PathEscape(sha)+"/statuses/build", payload, nil)
}

func (a *Cloud) branchExists(ctx context.Context, name string) (string, bool, error) {
	var b struct {
		Target struct {
			Hash string `json:"hash"`
		} `json:"target"`
	}
	err := a.getJSON(ctx, a.repo+"/refs/branches/"+escapePath(name), &b)
	if isStatus(err, http.StatusNotFound) {
		return "", false, nil
	}
	return b.Target.Hash, err == nil, err
}

// CreateBranch creates name at fromRef. An existing branch is left as is.
func (a *Cloud) CreateBranch(ctx context.Context, name, fromRef string) error {
	if err := validateRef("name", name); err != nil {
		return err
	}
	if err := validateRef("fromRef", fromRef); err != nil {
		return err
	}
	if _, ok, err := a.branchExists(ctx, name); err != nil || ok {
		return err
	}
	hash := fromRef
	if h, ok, err := a.branchExists(ctx, fromRef); err != nil {
		return err
	} else if ok {
		hash = h
	}
	payload := map[string]any{"name": name, "target": map[string]string{"hash": hash}}
	err := a.sendJSON(ctx, http.MethodPost, a.repo+"/refs/branches", payload, nil)
	if isStatus(err, http.StatusBadRequest) || isStatus(err, http.StatusConflict) {
		if _, ok, e := a.branchExists(ctx, name); e == nil && ok {
			return nil
		}
	}
	return err
}

// OpenPR opens a pull request, or returns the open one for the same pair.
func (a *Cloud) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if err := validateRef("head", head); err != nil {
		return common.PullRequest{}, err
	}
	if err := validateRef("base", base); err != nil {
		return common.PullRequest{}, err
	}
	var found *cloudPR
	q := url.Values{"state": {"OPEN"}, "pagelen": {"50"}, "q": {`source.branch.name="` + head + `" AND destination.branch.name="` + base + `"`}}
	err := a.pages(ctx, a.repo+"/pullrequests?"+q.Encode(), func(raw json.RawMessage) (bool, error) {
		var p cloudPR
		if err := decode(raw, &p); err != nil {
			return false, err
		}
		if p.Source.Branch.Name == head && p.Destination.Branch.Name == base {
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
		"title":       title,
		"description": body,
		"source":      map[string]any{"branch": map[string]string{"name": head}},
		"destination": map[string]any{"branch": map[string]string{"name": base}},
	}
	if len(a.cfg.Reviewers) > 0 {
		rs := make([]map[string]string, len(a.cfg.Reviewers))
		for i, r := range a.cfg.Reviewers {
			rs[i] = map[string]string{"uuid": r}
		}
		payload["reviewers"] = rs
	}
	var p cloudPR
	if err := a.sendJSON(ctx, http.MethodPost, a.repo+"/pullrequests", payload, &p); err != nil {
		return common.PullRequest{}, err
	}
	return p.port(), nil
}

// Search runs the workspace code search restricted to this repository.
func (a *Cloud) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if err := validateRef("query", query); err != nil {
		return nil, err
	}
	q := url.Values{"search_query": {query + " repo:" + a.cfg.Repo}, "pagelen": {"50"}}
	first := a.api + "/workspaces/" + url.PathEscape(a.cfg.Workspace) + "/search/code?" + q.Encode()
	seen := map[string]bool{}
	var out []common.RepoFile
	err := a.pages(ctx, first, func(raw json.RawMessage) (bool, error) {
		var e struct {
			File struct {
				Path string `json:"path"`
			} `json:"file"`
		}
		if err := decode(raw, &e); err != nil {
			return false, err
		}
		if e.File.Path != "" && !seen[e.File.Path] {
			seen[e.File.Path] = true
			out = append(out, common.RepoFile{Path: e.File.Path})
		}
		return true, nil
	})
	return out, err
}

// Probe reads the repository to check the credentials.
func (a *Cloud) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	return probe(func() error { return a.getJSON(ctx, a.repo, &struct{}{}) })
}

func probe(read func() error) (common.ConnectorProbe, error) {
	start := time.Now()
	err := read()
	switch {
	case err == nil:
		return common.ConnectorProbe{OK: true, Detail: "repository readable", LatencyMs: time.Since(start).Milliseconds()}, nil
	case isStatus(err, http.StatusUnauthorized), isStatus(err, http.StatusForbidden):
		return common.ConnectorProbe{OK: false, Detail: "authentication failed or repository not readable"}, nil
	case isStatus(err, http.StatusNotFound):
		return common.ConnectorProbe{OK: false, Detail: "repository not found"}, nil
	}
	return common.ConnectorProbe{}, err
}

// Poll lists the open pull requests changed since the watermark.
func (a *Cloud) Poll(ctx context.Context, since time.Time) (PollResult, error) {
	res := PollResult{Watermark: since}
	var prs []cloudPR
	err := a.pages(ctx, a.repo+"/pullrequests?state=OPEN&sort=-updated_on&pagelen=50", func(raw json.RawMessage) (bool, error) {
		var p cloudPR
		if err := decode(raw, &p); err != nil {
			return false, err
		}
		upd, err := time.Parse(time.RFC3339Nano, p.UpdatedOn)
		if err != nil {
			return false, fmt.Errorf("bitbucket: pull request %d has no updated_on", p.ID)
		}
		if !upd.After(since) {
			return false, nil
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
		sha := p.Source.Commit.Hash
		var tip struct {
			Values []struct {
				Hash string `json:"hash"`
			} `json:"values"`
		}
		q := a.repo + "/commits/" + escapePath(p.Source.Branch.Name) + "?pagelen=1"
		if err := a.getJSON(ctx, q, &tip); err == nil && len(tip.Values) > 0 && tip.Values[0].Hash != "" {
			sha = tip.Values[0].Hash
		} else if err != nil && !isStatus(err, http.StatusNotFound) {
			return PollResult{}, err
		}
		kind := "pr_updated"
		if c, err := time.Parse(time.RFC3339Nano, p.CreatedOn); err == nil && c.After(since) {
			kind = "pr_opened"
		}
		res.Events = append(res.Events, Event{
			Kind: kind, Repo: a.cfg.Workspace + "/" + a.cfg.Repo, PRID: strconv.Itoa(p.ID), HeadSHA: sha,
			Branch: p.Source.Branch.Name, Base: p.Destination.Branch.Name, Title: p.Title,
			TicketKey: ExtractTicketKey(a.cfg.JiraKey, p.Source.Branch.Name, p.Title, p.Description),
		})
	}
	return res, nil
}
