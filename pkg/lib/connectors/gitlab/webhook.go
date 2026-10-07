package gitlab

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// HeaderToken carries the shared secret GitLab sends with every webhook.
const HeaderToken = "X-Gitlab-Token"

// CommandPrefix starts a merge request comment that asks FORGE-QA to act.
const CommandPrefix = "/forge-qa"

const (
	maxHookBytes = 10 << 20
	nullSHA      = "0000000000000000000000000000000000000000"
)

// Event kinds of common.ScmEvent.
const (
	kindPROpened  = "pr_opened"
	kindPRUpdated = "pr_updated"
	kindPush      = "push"
	kindComment   = "comment"
)

var (
	// ErrBadSignature means the delivery has no X-Gitlab-Token, a wrong one, or
	// no secret is configured to compare it with.
	ErrBadSignature = errors.New("gitlab: webhook token is missing or wrong")
	// ErrIgnoredEvent means the delivery is authentic but is not one FORGE-QA
	// acts on, such as a tag push or a comment without a /forge-qa command. The
	// receiver answers 2xx and does nothing.
	ErrIgnoredEvent = errors.New("gitlab: webhook event ignored")
)

// Event is a decoded delivery or polled merge request. ScmEvent.PRID is the
// merge request iid, Ref the source branch (the pushed branch for a push) and
// SHA the head commit.
type Event struct {
	common.ScmEvent
	// TicketKey is the issue key found in the branch, title or description, or "".
	TicketKey string `json:"ticketKey,omitempty"`
	// Action is the merge request action: open, reopen, update or merge. A
	// comment event has none.
	Action string `json:"action,omitempty"`
	// Command is the text after /forge-qa in a comment event.
	Command string `json:"command,omitempty"`
}

type hookCommit struct {
	ID string `json:"id"`
}

type hookMR struct {
	IID          int        `json:"iid"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	SourceBranch string     `json:"source_branch"`
	LastCommit   hookCommit `json:"last_commit"`
}

type hook struct {
	ObjectKind   string `json:"object_kind"`
	Ref          string `json:"ref"`
	After        string `json:"after"`
	CheckoutSHA  string `json:"checkout_sha"`
	UserUsername string `json:"user_username"`
	User         struct {
		Username string `json:"username"`
	} `json:"user"`
	Project struct {
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"project"`
	Commits []struct {
		Message string `json:"message"`
	} `json:"commits"`
	ObjectAttributes struct {
		hookMR
		Action       string `json:"action"`
		Note         string `json:"note"`
		NoteableType string `json:"noteable_type"`
		System       bool   `json:"system"`
	} `json:"object_attributes"`
	MergeRequest hookMR `json:"merge_request"`
}

// WebhookVerify checks the delivery's X-Gitlab-Token and decodes it.
func (a *Adapter) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	ev, err := a.VerifyWebhook(ctx, r)
	return ev.ScmEvent, err
}

// VerifyWebhook checks X-Gitlab-Token in constant time, then decodes the
// delivery. The token is checked before the body is read. A merge request hook
// with action open or reopen is pr_opened; update and merge are pr_updated
// (Action tells them apart). A push to a branch is push. A merge request note
// starting with /forge-qa is comment. Everything else returns ErrIgnoredEvent.
func (a *Adapter) VerifyWebhook(ctx context.Context, r *http.Request) (Event, error) {
	if err := a.checkToken(ctx, r.Header.Get(HeaderToken)); err != nil {
		return Event{}, err
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxHookBytes+1))
	if err != nil {
		return Event{}, fmt.Errorf("gitlab: read webhook body: %w", err)
	}
	if len(b) > maxHookBytes {
		return Event{}, fmt.Errorf("%w: webhook body exceeds %d bytes", ports.ErrInvalid, maxHookBytes)
	}
	var h hook
	if err := json.Unmarshal(b, &h); err != nil {
		return Event{}, fmt.Errorf("%w: webhook body is not json", ports.ErrInvalid)
	}
	switch h.ObjectKind {
	case "merge_request":
		return h.mergeRequestEvent()
	case "push":
		return h.pushEvent()
	case "note":
		return h.noteEvent()
	}
	return Event{}, fmt.Errorf("%w: object_kind %q", ErrIgnoredEvent, h.ObjectKind)
}

func (a *Adapter) checkToken(ctx context.Context, got string) error {
	if a.webhookSecret == nil {
		return ErrBadSignature
	}
	want, err := a.webhookSecret(ctx)
	if err != nil {
		return fmt.Errorf("gitlab: resolve webhook secret: %w", err)
	}
	if want == "" || got == "" {
		return ErrBadSignature
	}
	g, w := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	if subtle.ConstantTimeCompare(g[:], w[:]) != 1 {
		return ErrBadSignature
	}
	return nil
}

func (h hook) actor() string {
	if h.User.Username != "" {
		return h.User.Username
	}
	return h.UserUsername
}

func (h hook) mergeRequestEvent() (Event, error) {
	oa := h.ObjectAttributes
	kind := kindPRUpdated
	switch oa.Action {
	case "open", "reopen":
		kind = kindPROpened
	case "update", "merge":
	default:
		return Event{}, fmt.Errorf("%w: merge request action %q", ErrIgnoredEvent, oa.Action)
	}
	return Event{
		ScmEvent: common.ScmEvent{
			Kind: kind, Repo: h.Project.PathWithNamespace, PRID: strconv.Itoa(oa.IID),
			Ref: oa.SourceBranch, SHA: oa.LastCommit.ID, Actor: h.actor(),
		},
		TicketKey: ExtractTicketKey(oa.SourceBranch, oa.Title, oa.Description),
		Action:    oa.Action,
	}, nil
}

func (h hook) pushEvent() (Event, error) {
	branch, ok := strings.CutPrefix(h.Ref, "refs/heads/")
	if !ok || h.After == nullSHA {
		return Event{}, fmt.Errorf("%w: push to %q", ErrIgnoredEvent, h.Ref)
	}
	sha := h.CheckoutSHA
	if sha == "" {
		sha = h.After
	}
	texts := []string{branch}
	for _, c := range h.Commits {
		texts = append(texts, c.Message)
	}
	return Event{
		ScmEvent:  common.ScmEvent{Kind: kindPush, Repo: h.Project.PathWithNamespace, Ref: branch, SHA: sha, Actor: h.actor()},
		TicketKey: ExtractTicketKey(texts...),
	}, nil
}

func (h hook) noteEvent() (Event, error) {
	oa := h.ObjectAttributes
	if oa.NoteableType != "MergeRequest" || oa.System {
		return Event{}, fmt.Errorf("%w: note on %q", ErrIgnoredEvent, oa.NoteableType)
	}
	text := strings.TrimSpace(oa.Note)
	rest, ok := strings.CutPrefix(text, CommandPrefix)
	if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t' && rest[0] != '\n' && rest[0] != '\r') {
		return Event{}, fmt.Errorf("%w: note without a %s command", ErrIgnoredEvent, CommandPrefix)
	}
	command, _, _ := strings.Cut(strings.TrimSpace(rest), "\n")
	mr := h.MergeRequest
	return Event{
		ScmEvent: common.ScmEvent{
			Kind: kindComment, Repo: h.Project.PathWithNamespace, PRID: strconv.Itoa(mr.IID),
			Ref: mr.SourceBranch, SHA: mr.LastCommit.ID, Actor: h.actor(),
		},
		TicketKey: ExtractTicketKey(mr.SourceBranch, mr.Title, mr.Description),
		Command:   strings.TrimSpace(command),
	}, nil
}

// PollEvents is the fallback for instances whose webhooks cannot reach
// FORGE-QA. It lists the open merge requests updated at or after since and
// returns one event each: pr_opened when the merge request was created after
// since, else pr_updated. next is the cursor for the following call, one
// millisecond past the newest update seen (since itself when nothing changed).
// Receivers are idempotent per merge request and head commit, so a repeat is
// harmless.
func (a *Adapter) PollEvents(ctx context.Context, since time.Time) (events []Event, next time.Time, err error) {
	q := url.Values{"updated_after": {since.UTC().Format(time.RFC3339Nano)}, "order_by": {"updated_at"}}
	mrs, err := listAll[mrJSON](ctx, a, "poll merge requests", "/merge_requests", func() url.Values {
		q.Set("state", "opened")
		q.Set("sort", "asc")
		return q
	}())
	if err != nil {
		return nil, since, err
	}
	next = since
	for _, m := range mrs {
		ev := Event{
			ScmEvent: common.ScmEvent{
				Kind: kindPRUpdated, Repo: a.cfg.ProjectPath, PRID: strconv.Itoa(m.IID),
				Ref: m.SourceBranch, SHA: m.headSHA(),
			},
			TicketKey: ExtractTicketKey(m.SourceBranch, m.Title, m.Description),
			Action:    "update",
		}
		if m.CreatedAt.After(since) {
			ev.Kind, ev.Action = kindPROpened, "open"
		}
		events = append(events, ev)
		if t := m.UpdatedAt.Add(time.Millisecond); t.After(next) {
			next = t
		}
	}
	return events, next, nil
}
