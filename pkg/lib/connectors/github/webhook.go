package github

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Event kinds Verify and PollEvents produce, beside the pr_opened, pr_updated,
// push and comment kinds of common.ScmEvent.
const (
	KindCommand  = "command"
	KindPRClosed = "pr_closed"
)

const (
	// commandPrefix starts a comment command on a pull request.
	commandPrefix = "/forge-qa"
	// maxWebhookBody caps one delivery; GitHub itself caps payloads at 25 MiB.
	maxWebhookBody = 26 << 20
)

// Event is a verified delivery. For a "/forge-qa" comment Kind is "command",
// Command is the verb (retest, fix, approve-plan, accept-risk, …) and Args the
// arguments with quotes removed.
type Event struct {
	common.ScmEvent
	Command string
	Args    []string
}

type webhookPayload struct {
	Action     string `json:"action"`
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Deleted    bool   `json:"deleted"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
	PullRequest *prPayload `json:"pull_request"`
	Issue       *struct {
		Number      int             `json:"number"`
		PullRequest json.RawMessage `json:"pull_request"`
	} `json:"issue"`
	Comment *struct {
		Body string `json:"body"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"comment"`
}

// WebhookVerify checks X-Hub-Signature-256 and decodes the delivery. A command
// comment is returned as Kind "command" with the command line in Ref; use Verify
// for the parsed command. Deliveries the connector ignores return ErrEventIgnored.
func (a *Adapter) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	ev, err := a.Verify(ctx, r)
	if err != nil {
		return common.ScmEvent{}, err
	}
	out := ev.ScmEvent
	if ev.Kind == KindCommand {
		out.Ref = strings.TrimSpace(strings.Join(append([]string{ev.Command}, quoteArgs(ev.Args)...), " "))
	}
	return out, nil
}

// Verify checks the HMAC-SHA256 signature of the body with the webhook secret
// (ErrBadSignature when it does not match, ErrNoWebhookSecret when none is
// configured) and decodes the delivery named by X-GitHub-Event: pull_request
// (opened, reopened, synchronize, closed), push and issue_comment created on a
// pull request.
func (a *Adapter) Verify(_ context.Context, r *http.Request) (Event, error) {
	if a.webhook.Empty() {
		return Event{}, ErrNoWebhookSecret
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody))
	if err != nil {
		return Event{}, fmt.Errorf("github: read webhook body: %w", err)
	}
	if !validSignature(a.webhook.Reveal(), body, r.Header.Get("X-Hub-Signature-256")) {
		return Event{}, ErrBadSignature
	}
	var p webhookPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return Event{}, fmt.Errorf("%w: webhook body: %v", ports.ErrInvalid, err)
	}
	return decodeEvent(r.Header.Get("X-GitHub-Event"), p)
}

func validSignature(secret string, body []byte, header string) bool {
	hexSum, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(hexSum)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), got)
}

// Sign returns the X-Hub-Signature-256 header value for body.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func decodeEvent(kind string, p webhookPayload) (Event, error) {
	base := common.ScmEvent{Repo: p.Repository.FullName, Actor: p.Sender.Login}
	switch kind {
	case "pull_request":
		if p.PullRequest == nil {
			return Event{}, fmt.Errorf("%w: pull_request delivery has no pull_request", ports.ErrInvalid)
		}
		switch p.Action {
		case "opened", "reopened":
			base.Kind = "pr_opened"
		case "synchronize":
			base.Kind = "pr_updated"
		case "closed":
			base.Kind = KindPRClosed
		default:
			return Event{}, fmt.Errorf("%w: pull_request %s", ErrEventIgnored, p.Action)
		}
		base.PRID = strconv.Itoa(p.PullRequest.Number)
		base.Ref = p.PullRequest.Head.Ref
		base.SHA = p.PullRequest.Head.SHA
		return Event{ScmEvent: base}, nil
	case "push":
		if p.Deleted {
			return Event{}, fmt.Errorf("%w: branch deleted", ErrEventIgnored)
		}
		base.Kind, base.Ref, base.SHA = "push", p.Ref, p.After
		return Event{ScmEvent: base}, nil
	case "issue_comment":
		if p.Action != "created" || p.Issue == nil || p.Comment == nil {
			return Event{}, fmt.Errorf("%w: issue_comment %s", ErrEventIgnored, p.Action)
		}
		if len(p.Issue.PullRequest) == 0 || string(p.Issue.PullRequest) == "null" {
			return Event{}, fmt.Errorf("%w: comment on an issue, not a pull request", ErrEventIgnored)
		}
		base.PRID = strconv.Itoa(p.Issue.Number)
		if p.Comment.User.Login != "" {
			base.Actor = p.Comment.User.Login
		}
		return commentEvent(base, p.Comment.Body), nil
	}
	return Event{}, fmt.Errorf("%w: %q", ErrEventIgnored, kind)
}

// commentEvent is a command when the first non-blank line starts with /forge-qa
// and names a verb, and a plain comment otherwise.
func commentEvent(base common.ScmEvent, body string) Event {
	if cmd, args, ok := ParseCommand(body); ok {
		base.Kind = KindCommand
		return Event{ScmEvent: base, Command: cmd, Args: args}
	}
	base.Kind = "comment"
	return Event{ScmEvent: base}
}

// ParseCommand reads a "/forge-qa <verb> [args…]" command from the first
// non-blank line of a comment. Double quotes group an argument.
func ParseCommand(body string) (command string, args []string, ok bool) {
	var line string
	for _, l := range strings.Split(body, "\n") {
		if strings.TrimSpace(l) != "" {
			line = strings.TrimSpace(l)
			break
		}
	}
	rest, found := strings.CutPrefix(line, commandPrefix)
	if !found || (rest != "" && rest[0] != ' ' && rest[0] != '\t') {
		return "", nil, false
	}
	words := splitWords(rest)
	if len(words) == 0 {
		return "", nil, false
	}
	return strings.ToLower(words[0]), words[1:], true
}

func splitWords(s string) []string {
	var words []string
	var cur strings.Builder
	inQuote, has := false, false
	flush := func() {
		if has {
			words = append(words, cur.String())
			cur.Reset()
			has = false
		}
	}
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			has = true
		case (r == ' ' || r == '\t') && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	flush()
	return words
}

func quoteArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t") || a == "" {
			a = `"` + a + `"`
		}
		out[i] = a
	}
	return out
}

// PollEvents is the fallback for projects that cannot receive webhooks. It
// returns pr_opened and pr_updated for open pull requests changed after since
// and a command or comment event for each comment on an open pull request
// created after since, oldest first, with the watermark to pass next time.
// A pull request touched only by a comment shows up as pr_updated too: consumers
// dedupe on the head sha.
func (a *Adapter) PollEvents(ctx context.Context, since time.Time) ([]Event, time.Time, error) {
	watermark := since
	var events []Event
	open := map[int]bool{}
	err := a.pages(ctx, "poll pull requests", a.repoPath("/pulls"), url.Values{"state": {"open"}, "sort": {"updated"}, "direction": {"desc"}}, maxPages, func(raw json.RawMessage) (bool, error) {
		var p prPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return true, fmt.Errorf("github: poll pull requests: decode: %w", err)
		}
		if !p.UpdatedAt.After(since) {
			return true, nil
		}
		open[p.Number] = true
		kind := "pr_updated"
		if p.CreatedAt.After(since) {
			kind = "pr_opened"
		}
		events = append(events, Event{ScmEvent: common.ScmEvent{
			Kind: kind, Repo: a.fullName(), PRID: strconv.Itoa(p.Number), Ref: p.Head.Ref, SHA: p.Head.SHA,
		}})
		watermark = later(watermark, p.UpdatedAt)
		return false, nil
	})
	if err != nil {
		return nil, since, err
	}
	q := url.Values{"since": {since.UTC().Format(time.RFC3339)}, "sort": {"created"}, "direction": {"asc"}}
	err = a.pages(ctx, "poll comments", a.repoPath("/issues/comments"), q, maxPages, func(raw json.RawMessage) (bool, error) {
		var c issueComment
		if err := json.Unmarshal(raw, &c); err != nil {
			return true, fmt.Errorf("github: poll comments: decode: %w", err)
		}
		n := issueNumber(c.IssueURL)
		if !c.CreatedAt.After(since) || !open[n] {
			return false, nil
		}
		base := common.ScmEvent{Repo: a.fullName(), PRID: strconv.Itoa(n), Actor: c.User.Login}
		events = append(events, commentEvent(base, c.Body))
		watermark = later(watermark, c.CreatedAt)
		return false, nil
	})
	if err != nil {
		return nil, since, err
	}
	sort.SliceStable(events, func(i, j int) bool { return commentRank(events[i]) < commentRank(events[j]) })
	return events, watermark, nil
}

// commentRank puts pull request events before the comments made on them.
func commentRank(e Event) int {
	if e.Kind == "pr_opened" || e.Kind == "pr_updated" {
		return 0
	}
	return 1
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func issueNumber(issueURL string) int {
	i := strings.LastIndex(issueURL, "/")
	if i < 0 {
		return 0
	}
	n, _ := strconv.Atoi(issueURL[i+1:])
	return n
}
