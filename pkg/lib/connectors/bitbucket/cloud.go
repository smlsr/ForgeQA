package bitbucket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// maxBlameCommits bounds how much file history Cloud blame walks. Lines older
// than that are attributed to the oldest commit read.
const maxBlameCommits = 50

var fullSHARe = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

// cloud talks to the Bitbucket Cloud REST API 2.0.
type cloud struct {
	a         *api
	root      string
	workspace string
	repo      string
	reviewers []string
}

func newCloud(cfg Config, secret connectors.Secret, hc *connectors.HTTPClient) (*cloud, error) {
	if cfg.Workspace == "" || cfg.Repo == "" {
		return nil, fmt.Errorf("%w: bitbucket: workspace and repo are required", ports.ErrInvalid)
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultCloudBaseURL
	}
	user := cfg.Username
	return &cloud{
		a: &api{hc: hc, base: base, auth: func(r *http.Request) {
			authHeader(r, user, secret.Reveal())
		}},
		root:      base + "/repositories/" + url.PathEscape(cfg.Workspace) + "/" + url.PathEscape(cfg.Repo),
		workspace: cfg.Workspace,
		repo:      cfg.Repo,
		reviewers: cfg.Reviewers,
	}, nil
}

func (c *cloud) repoName() string { return c.workspace + "/" + c.repo }

type cloudPage[T any] struct {
	Values []T    `json:"values"`
	Next   string `json:"next"`
}

func cloudAll[T any](ctx context.Context, a *api, first string) ([]T, error) {
	var out []T
	next := first
	for page := 0; next != "" && page < maxPages; page++ {
		var p cloudPage[T]
		if err := a.get(ctx, next, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Values...)
		next = p.Next
		if next != "" && !a.sameHost(next) {
			return nil, fmt.Errorf("%w: bitbucket: pagination points at another host", ports.ErrInvalid)
		}
	}
	return out, nil
}

func (c *cloud) src(ref, path string) string {
	return c.root + "/src/" + url.PathEscape(ref) + "/" + escPath(path)
}

func (c *cloud) listFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	if ref == "" {
		return nil, fmt.Errorf("%w: ListFiles needs a ref", ports.ErrInvalid)
	}
	dir := c.src(ref, path)
	if !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	type entry struct {
		Path string `json:"path"`
		Type string `json:"type"`
		Size int64  `json:"size"`
	}
	entries, err := cloudAll[entry](ctx, c.a, dir+"?pagelen=100")
	if err != nil {
		return nil, err
	}
	out := make([]common.RepoFile, 0, len(entries))
	for _, e := range entries {
		out = append(out, common.RepoFile{Path: e.Path, Size: e.Size, IsDir: e.Type == "commit_directory"})
	}
	return out, nil
}

func (c *cloud) getFile(ctx context.Context, ref, path string) ([]byte, error) {
	if ref == "" || escPath(path) == "" {
		return nil, fmt.Errorf("%w: GetFile needs a ref and a path", ports.ErrInvalid)
	}
	data, _, err := c.a.send(ctx, http.MethodGet, c.src(ref, path), nil, "*/*")
	return data, err
}

type cloudCommit struct {
	Hash   string `json:"hash"`
	Date   string `json:"date"`
	Author struct {
		Raw  string `json:"raw"`
		User struct {
			DisplayName string `json:"display_name"`
		} `json:"user"`
	} `json:"author"`
}

func (c cloudCommit) authorName() string {
	if n := c.Author.User.DisplayName; n != "" {
		return n
	}
	return nameOnly(c.Author.Raw)
}

// nameOnly drops the "<email>" of a git author line.
func nameOnly(raw string) string {
	if i := strings.Index(raw, "<"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

// blame reconstructs per-line authorship: Cloud has no blame endpoint, so the
// file is read at each commit of its history and the lines are followed back.
func (c *cloud) blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if ref == "" || escPath(path) == "" {
		return nil, fmt.Errorf("%w: Blame needs a ref and a path", ports.ErrInvalid)
	}
	type histEntry struct {
		Commit cloudCommit `json:"commit"`
		Path   string      `json:"path"`
	}
	var hist cloudPage[histEntry]
	u := c.root + "/filehistory/" + url.PathEscape(ref) + "/" + escPath(path) + "?pagelen=" + strconv.Itoa(maxBlameCommits)
	if err := c.a.get(ctx, u, &hist); err != nil {
		return nil, err
	}
	if len(hist.Values) == 0 {
		return nil, notFound("no history for %s at %s", path, ref)
	}
	versions := make([]fileVersion, 0, len(hist.Values))
	for _, h := range hist.Values {
		p := h.Path
		if p == "" {
			p = path
		}
		data, err := c.getFile(ctx, h.Commit.Hash, p)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) && len(versions) > 0 {
				break
			}
			return nil, err
		}
		versions = append(versions, fileVersion{commit: h.Commit.Hash, author: h.Commit.authorName(), lines: splitLines(string(data))})
	}
	return blameLines(versions), nil
}

type cloudStat struct {
	Status string `json:"status"`
	Old    *struct {
		Path string `json:"path"`
	} `json:"old"`
	New *struct {
		Path string `json:"path"`
	} `json:"new"`
}

func (s cloudStat) changed() common.ChangedFile {
	f := common.ChangedFile{}
	switch s.Status {
	case "added":
		f.Status = "added"
	case "removed":
		f.Status = "deleted"
	case "renamed":
		f.Status = "renamed"
	default:
		f.Status = "modified"
	}
	if s.New != nil {
		f.Path = s.New.Path
	}
	if s.Old != nil {
		if f.Path == "" {
			f.Path = s.Old.Path
		}
		if f.Status == "renamed" {
			f.OldPath = s.Old.Path
		}
	}
	return f
}

// diff asks for "head..base": Bitbucket Cloud reads a spec as source..destination
// and shows what the source adds over the destination, which is base to head.
func (c *cloud) diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	spec := url.PathEscape(head) + ".." + url.PathEscape(base)
	stats, err := cloudAll[cloudStat](ctx, c.a, c.root+"/diffstat/"+spec+"?pagelen=500")
	if err != nil {
		return common.DiffResult{}, err
	}
	patch, _, err := c.a.send(ctx, http.MethodGet, c.root+"/diff/"+spec, nil, "text/plain")
	if err != nil {
		return common.DiffResult{}, err
	}
	res := common.DiffResult{Patch: string(patch)}
	for _, s := range stats {
		res.Files = append(res.Files, s.changed())
	}
	return res, nil
}

type cloudPR struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	CreatedOn   string `json:"created_on"`
	UpdatedOn   string `json:"updated_on"`
	Author      struct {
		DisplayName string `json:"display_name"`
	} `json:"author"`
	Source struct {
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

func (p cloudPR) info() prInfo {
	return prInfo{
		PullRequest: common.PullRequest{
			ID:      strconv.Itoa(p.ID),
			Title:   p.Title,
			Head:    p.Source.Branch.Name,
			Base:    p.Destination.Branch.Name,
			HeadSHA: p.Source.Commit.Hash,
			URL:     p.Links.HTML.Href,
			State:   strings.ToLower(p.State),
		},
		Description: p.Description,
		Author:      p.Author.DisplayName,
		CreatedAt:   parseTime(p.CreatedOn),
		UpdatedAt:   parseTime(p.UpdatedOn),
	}
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func (c *cloud) listPRs(ctx context.Context) ([]prInfo, error) {
	prs, err := cloudAll[cloudPR](ctx, c.a, c.root+"/pullrequests?state=OPEN&sort=-updated_on&pagelen=50")
	if err != nil {
		return nil, err
	}
	out := make([]prInfo, len(prs))
	for i, p := range prs {
		out[i] = p.info()
	}
	return out, nil
}

func prPath(id string) (string, error) {
	if n, err := strconv.Atoi(id); err != nil || n <= 0 {
		return "", notFound("pull request %q", id)
	}
	return id, nil
}

func (c *cloud) getPR(ctx context.Context, id string) (prInfo, error) {
	id, err := prPath(id)
	if err != nil {
		return prInfo{}, err
	}
	var p cloudPR
	if err := c.a.get(ctx, c.root+"/pullrequests/"+id, &p); err != nil {
		return prInfo{}, err
	}
	return p.info(), nil
}

func (c *cloud) prFiles(ctx context.Context, id string) ([]common.ChangedFile, error) {
	id, err := prPath(id)
	if err != nil {
		return nil, err
	}
	stats, err := cloudAll[cloudStat](ctx, c.a, c.root+"/pullrequests/"+id+"/diffstat?pagelen=500")
	if err != nil {
		return nil, err
	}
	out := make([]common.ChangedFile, len(stats))
	for i, s := range stats {
		out[i] = s.changed()
	}
	return out, nil
}

func (c *cloud) prComments(ctx context.Context, id string) ([]Comment, error) {
	id, err := prPath(id)
	if err != nil {
		return nil, err
	}
	type comment struct {
		ID      int  `json:"id"`
		Deleted bool `json:"deleted"`
		Content struct {
			Raw string `json:"raw"`
		} `json:"content"`
		User struct {
			DisplayName string `json:"display_name"`
		} `json:"user"`
	}
	all, err := cloudAll[comment](ctx, c.a, c.root+"/pullrequests/"+id+"/comments?pagelen=100&sort=created_on")
	if err != nil {
		return nil, err
	}
	var out []Comment
	for _, m := range all {
		if m.Deleted {
			continue
		}
		out = append(out, Comment{ID: strconv.Itoa(m.ID), Author: m.User.DisplayName, Body: m.Content.Raw, Marker: markerOf(m.Content.Raw)})
	}
	return out, nil
}

func (c *cloud) prCommits(ctx context.Context, id string) ([]commitInfo, error) {
	id, err := prPath(id)
	if err != nil {
		return nil, err
	}
	commits, err := cloudAll[cloudCommit](ctx, c.a, c.root+"/pullrequests/"+id+"/commits?pagelen=50")
	if err != nil {
		return nil, err
	}
	out := make([]commitInfo, len(commits))
	for i, m := range commits {
		out[i] = commitInfo{SHA: m.Hash, Date: parseTime(m.Date)}
	}
	return out, nil
}

type cloudContent struct {
	Content struct {
		Raw string `json:"raw"`
	} `json:"content"`
}

func (c *cloud) addComment(ctx context.Context, prID, text string) (string, error) {
	id, err := prPath(prID)
	if err != nil {
		return "", err
	}
	var created struct {
		ID int `json:"id"`
	}
	body := cloudContent{}
	body.Content.Raw = text
	if err := c.a.json(ctx, http.MethodPost, c.root+"/pullrequests/"+id+"/comments", body, &created); err != nil {
		return "", err
	}
	return strconv.Itoa(created.ID), nil
}

func (c *cloud) editComment(ctx context.Context, prID string, cm Comment, text string) error {
	id, err := prPath(prID)
	if err != nil {
		return err
	}
	body := cloudContent{}
	body.Content.Raw = text
	return c.a.json(ctx, http.MethodPut, c.root+"/pullrequests/"+id+"/comments/"+url.PathEscape(cm.ID), body, nil)
}

func (c *cloud) setStatus(ctx context.Context, sha, state, name, link, desc string) error {
	body := struct {
		Key         string `json:"key"`
		State       string `json:"state"`
		Name        string `json:"name"`
		URL         string `json:"url"`
		Description string `json:"description,omitempty"`
	}{Key: name, State: state, Name: name, URL: link, Description: desc}
	return c.a.json(ctx, http.MethodPost, c.root+"/commit/"+url.PathEscape(sha)+"/statuses/build", body, nil)
}

func (c *cloud) createBranch(ctx context.Context, name, fromRef string) error {
	err := c.a.get(ctx, c.root+"/refs/branches/"+escPath(name), nil)
	if err == nil {
		return nil
	}
	if !errors.Is(err, ports.ErrNotFound) {
		return err
	}
	hash := fromRef
	if !fullSHARe.MatchString(fromRef) {
		hash, err = c.resolve(ctx, fromRef)
		if err != nil {
			return err
		}
	}
	body := map[string]any{"name": name, "target": map[string]string{"hash": hash}}
	err = c.a.json(ctx, http.MethodPost, c.root+"/refs/branches", body, nil)
	var he *HTTPError
	if errors.As(err, &he) && he.Status == http.StatusBadRequest && strings.Contains(strings.ToLower(he.Message), "already exists") {
		return nil
	}
	return err
}

// resolve turns a branch, tag or short sha into a full commit hash.
func (c *cloud) resolve(ctx context.Context, ref string) (string, error) {
	var b struct {
		Target struct {
			Hash string `json:"hash"`
		} `json:"target"`
	}
	err := c.a.get(ctx, c.root+"/refs/branches/"+escPath(ref), &b)
	if err == nil && b.Target.Hash != "" {
		return b.Target.Hash, nil
	}
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		return "", err
	}
	var m cloudCommit
	if err := c.a.get(ctx, c.root+"/commit/"+url.PathEscape(ref), &m); err != nil {
		return "", err
	}
	return m.Hash, nil
}

func (c *cloud) openPR(ctx context.Context, head, base, title, body string) (prInfo, error) {
	q := url.Values{}
	q.Set("state", "OPEN")
	q.Set("q", fmt.Sprintf(`source.branch.name=%q AND destination.branch.name=%q`, head, base))
	existing, err := cloudAll[cloudPR](ctx, c.a, c.root+"/pullrequests?"+q.Encode())
	if err != nil {
		return prInfo{}, err
	}
	for _, p := range existing {
		if p.Source.Branch.Name == head && p.Destination.Branch.Name == base {
			return p.info(), nil
		}
	}
	req := map[string]any{
		"title":       title,
		"description": body,
		"source":      map[string]any{"branch": map[string]string{"name": head}},
		"destination": map[string]any{"branch": map[string]string{"name": base}},
	}
	if len(c.reviewers) > 0 {
		rs := make([]map[string]string, len(c.reviewers))
		for i, r := range c.reviewers {
			if strings.HasPrefix(r, "{") {
				rs[i] = map[string]string{"uuid": r}
			} else {
				rs[i] = map[string]string{"account_id": r}
			}
		}
		req["reviewers"] = rs
	}
	var created cloudPR
	if err := c.a.json(ctx, http.MethodPost, c.root+"/pullrequests", req, &created); err != nil {
		return prInfo{}, err
	}
	return created.info(), nil
}

func (c *cloud) search(ctx context.Context, query string) ([]common.RepoFile, error) {
	type hit struct {
		File struct {
			Path string `json:"path"`
		} `json:"file"`
	}
	q := url.Values{}
	q.Set("search_query", "repo:"+c.repo+" "+query)
	q.Set("pagelen", "50")
	u := c.a.base + "/workspaces/" + url.PathEscape(c.workspace) + "/search/code?" + q.Encode()
	hits, err := cloudAll[hit](ctx, c.a, u)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []common.RepoFile
	for _, h := range hits {
		if h.File.Path == "" || seen[h.File.Path] {
			continue
		}
		seen[h.File.Path] = true
		out = append(out, common.RepoFile{Path: h.File.Path})
	}
	return out, nil
}

func (c *cloud) probe(ctx context.Context) error { return c.a.get(ctx, c.root, nil) }
