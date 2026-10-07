// Package github is the GitHub.com and GitHub Enterprise Server connector. It
// implements ports.Scm (connectors.ScmAdapter): repository reads, pull request
// comments upserted by marker, the forge-qa check run, branches and pull
// requests, code search, and signed webhooks. It authenticates as a GitHub App
// installation (preferred) or with a personal access token.
package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Kind is the connector kind this package registers.
const Kind = string(common.ConnectorGithub)

// maxInlineFile is the largest file the JSON contents API returns inline; a
// bigger one is fetched with the raw media type.
const maxInlineFile = 1 << 20

// Options tunes New.
type Options struct {
	// HTTP is the shared connector HTTP client. Nil builds a default one.
	HTTP *connectors.HTTPClient
	// Clock drives token expiry and rate-limit waits. Nil is the wall clock.
	Clock clock.Clock
	// WebhookSecret returns the webhook signing secret at delivery time. Nil
	// means WebhookVerify rejects every delivery.
	WebhookSecret func(ctx context.Context) (string, error)
}

// Adapter is the GitHub connector for one repository. It is safe for
// concurrent use.
type Adapter struct {
	cfg           Config
	auth          tokenSource
	http          *connectors.HTTPClient
	clock         clock.Clock
	webhookSecret func(ctx context.Context) (string, error)

	mu     sync.Mutex
	limits map[string]limitState

	checksMissing atomic.Bool
}

var (
	_ ports.Scm             = (*Adapter)(nil)
	_ connectors.Prober     = (*Adapter)(nil)
	_ connectors.ScmAdapter = (*Adapter)(nil)
)

// New builds the adapter. credential is the App private key (PEM) when cfg
// names an App and the personal access token otherwise.
func New(cfg Config, credential string, opts Options) (*Adapter, error) {
	cfg, err := cfg.normalize()
	if err != nil {
		return nil, err
	}
	if credential == "" {
		return nil, fmt.Errorf("%w: github connector has no credential (secret_ref)", ports.ErrInvalid)
	}
	if opts.HTTP == nil {
		opts.HTTP = connectors.NewHTTPClient(connectors.HTTPOptions{})
	}
	if opts.Clock == nil {
		opts.Clock = clock.Real{}
	}
	a := &Adapter{cfg: cfg, http: opts.HTTP, clock: opts.Clock, webhookSecret: opts.WebhookSecret, limits: map[string]limitState{}}
	if cfg.UsesApp() {
		src, err := newAppSource(cfg, credential, opts.HTTP, opts.Clock)
		if err != nil {
			return nil, err
		}
		a.auth = src
	} else {
		a.auth = patSource{token: credential}
	}
	return a, nil
}

// InstallationTokenMints reports how many installation tokens this adapter
// requested; it is 0 for a PAT connector.
func (a *Adapter) InstallationTokenMints() int {
	if s, ok := a.auth.(*appSource); ok {
		return s.Mints()
	}
	return 0
}

// ListFiles lists the entries under path at ref.
func (a *Adapter) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	var raw json.RawMessage
	if _, err := a.call(ctx, a.contentsRequest(ref, path, ""), &raw); err != nil {
		return nil, fmt.Errorf("github: list %q at %q: %w", path, ref, err)
	}
	var entries []contentEntry
	if len(raw) > 0 && raw[0] == '{' {
		var one contentEntry
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, err
		}
		entries = []contentEntry{one}
	} else if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	out := make([]common.RepoFile, 0, len(entries))
	for _, e := range entries {
		out = append(out, common.RepoFile{Path: e.Path, Size: e.Size, IsDir: e.Type == "dir"})
	}
	return out, nil
}

type contentEntry struct {
	Type     string `json:"type"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

func (a *Adapter) contentsRequest(ref, path, accept string) request {
	r := request{method: http.MethodGet, path: a.repoPath("/contents"), accept: accept}
	if p := escapePath(path); p != "" {
		r.path += "/" + p
	}
	if ref != "" {
		r.query = url.Values{"ref": {ref}}
	}
	return r
}

// GetFile returns the content of path at ref. A file above 1 MiB is read with
// the raw media type. A missing file returns ports.ErrNotFound.
func (a *Adapter) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	var e contentEntry
	var raw json.RawMessage
	if _, err := a.call(ctx, a.contentsRequest(ref, path, ""), &raw); err != nil {
		return nil, fmt.Errorf("github: get %q at %q: %w", path, ref, err)
	}
	if len(raw) > 0 && raw[0] == '[' {
		return nil, fmt.Errorf("%w: %q is a directory", ports.ErrInvalid, path)
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	if e.Type != "" && e.Type != "file" {
		return nil, fmt.Errorf("%w: %q is a %s", ports.ErrInvalid, path, e.Type)
	}
	if e.Encoding == "base64" && (e.Content != "" || e.Size == 0) {
		b, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(e.Content))
		if err != nil {
			return nil, fmt.Errorf("github: decode %q: %w", path, err)
		}
		return b, nil
	}
	resp, err := a.call(ctx, a.contentsRequest(ref, path, acceptRaw), nil)
	if err != nil {
		return nil, fmt.Errorf("github: get raw %q at %q: %w", path, ref, err)
	}
	return resp.body, nil
}

const blameQuery = `query($owner:String!,$name:String!,$expr:String!,$path:String!){
  repository(owner:$owner,name:$name){
    object(expression:$expr){
      ... on Commit { blame(path:$path){ ranges{ startingLine endingLine commit{ oid author{ name user{ login } } } } } }
    }
  }
}`

// Blame attributes each line of path at ref to a commit, through GraphQL.
func (a *Adapter) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if ref == "" {
		return nil, fmt.Errorf("%w: blame needs a ref", ports.ErrInvalid)
	}
	var out struct {
		Data struct {
			Repository *struct {
				Object *struct {
					Blame *struct {
						Ranges []struct {
							StartingLine int `json:"startingLine"`
							EndingLine   int `json:"endingLine"`
							Commit       struct {
								OID    string `json:"oid"`
								Author struct {
									Name string `json:"name"`
									User *struct {
										Login string `json:"login"`
									} `json:"user"`
								} `json:"author"`
							} `json:"commit"`
						} `json:"ranges"`
					} `json:"blame"`
				} `json:"object"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	body := map[string]any{"query": blameQuery, "variables": map[string]string{
		"owner": a.cfg.Owner, "name": a.cfg.Repo, "expr": ref, "path": path,
	}}
	if _, err := a.call(ctx, request{method: http.MethodPost, url: a.cfg.graphqlURL(), body: body}, &out); err != nil {
		return nil, fmt.Errorf("github: blame %q at %q: %w", path, ref, err)
	}
	repo := out.Data.Repository
	if repo == nil || repo.Object == nil || repo.Object.Blame == nil {
		for _, e := range out.Errors {
			if e.Type != "NOT_FOUND" && !strings.Contains(strings.ToLower(e.Message), "not found") {
				return nil, fmt.Errorf("github: blame %q at %q: graphql: %s", path, ref, e.Message)
			}
		}
		return nil, fmt.Errorf("%w: blame %q at %q", ports.ErrNotFound, path, ref)
	}
	var lines []common.BlameLine
	for _, r := range repo.Object.Blame.Ranges {
		author := r.Commit.Author.Name
		if author == "" && r.Commit.Author.User != nil {
			author = r.Commit.Author.User.Login
		}
		for l := r.StartingLine; l <= r.EndingLine; l++ {
			lines = append(lines, common.BlameLine{Line: l, Author: author, Commit: r.Commit.OID})
		}
	}
	return lines, nil
}

type apiFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
}

func changedFile(f apiFile) common.ChangedFile {
	c := common.ChangedFile{Path: f.Filename}
	switch f.Status {
	case "added":
		c.Status = "added"
	case "removed":
		c.Status = "deleted"
	case "renamed":
		c.Status, c.OldPath = "renamed", f.PreviousFilename
	default:
		c.Status = "modified"
	}
	return c
}

// Diff returns the unified patch and the changed paths between base and head
// (the compare API, plus its patch media type).
func (a *Adapter) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	path := a.repoPath("/compare/" + escapePath(base) + "..." + escapePath(head))
	var res common.DiffResult
	for page := 1; page <= maxPages; page++ {
		var out struct {
			Files []apiFile `json:"files"`
		}
		q := url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if _, err := a.call(ctx, request{method: http.MethodGet, path: path, query: q}, &out); err != nil {
			return common.DiffResult{}, fmt.Errorf("github: diff %q...%q: %w", base, head, err)
		}
		for _, f := range out.Files {
			res.Files = append(res.Files, changedFile(f))
		}
		if len(out.Files) < 100 {
			break
		}
	}
	patch, err := a.call(ctx, request{method: http.MethodGet, path: path, accept: acceptPatch}, nil)
	if err != nil {
		return common.DiffResult{}, fmt.Errorf("github: diff patch %q...%q: %w", base, head, err)
	}
	res.Patch = string(patch.body)
	return res, nil
}

type apiPR struct {
	Number   int        `json:"number"`
	Title    string     `json:"title"`
	State    string     `json:"state"`
	HTMLURL  string     `json:"html_url"`
	MergedAt *time.Time `json:"merged_at"`
	Head     struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

func (p apiPR) toPR() common.PullRequest {
	state := p.State
	if p.MergedAt != nil {
		state = "merged"
	}
	return common.PullRequest{ID: strconv.Itoa(p.Number), Title: p.Title, Head: p.Head.Ref, Base: p.Base.Ref, HeadSHA: p.Head.SHA, URL: p.HTMLURL, State: state}
}

func (a *Adapter) listPRs(ctx context.Context, q url.Values) ([]common.PullRequest, error) {
	var out []common.PullRequest
	err := a.pages(ctx, request{method: http.MethodGet, path: a.repoPath("/pulls"), query: q}, func(body []byte) (bool, error) {
		var page []apiPR
		if err := json.Unmarshal(body, &page); err != nil {
			return true, err
		}
		for _, p := range page {
			out = append(out, p.toPR())
		}
		return false, nil
	})
	if err != nil {
		return nil, fmt.Errorf("github: list pull requests: %w", err)
	}
	return out, nil
}

// ListPRs lists the open pull requests.
func (a *Adapter) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	return a.listPRs(ctx, url.Values{"state": {"open"}})
}

func prNumber(id string) (int, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w: %q is not a pull request number", ports.ErrInvalid, id)
	}
	return n, nil
}

// GetPR reads one pull request. An unknown id returns ports.ErrNotFound.
func (a *Adapter) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	n, err := prNumber(id)
	if err != nil {
		return common.PullRequest{}, err
	}
	var p apiPR
	if _, err := a.call(ctx, request{method: http.MethodGet, path: a.repoPath("/pulls/" + strconv.Itoa(n))}, &p); err != nil {
		return common.PullRequest{}, fmt.Errorf("github: get pull request %s: %w", id, err)
	}
	return p.toPR(), nil
}

// Probe reads the repository: it proves the credential and the repo name.
func (a *Adapter) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	var repo struct {
		FullName string `json:"full_name"`
	}
	_, err := a.call(ctx, request{method: http.MethodGet, path: a.repoPath("")}, &repo)
	switch {
	case err == nil:
		return common.ConnectorProbe{OK: true, Detail: "github " + repo.FullName}, nil
	case isStatus(err, http.StatusUnauthorized):
		return common.ConnectorProbe{Detail: "github rejected the credential (401)"}, nil
	case isStatus(err, http.StatusForbidden):
		return common.ConnectorProbe{Detail: "github denied access to the repository (403)"}, nil
	case isStatus(err, http.StatusNotFound):
		return common.ConnectorProbe{Detail: fmt.Sprintf("repository %s/%s not found or not visible to the credential (404)", a.cfg.Owner, a.cfg.Repo)}, nil
	}
	return common.ConnectorProbe{}, err
}
