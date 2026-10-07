package github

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
)

// maxHookBody is GitHub's webhook payload limit.
const maxHookBody = 25 << 20

// Event kinds a delivery decodes to, beyond the common.ScmEvent kinds
// pr_opened, pr_updated and push.
const (
	// EventPRClosed is a pull_request delivery with action closed.
	EventPRClosed = "pr_closed"
	// EventCommand is an issue_comment on a pull request that starts with /forge-qa.
	EventCommand = "command"
)

var (
	// ErrBadSignature means X-Hub-Signature-256 is missing or does not match the
	// body. It matches ports.ErrInvalid too.
	ErrBadSignature = fmt.Errorf("github: webhook signature mismatch: %w", ports.ErrInvalid)
	// ErrEventIgnored means the delivery is signed and well formed but not one the
	// connector acts on (a ping, an issue comment without a command, an event
	// type outside the list). A receiver answers 202 and does nothing.
	ErrEventIgnored = errors.New("github: webhook event ignored")
)

// Event is a verified delivery. For a command, ScmEvent.Kind is "command" and
// Command and Args hold what the person typed after /forge-qa.
type Event struct {
	common.ScmEvent
	Command string
	Args    string
}

type hookPayload struct {
	Action      string `json:"action"`
	Number      int    `json:"number"`
	Ref         string `json:"ref"`
	After       string `json:"after"`
	Deleted     bool   `json:"deleted"`
	PullRequest *struct {
		Number int `json:"number"`
		Head   struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
	Issue *struct {
		Number      int              `json:"number"`
		PullRequest *json.RawMessage `json:"pull_request"`
	} `json:"issue"`
	Comment *struct {
		Body string `json:"body"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"comment"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
	Pusher struct {
		Name string `json:"name"`
	} `json:"pusher"`
}

// WebhookVerify checks X-Hub-Signature-256 and decodes the delivery. A command
// comes back as Kind "command" with Ref set to the command name; Verify returns
// the same event with Command and Args as fields.
func (a *Adapter) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	ev, err := a.Verify(ctx, r)
	if err != nil {
		return common.ScmEvent{}, err
	}
	out := ev.ScmEvent
	if ev.Kind == EventCommand {
		out.Ref = ev.Command
	}
	return out, nil
}

// Verify checks the signature and decodes the delivery into an Event.
func (a *Adapter) Verify(ctx context.Context, r *http.Request) (Event, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxHookBody+1))
	if err != nil {
		return Event{}, fmt.Errorf("github: read webhook body: %w", err)
	}
	if len(body) > maxHookBody {
		return Event{}, fmt.Errorf("%w: webhook body is larger than 25 MiB", ports.ErrInvalid)
	}
	if err := a.checkSignature(ctx, r.Header.Get("X-Hub-Signature-256"), body); err != nil {
		return Event{}, err
	}
	return decodeDelivery(r.Header.Get("X-GitHub-Event"), body)
}

func (a *Adapter) checkSignature(ctx context.Context, header string, body []byte) error {
	if a.webhookSecret == nil {
		return ErrBadSignature
	}
	secret, err := a.webhookSecret(ctx)
	if err != nil {
		return fmt.Errorf("github: resolve webhook secret: %w", err)
	}
	hexSum, ok := strings.CutPrefix(header, "sha256=")
	if !ok || secret == "" {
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

// Sign returns the X-Hub-Signature-256 header value for body; tests and
// replay tools use it to build deliveries.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func decodeDelivery(kind string, body []byte) (Event, error) {
	if kind == "" {
		return Event{}, fmt.Errorf("%w: X-GitHub-Event header is missing", ports.ErrInvalid)
	}
	var p hookPayload
	if err := decode(body, &p); err != nil {
		return Event{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	actor := p.Sender.Login
	base := common.ScmEvent{Repo: p.Repository.FullName, Actor: actor}
	switch kind {
	case "pull_request":
		if p.PullRequest == nil {
			return Event{}, fmt.Errorf("%w: pull_request delivery without pull_request", ports.ErrInvalid)
		}
		switch p.Action {
		case "opened", "reopened":
			base.Kind = "pr_opened"
		case "synchronize":
			base.Kind = "pr_updated"
		case "closed":
			base.Kind = EventPRClosed
		default:
			return Event{}, fmt.Errorf("%w: pull_request %s", ErrEventIgnored, p.Action)
		}
		base.PRID, base.Ref, base.SHA = strconv.Itoa(p.PullRequest.Number), p.PullRequest.Head.Ref, p.PullRequest.Head.SHA
		return Event{ScmEvent: base}, nil
	case "push":
		if p.Deleted {
			return Event{}, fmt.Errorf("%w: branch deleted", ErrEventIgnored)
		}
		base.Kind, base.Ref, base.SHA = "push", p.Ref, p.After
		if base.Actor == "" {
			base.Actor = p.Pusher.Name
		}
		return Event{ScmEvent: base}, nil
	case "issue_comment":
		if p.Action != "created" || p.Issue == nil || p.Issue.PullRequest == nil || p.Comment == nil {
			return Event{}, fmt.Errorf("%w: issue_comment %s outside a pull request", ErrEventIgnored, p.Action)
		}
		cmd, args, ok := ParseCommand(p.Comment.Body)
		if !ok {
			return Event{}, fmt.Errorf("%w: comment without a /forge-qa command", ErrEventIgnored)
		}
		base.Kind, base.PRID = EventCommand, strconv.Itoa(p.Issue.Number)
		if p.Comment.User.Login != "" {
			base.Actor = p.Comment.User.Login
		}
		return Event{ScmEvent: base, Command: cmd, Args: args}, nil
	}
	return Event{}, fmt.Errorf("%w: %s", ErrEventIgnored, kind)
}

// ParseCommand finds a /forge-qa command in a comment body. The command is the
// first word after the prefix, lower-cased; Args is the rest of that line.
func ParseCommand(body string) (cmd, args string, ok bool) {
	const prefix = "/forge-qa"
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if len(line) < len(prefix) || !strings.EqualFold(line[:len(prefix)], prefix) {
			continue
		}
		rest := line[len(prefix):]
		if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return "", "", false
		}
		return strings.ToLower(fields[0]), strings.Join(fields[1:], " "), true
	}
	return "", "", false
}
