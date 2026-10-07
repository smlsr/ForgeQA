package bitbucket

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	signatureHeader = "X-Hub-Signature"
	eventKeyHeader  = "X-Event-Key"
	maxWebhookBody  = 10 << 20
)

// verifySignature checks the HMAC-SHA256 of body against the header value
// ("sha256=<hex>"). It resolves the webhook secret now and keeps nothing.
func (c *client) verifySignature(ctx context.Context, header string, body []byte) error {
	if c.cfg.WebhookSecretRef == "" || c.secrets == nil {
		return ErrWebhookNotConfigured
	}
	secret, err := c.secrets.Resolve(ctx, c.cfg.WebhookSecretRef)
	if err != nil {
		return fmt.Errorf("bitbucket: resolve webhook secret: %w", err)
	}
	if secret == "" {
		return ErrWebhookNotConfigured
	}
	hexSum, ok := strings.CutPrefix(strings.TrimSpace(header), "sha256=")
	if !ok {
		return ErrBadSignature
	}
	got, err := hex.DecodeString(hexSum)
	if err != nil {
		return ErrBadSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return ErrBadSignature
	}
	return nil
}

func (c *client) readVerified(ctx context.Context, r *http.Request) ([]byte, error) {
	if r == nil || r.Body == nil {
		return nil, ErrBadSignature
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		return nil, fmt.Errorf("bitbucket: read webhook body: %w", err)
	}
	if len(body) > maxWebhookBody {
		return nil, fmt.Errorf("%w: webhook body over %d bytes", ports.ErrInvalid, maxWebhookBody)
	}
	if err := c.verifySignature(ctx, r.Header.Get(signatureHeader), body); err != nil {
		return nil, err
	}
	return body, nil
}

// command returns the text after /forge-qa, and false when text is not a command.
func command(text string) (string, bool) {
	t := strings.TrimSpace(text)
	rest, ok := strings.CutPrefix(t, CommandPrefix)
	if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t' && rest[0] != '\n') {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// VerifyWebhook checks the signature and decodes a Cloud delivery.
func (a *Cloud) VerifyWebhook(ctx context.Context, r *http.Request) (Event, error) {
	body, err := a.readVerified(ctx, r)
	if err != nil {
		return Event{}, err
	}
	return a.parse(r.Header.Get(eventKeyHeader), body)
}

// WebhookVerify is VerifyWebhook in the shape of the port.
func (a *Cloud) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	e, err := a.VerifyWebhook(ctx, r)
	return e.ScmEvent(), err
}

type cloudHook struct {
	Actor struct {
		DisplayName string `json:"display_name"`
		Nickname    string `json:"nickname"`
	} `json:"actor"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	PullRequest *cloudPR `json:"pullrequest"`
	Comment     *struct {
		Content struct {
			Raw string `json:"raw"`
		} `json:"content"`
	} `json:"comment"`
	Push *struct {
		Changes []struct {
			New *struct {
				Type   string `json:"type"`
				Name   string `json:"name"`
				Target struct {
					Hash string `json:"hash"`
				} `json:"target"`
			} `json:"new"`
		} `json:"changes"`
	} `json:"push"`
}

func (a *Cloud) parse(key string, body []byte) (Event, error) {
	var h cloudHook
	if err := json.Unmarshal(body, &h); err != nil {
		return Event{}, fmt.Errorf("%w: webhook body: %v", ports.ErrInvalid, err)
	}
	actor := h.Actor.DisplayName
	if actor == "" {
		actor = h.Actor.Nickname
	}
	ev := Event{Repo: h.Repository.FullName, Actor: actor}
	switch key {
	case "pullrequest:created":
		ev.Kind = "pr_opened"
	case "pullrequest:updated":
		ev.Kind = "pr_updated"
	case "pullrequest:fulfilled":
		ev.Kind, ev.Merged = "pr_closed", true
	case "pullrequest:rejected":
		ev.Kind = "pr_closed"
	case "pullrequest:comment_created":
		ev.Kind = "comment"
	case "repo:push":
		return a.parsePush(ev, h)
	default:
		return Event{}, fmt.Errorf("%w: %q", ErrEventIgnored, key)
	}
	p := h.PullRequest
	if p == nil {
		return Event{}, fmt.Errorf("%w: %s without a pull request", ports.ErrInvalid, key)
	}
	ev.PRID, ev.HeadSHA, ev.Branch, ev.Base, ev.Title = strconv.Itoa(p.ID), p.Source.Commit.Hash, p.Source.Branch.Name, p.Destination.Branch.Name, p.Title
	ev.TicketKey = ExtractTicketKey(a.cfg.JiraKey, ev.Branch, p.Title, p.Description)
	if ev.Kind == "comment" {
		if h.Comment == nil {
			return Event{}, fmt.Errorf("%w: comment event without a comment", ports.ErrInvalid)
		}
		cmd, ok := command(h.Comment.Content.Raw)
		if !ok {
			return Event{}, fmt.Errorf("%w: comment is not a %s command", ErrEventIgnored, CommandPrefix)
		}
		ev.Command = cmd
	}
	return ev, nil
}

func (a *Cloud) parsePush(ev Event, h cloudHook) (Event, error) {
	if h.Push != nil {
		for _, c := range h.Push.Changes {
			if c.New != nil && c.New.Type == "branch" {
				ev.Kind, ev.Branch, ev.HeadSHA = "push", c.New.Name, c.New.Target.Hash
				ev.TicketKey = ExtractTicketKey(a.cfg.JiraKey, ev.Branch)
				return ev, nil
			}
		}
	}
	return Event{}, fmt.Errorf("%w: push without a branch update", ErrEventIgnored)
}

// VerifyWebhook checks the signature and decodes a Data Center delivery.
func (a *DC) VerifyWebhook(ctx context.Context, r *http.Request) (Event, error) {
	body, err := a.readVerified(ctx, r)
	if err != nil {
		return Event{}, err
	}
	return a.parse(r.Header.Get(eventKeyHeader), body)
}

// WebhookVerify is VerifyWebhook in the shape of the port.
func (a *DC) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	e, err := a.VerifyWebhook(ctx, r)
	return e.ScmEvent(), err
}

type dcHook struct {
	EventKey string `json:"eventKey"`
	Actor    struct {
		DisplayName string `json:"displayName"`
		Name        string `json:"name"`
	} `json:"actor"`
	Repository struct {
		Slug    string `json:"slug"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
	} `json:"repository"`
	PullRequest *dcPR `json:"pullRequest"`
	Comment     *struct {
		Text string `json:"text"`
	} `json:"comment"`
	Changes []struct {
		Type string `json:"type"`
		Ref  struct {
			DisplayID string `json:"displayId"`
			Type      string `json:"type"`
		} `json:"ref"`
		ToHash string `json:"toHash"`
	} `json:"changes"`
}

func (a *DC) parse(key string, body []byte) (Event, error) {
	var h dcHook
	if err := json.Unmarshal(body, &h); err != nil {
		return Event{}, fmt.Errorf("%w: webhook body: %v", ports.ErrInvalid, err)
	}
	if key == "" {
		key = h.EventKey
	}
	actor := h.Actor.DisplayName
	if actor == "" {
		actor = h.Actor.Name
	}
	ev := Event{Repo: h.Repository.Project.Key + "/" + h.Repository.Slug, Actor: actor}
	switch key {
	case "pr:opened":
		ev.Kind = "pr_opened"
	case "pr:from_ref_updated", "pr:modified":
		ev.Kind = "pr_updated"
	case "pr:merged":
		ev.Kind, ev.Merged = "pr_closed", true
	case "pr:declined", "pr:deleted":
		ev.Kind = "pr_closed"
	case "pr:comment:added":
		ev.Kind = "comment"
	case "repo:refs_changed":
		for _, c := range h.Changes {
			if c.Ref.Type == "BRANCH" && c.Type != "DELETE" {
				ev.Kind, ev.Branch, ev.HeadSHA = "push", c.Ref.DisplayID, c.ToHash
				ev.TicketKey = ExtractTicketKey(a.cfg.JiraKey, ev.Branch)
				return ev, nil
			}
		}
		return Event{}, fmt.Errorf("%w: push without a branch update", ErrEventIgnored)
	default:
		return Event{}, fmt.Errorf("%w: %q", ErrEventIgnored, key)
	}
	p := h.PullRequest
	if p == nil {
		return Event{}, fmt.Errorf("%w: %s without a pull request", ports.ErrInvalid, key)
	}
	ev.PRID, ev.HeadSHA, ev.Branch, ev.Base, ev.Title = strconv.Itoa(p.ID), p.FromRef.LatestCommit, p.FromRef.DisplayID, p.ToRef.DisplayID, p.Title
	ev.TicketKey = ExtractTicketKey(a.cfg.JiraKey, ev.Branch, p.Title, p.Description)
	if ev.Kind == "comment" {
		if h.Comment == nil {
			return Event{}, fmt.Errorf("%w: comment event without a comment", ports.ErrInvalid)
		}
		cmd, ok := command(h.Comment.Text)
		if !ok {
			return Event{}, fmt.Errorf("%w: comment is not a %s command", ErrEventIgnored, CommandPrefix)
		}
		ev.Command = cmd
	}
	return ev, nil
}
