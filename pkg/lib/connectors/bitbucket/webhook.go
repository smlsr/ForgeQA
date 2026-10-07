package bitbucket

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Event kinds. pr_opened, pr_updated, push and comment are the kinds of
// common.ScmEvent; pr_merged and pr_declined close a pull request.
const (
	KindPROpened   = "pr_opened"
	KindPRUpdated  = "pr_updated"
	KindPRMerged   = "pr_merged"
	KindPRDeclined = "pr_declined"
	KindPush       = "push"
	KindComment    = "comment"
)

// CommandPrefix starts a comment that FORGE-QA treats as a command.
const CommandPrefix = "/forge-qa"

const maxWebhookBody = 10 << 20

var (
	// ErrBadSignature means the delivery is unsigned or its X-Hub-Signature does
	// not match the body. The body is not parsed.
	ErrBadSignature = errors.New("bitbucket: bad webhook signature")
	// ErrNoWebhookSecret means the connector has no webhookSecretRef, so no
	// delivery can be trusted.
	ErrNoWebhookSecret = errors.New("bitbucket: no webhook secret configured")
	// ErrIgnoredEvent means the delivery is signed and well formed but is not one
	// FORGE-QA acts on (another event, a comment that is not a command).
	ErrIgnoredEvent = errors.New("bitbucket: event ignored")
)

// Event is a verified delivery or a polled change.
type Event struct {
	Kind      string `json:"kind"`
	Repo      string `json:"repo,omitempty"`
	PRID      string `json:"prId,omitempty"`
	HeadSHA   string `json:"headSha,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Base      string `json:"base,omitempty"`
	TicketKey string `json:"ticketKey,omitempty"`
	Actor     string `json:"actor,omitempty"`
	CommentID string `json:"commentId,omitempty"`
	// Command is the text after /forge-qa of a comment event.
	Command string `json:"command,omitempty"`
}

// hook is what a backend decodes from a payload: the event and the texts the
// ticket key may hide in (branch, title, description).
type hook struct {
	Event
	texts []string
}

// VerifyWebhook checks X-Hub-Signature (sha256=<hmac of the body>, keyed with the
// connector's webhook secret) and only then decodes the payload. The secret is
// resolved on each call and never kept.
func (a *Adapter) VerifyWebhook(ctx context.Context, r *http.Request) (Event, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		return Event{}, fmt.Errorf("bitbucket: read webhook: %w", err)
	}
	if len(body) > maxWebhookBody {
		return Event{}, fmt.Errorf("%w: webhook body exceeds %d bytes", ports.ErrInvalid, maxWebhookBody)
	}
	secret, err := a.webhookSecret(ctx)
	if err != nil {
		return Event{}, err
	}
	sig := r.Header.Get("X-Hub-Signature")
	if sig == "" {
		sig = r.Header.Get("X-Hub-Signature-256")
	}
	if !validSignature(secret, body, sig) {
		return Event{}, ErrBadSignature
	}
	h, err := a.be.parseEvent(r.Header.Get("X-Event-Key"), body)
	if err != nil {
		return Event{}, err
	}
	h.TicketKey = ExtractTicketKey(a.cfg.JiraKey, h.texts...)
	return h.Event, nil
}

// WebhookVerify implements ports.Scm on top of VerifyWebhook. Ref carries the
// branch and SHA the head commit; use VerifyWebhook for the ticket key.
func (a *Adapter) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	ev, err := a.VerifyWebhook(ctx, r)
	if err != nil {
		return common.ScmEvent{}, err
	}
	return common.ScmEvent{Kind: ev.Kind, Repo: ev.Repo, PRID: ev.PRID, Ref: ev.Branch, SHA: ev.HeadSHA, Actor: ev.Actor}, nil
}

func (a *Adapter) webhookSecret(ctx context.Context) (string, error) {
	if a.cfg.WebhookSecretRef == "" || a.secrets == nil {
		return "", ErrNoWebhookSecret
	}
	v, err := a.secrets.Resolve(ctx, a.cfg.WebhookSecretRef)
	if err != nil {
		return "", fmt.Errorf("bitbucket: resolve webhook secret: %w", err)
	}
	if v == "" {
		return "", ErrNoWebhookSecret
	}
	redact.RegisterSecret(v)
	return v, nil
}

func validSignature(secret string, body []byte, header string) bool {
	hexSum, ok := strings.CutPrefix(strings.TrimSpace(header), "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(hexSum)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// Sign returns the X-Hub-Signature value Bitbucket sends for body.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// commandOf returns the text after /forge-qa when text is a command.
func commandOf(text string) (string, bool) {
	t := strings.TrimSpace(text)
	rest, ok := strings.CutPrefix(t, CommandPrefix)
	if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t' && rest[0] != '\n') {
		return "", false
	}
	return strings.TrimSpace(rest), true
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
		ID      int `json:"id"`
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

var cloudKinds = map[string]string{
	"pullrequest:created":         KindPROpened,
	"pullrequest:updated":         KindPRUpdated,
	"pullrequest:fulfilled":       KindPRMerged,
	"pullrequest:rejected":        KindPRDeclined,
	"repo:push":                   KindPush,
	"pullrequest:comment_created": KindComment,
}

func (c *cloud) parseEvent(key string, body []byte) (hook, error) {
	kind, ok := cloudKinds[key]
	if !ok {
		return hook{}, fmt.Errorf("%w: %q", ErrIgnoredEvent, key)
	}
	var p cloudHook
	if err := json.Unmarshal(body, &p); err != nil {
		return hook{}, fmt.Errorf("%w: bitbucket: webhook payload: %v", ports.ErrInvalid, err)
	}
	actor := p.Actor.DisplayName
	if actor == "" {
		actor = p.Actor.Nickname
	}
	h := hook{Event: Event{Kind: kind, Repo: p.Repository.FullName, Actor: actor}}
	if kind == KindPush {
		if p.Push == nil {
			return hook{}, fmt.Errorf("%w: bitbucket: push payload has no changes", ports.ErrInvalid)
		}
		for _, ch := range p.Push.Changes {
			if ch.New != nil && ch.New.Type == "branch" {
				h.Branch, h.HeadSHA = ch.New.Name, ch.New.Target.Hash
				h.texts = []string{h.Branch}
				return h, nil
			}
		}
		return hook{}, fmt.Errorf("%w: push without a branch update", ErrIgnoredEvent)
	}
	if p.PullRequest == nil {
		return hook{}, fmt.Errorf("%w: bitbucket: %s payload has no pullrequest", ports.ErrInvalid, key)
	}
	pr := p.PullRequest.info()
	h.PRID, h.HeadSHA, h.Branch, h.Base = pr.ID, pr.HeadSHA, pr.Head, pr.Base
	h.texts = []string{pr.Head, pr.Title, pr.Description}
	if kind == KindComment {
		if p.Comment == nil {
			return hook{}, fmt.Errorf("%w: bitbucket: comment payload has no comment", ports.ErrInvalid)
		}
		cmd, isCmd := commandOf(p.Comment.Content.Raw)
		if !isCmd {
			return hook{}, fmt.Errorf("%w: comment is not a %s command", ErrIgnoredEvent, CommandPrefix)
		}
		h.Command, h.CommentID = cmd, strconv.Itoa(p.Comment.ID)
	}
	return h, nil
}

type dcHook struct {
	EventKey string `json:"eventKey"`
	Actor    struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
	} `json:"actor"`
	Repository struct {
		Slug    string `json:"slug"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
	} `json:"repository"`
	PullRequest *dcPR `json:"pullRequest"`
	Comment     *struct {
		ID   int    `json:"id"`
		Text string `json:"text"`
	} `json:"comment"`
	Changes []struct {
		Ref struct {
			DisplayID string `json:"displayId"`
			Type      string `json:"type"`
		} `json:"ref"`
		ToHash string `json:"toHash"`
		Type   string `json:"type"`
	} `json:"changes"`
}

var dcKinds = map[string]string{
	"pr:opened":           KindPROpened,
	"pr:from_ref_updated": KindPRUpdated,
	"pr:modified":         KindPRUpdated,
	"pr:merged":           KindPRMerged,
	"pr:declined":         KindPRDeclined,
	"repo:refs_changed":   KindPush,
	"pr:comment:added":    KindComment,
}

func (d *dc) parseEvent(key string, body []byte) (hook, error) {
	var p dcHook
	if err := json.Unmarshal(body, &p); err != nil {
		return hook{}, fmt.Errorf("%w: bitbucket_dc: webhook payload: %v", ports.ErrInvalid, err)
	}
	if key == "" {
		key = p.EventKey
	}
	kind, ok := dcKinds[key]
	if !ok {
		return hook{}, fmt.Errorf("%w: %q", ErrIgnoredEvent, key)
	}
	actor := p.Actor.DisplayName
	if actor == "" {
		actor = p.Actor.Name
	}
	repo := p.Repository.Project.Key + "/" + p.Repository.Slug
	if p.Repository.Slug == "" {
		repo = d.repoName()
	}
	h := hook{Event: Event{Kind: kind, Repo: repo, Actor: actor}}
	if kind == KindPush {
		for _, ch := range p.Changes {
			if ch.Ref.Type == "BRANCH" && ch.Type != "DELETE" {
				h.Branch, h.HeadSHA = ch.Ref.DisplayID, ch.ToHash
				h.texts = []string{h.Branch}
				return h, nil
			}
		}
		return hook{}, fmt.Errorf("%w: push without a branch update", ErrIgnoredEvent)
	}
	if p.PullRequest == nil {
		return hook{}, fmt.Errorf("%w: bitbucket_dc: %s payload has no pullRequest", ports.ErrInvalid, key)
	}
	pr := p.PullRequest.info()
	h.PRID, h.HeadSHA, h.Branch, h.Base = pr.ID, pr.HeadSHA, pr.Head, pr.Base
	h.texts = []string{pr.Head, pr.Title, pr.Description}
	if kind == KindComment {
		if p.Comment == nil {
			return hook{}, fmt.Errorf("%w: bitbucket_dc: comment payload has no comment", ports.ErrInvalid)
		}
		cmd, isCmd := commandOf(p.Comment.Text)
		if !isCmd {
			return hook{}, fmt.Errorf("%w: comment is not a %s command", ErrIgnoredEvent, CommandPrefix)
		}
		h.Command, h.CommentID = cmd, strconv.Itoa(p.Comment.ID)
	}
	return h, nil
}
