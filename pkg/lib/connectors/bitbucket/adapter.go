package bitbucket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Default Cloud API root.
const DefaultCloudBaseURL = "https://api.bitbucket.org/2.0"

// StatusKey is the build status key FORGE-QA publishes on every commit.
const StatusKey = "forge-qa"

// Native build status states.
const (
	StateSuccessful = "SUCCESSFUL"
	StateFailed     = "FAILED"
	StateInProgress = "INPROGRESS"
	StateStopped    = "STOPPED"
)

const maxStatusDescription = 255

// Config is the connector row's config. Workspace is Cloud only; ProjectKey is
// Data Center only. Everything after Repo is optional.
type Config struct {
	BaseURL          string   `json:"baseUrl"`
	Workspace        string   `json:"workspace"`
	ProjectKey       string   `json:"projectKey"`
	Repo             string   `json:"repo"`
	Username         string   `json:"username"`
	JiraKey          string   `json:"jiraKey"`
	WebhookSecretRef string   `json:"webhookSecretRef"`
	Reviewers        []string `json:"reviewers"`
	CloneDir         string   `json:"cloneDir"`
}

// Comment is a pull request comment. Marker is set when FORGE-QA wrote it.
type Comment struct {
	ID      string `json:"id"`
	Author  string `json:"author,omitempty"`
	Body    string `json:"body"`
	Marker  string `json:"marker,omitempty"`
	Version int    `json:"-"`
}

// PRDetail is a pull request with what the pipeline needs to review it: the
// changed files and the comments FORGE-QA wrote (the ones with a marker).
type PRDetail struct {
	common.PullRequest
	Description string               `json:"description,omitempty"`
	Author      string               `json:"author,omitempty"`
	TicketKey   string               `json:"ticketKey,omitempty"`
	Files       []common.ChangedFile `json:"files"`
	Comments    []Comment            `json:"comments"`
}

type prInfo struct {
	common.PullRequest
	Description string
	Author      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type commitInfo struct {
	SHA  string
	Date time.Time
}

// backend is what differs between Cloud and Data Center.
type backend interface {
	repoName() string
	listFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error)
	getFile(ctx context.Context, ref, path string) ([]byte, error)
	blame(ctx context.Context, ref, path string) ([]common.BlameLine, error)
	diff(ctx context.Context, base, head string) (common.DiffResult, error)
	listPRs(ctx context.Context) ([]prInfo, error)
	getPR(ctx context.Context, id string) (prInfo, error)
	prFiles(ctx context.Context, id string) ([]common.ChangedFile, error)
	prComments(ctx context.Context, id string) ([]Comment, error)
	prCommits(ctx context.Context, id string) ([]commitInfo, error)
	addComment(ctx context.Context, prID, text string) (string, error)
	editComment(ctx context.Context, prID string, c Comment, text string) error
	setStatus(ctx context.Context, sha, state, name, url, desc string) error
	createBranch(ctx context.Context, name, fromRef string) error
	openPR(ctx context.Context, head, base, title, body string) (prInfo, error)
	search(ctx context.Context, query string) ([]common.RepoFile, error)
	probe(ctx context.Context) error
	parseEvent(eventKey string, body []byte) (hook, error)
}

// Adapter is the Bitbucket SCM connector, Cloud or Data Center. It implements
// ports.Scm and adds what the port has no room for (GetPRDetail, VerifyWebhook,
// Poll). It keeps no secret beyond its own lifetime: the registry builds one per
// call.
type Adapter struct {
	kind     string
	cfg      Config
	be       backend
	secrets  ports.SecretResolver
	searcher func(ctx context.Context, dir, query string) ([]common.RepoFile, error)
}

var _ ports.Scm = (*Adapter)(nil)

// Option tunes New.
type Option func(*Adapter)

// WithLocalSearch replaces the ripgrep run that Data Center search falls back to.
func WithLocalSearch(fn func(ctx context.Context, dir, query string) ([]common.RepoFile, error)) Option {
	return func(a *Adapter) { a.searcher = fn }
}

// Register adds the kinds `bitbucket` (Cloud) and `bitbucket_dc` (Data Center)
// to the registry. secrets resolves the webhook secret at verify time.
func Register(r *connectors.Registry, secrets ports.SecretResolver, opts ...Option) {
	for _, kind := range []string{string(common.ConnectorBitbucket), string(common.ConnectorBitbucketDc)} {
		r.Register(connectors.Registration{
			Kind: kind,
			Scm: func(_ context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
				return New(spec, secrets, opts...)
			},
		})
	}
}

// New builds the adapter for spec.Kind `bitbucket` or `bitbucket_dc`.
func New(spec connectors.Spec, secrets ports.SecretResolver, opts ...Option) (*Adapter, error) {
	var cfg Config
	if err := json.Unmarshal(spec.Config, &cfg); err != nil {
		return nil, fmt.Errorf("%w: bitbucket: config: %v", ports.ErrInvalid, err)
	}
	if spec.Secret.Empty() {
		return nil, fmt.Errorf("%w: bitbucket: the connector has no secret_ref", ports.ErrInvalid)
	}
	if spec.HTTP == nil {
		spec.HTTP = connectors.NewHTTPClient(connectors.HTTPOptions{})
	}
	if cfg.JiraKey != "" && !jiraKeyRe.MatchString(cfg.JiraKey) {
		return nil, fmt.Errorf("%w: bitbucket: jiraKey must be a Jira project key", ports.ErrInvalid)
	}
	a := &Adapter{kind: spec.Kind, cfg: cfg, secrets: secrets, searcher: ripgrep}
	for _, o := range opts {
		o(a)
	}
	var err error
	switch spec.Kind {
	case string(common.ConnectorBitbucket):
		a.be, err = newCloud(cfg, spec.Secret, spec.HTTP)
	case string(common.ConnectorBitbucketDc):
		a.be, err = newDC(cfg, spec.Secret, spec.HTTP, func(ctx context.Context, query string) ([]common.RepoFile, error) {
			return a.searcher(ctx, cfg.CloneDir, query)
		})
	default:
		err = fmt.Errorf("%w: bitbucket: unsupported kind %q", ports.ErrInvalid, spec.Kind)
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// Kind returns the connector kind the adapter was built for.
func (a *Adapter) Kind() string { return a.kind }

// ListFiles implements ports.Scm.
func (a *Adapter) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	return a.be.listFiles(ctx, ref, path)
}

// GetFile implements ports.Scm.
func (a *Adapter) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	return a.be.getFile(ctx, ref, path)
}

// Blame implements ports.Scm.
func (a *Adapter) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	return a.be.blame(ctx, ref, path)
}

// Diff implements ports.Scm.
func (a *Adapter) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	if base == "" || head == "" {
		return common.DiffResult{}, fmt.Errorf("%w: Diff needs a base and a head", ports.ErrInvalid)
	}
	return a.be.diff(ctx, base, head)
}

// ListPRs implements ports.Scm.
func (a *Adapter) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	prs, err := a.be.listPRs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]common.PullRequest, len(prs))
	for i, p := range prs {
		out[i] = p.PullRequest
	}
	return out, nil
}

// GetPR implements ports.Scm.
func (a *Adapter) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	p, err := a.be.getPR(ctx, id)
	return p.PullRequest, err
}

// GetPRDetail reads a pull request with its changed files and the comments
// FORGE-QA wrote. An unknown id returns ports.ErrNotFound.
func (a *Adapter) GetPRDetail(ctx context.Context, id string) (PRDetail, error) {
	p, err := a.be.getPR(ctx, id)
	if err != nil {
		return PRDetail{}, err
	}
	files, err := a.be.prFiles(ctx, id)
	if err != nil {
		return PRDetail{}, err
	}
	all, err := a.be.prComments(ctx, id)
	if err != nil {
		return PRDetail{}, err
	}
	d := PRDetail{
		PullRequest: p.PullRequest,
		Description: p.Description,
		Author:      p.Author,
		TicketKey:   ExtractTicketKey(a.cfg.JiraKey, p.Head, p.Title, p.Description),
		Files:       files,
		Comments:    []Comment{},
	}
	if d.Files == nil {
		d.Files = []common.ChangedFile{}
	}
	for _, c := range all {
		if c.Marker != "" {
			d.Comments = append(d.Comments, c)
		}
	}
	return d, nil
}

// UpsertPRComment implements ports.Scm. The marker travels inside the comment as
// a hidden HTML comment; the comment that already carries it is edited in place.
func (a *Adapter) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	if strings.TrimSpace(prID) == "" || strings.TrimSpace(marker) == "" {
		return "", fmt.Errorf("%w: UpsertPRComment needs a pull request id and a marker", ports.ErrInvalid)
	}
	if strings.Contains(marker, "-->") {
		return "", fmt.Errorf("%w: marker must not contain -->", ports.ErrInvalid)
	}
	existing, err := a.be.prComments(ctx, prID)
	if err != nil {
		return "", err
	}
	text := body + "\n\n" + markerTag(marker)
	for _, c := range existing {
		if c.Marker != marker {
			continue
		}
		if c.Body != text {
			if err := a.be.editComment(ctx, prID, c, text); err != nil {
				return "", err
			}
		}
		return c.ID, nil
	}
	return a.be.addComment(ctx, prID, text)
}

// SetStatus implements ports.Scm. The port states map to Bitbucket's:
// pending to INPROGRESS, success to SUCCESSFUL, failure to FAILED and error to
// STOPPED (the pipeline reports a RISK verdict as error with the reason in desc).
// The native names and pass, fail and risk are accepted as well. name is the
// status key; empty means forge-qa.
func (a *Adapter) SetStatus(ctx context.Context, sha, name, state, url, desc string) error {
	if strings.TrimSpace(sha) == "" {
		return fmt.Errorf("%w: SetStatus needs a commit sha", ports.ErrInvalid)
	}
	native, err := nativeState(state)
	if err != nil {
		return err
	}
	if name == "" {
		name = StatusKey
	}
	if url == "" {
		return fmt.Errorf("%w: SetStatus needs the console url of the run", ports.ErrInvalid)
	}
	return a.be.setStatus(ctx, sha, native, name, url, truncate(redact.String(desc), maxStatusDescription))
}

func nativeState(state string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "pending", "inprogress", "in_progress":
		return StateInProgress, nil
	case "success", "successful", "pass", "passed":
		return StateSuccessful, nil
	case "failure", "failed", "fail":
		return StateFailed, nil
	case "error", "stopped", "risk":
		return StateStopped, nil
	}
	return "", fmt.Errorf("%w: status state %q", ports.ErrInvalid, state)
}

// CreateBranch implements ports.Scm.
func (a *Adapter) CreateBranch(ctx context.Context, name, fromRef string) error {
	if name == "" || fromRef == "" {
		return fmt.Errorf("%w: CreateBranch needs a name and a start ref", ports.ErrInvalid)
	}
	return a.be.createBranch(ctx, name, fromRef)
}

// OpenPR implements ports.Scm. The reviewers of the config are added when the
// pull request is created.
func (a *Adapter) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if head == "" || base == "" || strings.TrimSpace(title) == "" {
		return common.PullRequest{}, fmt.Errorf("%w: OpenPR needs a head, a base and a title", ports.ErrInvalid)
	}
	p, err := a.be.openPR(ctx, head, base, title, body)
	return p.PullRequest, err
}

// Search implements ports.Scm.
func (a *Adapter) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("%w: Search needs a query", ports.ErrInvalid)
	}
	return a.be.search(ctx, query)
}

// Probe implements ports.Scm: it reads the repository with the credential.
func (a *Adapter) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	if err := a.be.probe(ctx); err != nil {
		detail := "repository not readable"
		var he *HTTPError
		switch {
		case errors.As(err, &he):
			detail = fmt.Sprintf("%s (status %d)", detail, he.Status)
			if he.Message != "" {
				detail += ": " + he.Message
			}
		default:
			detail = detail + ": " + redact.String(err.Error())
		}
		return common.ConnectorProbe{OK: false, Detail: detail}, nil
	}
	return common.ConnectorProbe{OK: true, Detail: a.be.repoName()}, nil
}

func markerTag(marker string) string { return "<!-- " + markerPrefix + marker + " -->" }

const markerPrefix = "forge-qa-marker: "

// markerOf returns the marker a comment text carries, or "".
func markerOf(text string) string {
	i := strings.Index(text, "<!-- "+markerPrefix)
	if i < 0 {
		return ""
	}
	rest := text[i+len("<!-- "+markerPrefix):]
	j := strings.Index(rest, " -->")
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	for len(string(r)) > n {
		r = r[:len(r)-1]
	}
	return string(r)
}

func authHeader(req *http.Request, user, secret string) {
	if user != "" {
		req.SetBasicAuth(user, secret)
		return
	}
	req.Header.Set("Authorization", "Bearer "+secret)
}
