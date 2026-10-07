package bitbucket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Connector kinds this package registers.
const (
	KindCloud = string(common.ConnectorBitbucket)
	KindDC    = string(common.ConnectorBitbucketDc)
)

// Defaults and limits.
const (
	// DefaultCloudAPI is the Bitbucket Cloud REST 2.0 root.
	DefaultCloudAPI = "https://api.bitbucket.org/2.0"
	// StatusKey is the build status key forge-qa publishes under.
	StatusKey = "forge-qa"
	// CommandPrefix starts a pull request comment that is a forge-qa command.
	CommandPrefix = "/forge-qa"

	maxPages        = 100
	maxErrBody      = 200
	maxDescription  = 255
	maxBlameCommits = 50
)

// Errors of the connector. Not found, auth and conflict also match the port
// sentinels through errors.Is.
var (
	// ErrBadSignature means a webhook delivery carried no valid X-Hub-Signature.
	ErrBadSignature = errors.New("bitbucket: bad webhook signature")
	// ErrWebhookNotConfigured means the connector has no webhook secret to verify with.
	ErrWebhookNotConfigured = errors.New("bitbucket: webhook secret is not configured")
	// ErrEventIgnored means a verified delivery is not one forge-qa acts on.
	ErrEventIgnored = errors.New("bitbucket: webhook event ignored")
	// ErrUnauthorized means Bitbucket refused the credentials (401 or 403).
	ErrUnauthorized = errors.New("bitbucket: not authorized")
	// ErrSearchUnavailable means Search has no backend: Data Center without a local clone.
	ErrSearchUnavailable = errors.New("bitbucket: search is not available")
)

// Config is the connector config. The schema requires the connection keys;
// the rest is optional.
type Config struct {
	BaseURL          string   `json:"baseUrl"`
	Workspace        string   `json:"workspace"`
	ProjectKey       string   `json:"projectKey"`
	Repo             string   `json:"repo"`
	Username         string   `json:"username"`
	JiraKey          string   `json:"jiraKey"`
	WebhookSecretRef string   `json:"webhookSecretRef"`
	Reviewers        []string `json:"reviewers"`
	LocalCloneDir    string   `json:"localCloneDir"`
}

// PRComment is a forge-qa comment: one whose first line is the marker.
type PRComment struct {
	ID     string `json:"id"`
	Marker string `json:"marker"`
	Body   string `json:"body"`
}

// PullRequestDetail is a pull request with its files and forge-qa comments.
type PullRequestDetail struct {
	common.PullRequest
	Description string               `json:"description,omitempty"`
	Files       []common.ChangedFile `json:"files,omitempty"`
	Comments    []PRComment          `json:"comments,omitempty"`
}

// Event is a verified webhook delivery or a polled pull request change. Kind is
// pr_opened, pr_updated, pr_closed, push or comment.
type Event struct {
	Kind      string `json:"kind"`
	Repo      string `json:"repo,omitempty"`
	PRID      string `json:"prId,omitempty"`
	HeadSHA   string `json:"headSha,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Base      string `json:"base,omitempty"`
	Title     string `json:"title,omitempty"`
	TicketKey string `json:"ticketKey,omitempty"`
	Actor     string `json:"actor,omitempty"`
	Command   string `json:"command,omitempty"`
	Merged    bool   `json:"merged,omitempty"`
}

// ScmEvent is the port form of the event.
func (e Event) ScmEvent() common.ScmEvent {
	return common.ScmEvent{Kind: e.Kind, Repo: e.Repo, PRID: e.PRID, Ref: e.Branch, SHA: e.HeadSHA, Actor: e.Actor}
}

// statusError is a non-2xx answer. It matches the port sentinels by status.
type statusError struct {
	Method string
	Status int
	Body   string
}

func (e *statusError) Error() string {
	s := fmt.Sprintf("bitbucket: %s answered %d", e.Method, e.Status)
	if e.Body != "" {
		s += ": " + e.Body
	}
	return s
}

func (e *statusError) Is(target error) bool {
	switch target {
	case ports.ErrNotFound:
		return e.Status == http.StatusNotFound
	case ErrUnauthorized:
		return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	case ports.ErrConflict:
		return e.Status == http.StatusConflict
	}
	return false
}

func isStatus(err error, status int) bool {
	var se *statusError
	return errors.As(err, &se) && se.Status == status
}

// client is the part both adapters share: configuration, credentials and the
// request helpers. The secret is read where the header is built.
type client struct {
	cfg     Config
	http    *connectors.HTTPClient
	secret  connectors.Secret
	secrets ports.SecretResolver
	search  searcher
}

func newClient(spec connectors.Spec, secrets ports.SecretResolver, opts []Option) (*client, error) {
	var cfg Config
	if len(spec.Config) > 0 {
		if err := json.Unmarshal(spec.Config, &cfg); err != nil {
			return nil, fmt.Errorf("%w: bitbucket config: %v", ports.ErrInvalid, err)
		}
	}
	h := spec.HTTP
	if h == nil {
		h = connectors.NewHTTPClient(connectors.HTTPOptions{})
	}
	o := options{}
	for _, f := range opts {
		f(&o)
	}
	c := &client{cfg: cfg, http: h, secret: spec.Secret, secrets: secrets}
	c.search = searcher{dir: cfg.LocalCloneDir, run: o.runner}
	return c, nil
}

func (c *client) authorize(req *http.Request) {
	if c.secret.Empty() {
		return
	}
	if c.cfg.Username != "" {
		req.SetBasicAuth(c.cfg.Username, c.secret.Reveal())
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.secret.Reveal())
}

// send runs one request and returns the body of a 2xx answer.
func (c *client) send(ctx context.Context, method, rawURL, accept string, in any) ([]byte, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("bitbucket: encode request: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, fmt.Errorf("%w: bitbucket url: %v", ports.ErrInvalid, err)
	}
	if accept == "" {
		accept = "application/json"
	}
	req.Header.Set("Accept", accept)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.authorize(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("bitbucket: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := redact.String(string(data))
		if len(msg) > maxErrBody {
			msg = msg[:maxErrBody]
		}
		return nil, &statusError{Method: method + " " + req.URL.Path, Status: resp.StatusCode, Body: strings.TrimSpace(msg)}
	}
	return data, nil
}

func (c *client) getJSON(ctx context.Context, rawURL string, out any) error {
	data, err := c.send(ctx, http.MethodGet, rawURL, "", nil)
	if err != nil {
		return err
	}
	return decode(data, out)
}

func (c *client) sendJSON(ctx context.Context, method, rawURL string, in, out any) error {
	data, err := c.send(ctx, method, rawURL, "", in)
	if err != nil {
		return err
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	return decode(data, out)
}

func decode(data []byte, out any) error {
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("bitbucket: decode response: %w", err)
	}
	return nil
}

// sameHost guards a pagination link: the credentials never go to another host.
func sameHost(base, next string) error {
	b, err1 := url.Parse(base)
	n, err2 := url.Parse(next)
	if err1 != nil || err2 != nil || !strings.EqualFold(b.Host, n.Host) {
		return fmt.Errorf("%w: pagination link leaves the connector host", ports.ErrInvalid)
	}
	return nil
}

func escapePath(p string) string {
	p = strings.Trim(p, "/")
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func prNumber(id string) (string, error) {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return "", fmt.Errorf("%w: pull request id %q is not a number", ports.ErrInvalid, id)
	}
	return strconv.FormatUint(n, 10), nil
}

// Build status states the host accepts, and the verdict names forge-qa uses.
const (
	stateSuccessful = "SUCCESSFUL"
	stateFailed     = "FAILED"
	stateInProgress = "INPROGRESS"
	stateStopped    = "STOPPED"
)

// buildState maps a port state, a verdict or a native name to the host state.
func buildState(state string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "success", "pass", "successful":
		return stateSuccessful, nil
	case "failure", "fail", "failed":
		return stateFailed, nil
	case "pending", "inprogress", "in_progress":
		return stateInProgress, nil
	case "error", "risk", "stopped":
		return stateStopped, nil
	}
	return "", fmt.Errorf("%w: status state %q", ports.ErrInvalid, state)
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func statusName(name string) string {
	if strings.TrimSpace(name) == "" {
		return StatusKey
	}
	return name
}

func changeStatus(s string) string {
	switch strings.ToLower(s) {
	case "added", "add", "copy":
		return "added"
	case "removed", "deleted", "delete":
		return "deleted"
	case "renamed", "move", "rename":
		return "renamed"
	}
	return "modified"
}

func validateRef(name, v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%w: %s is empty", ports.ErrInvalid, name)
	}
	return nil
}

func lowerState(s string) string { return strings.ToLower(s) }
