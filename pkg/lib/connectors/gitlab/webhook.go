package gitlab

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	// TokenHeader carries the secret token configured on the GitLab webhook.
	TokenHeader = "X-Gitlab-Token"
	// Command is the prefix of a merge request note that asks for a run.
	Command = "/forge-qa"

	maxWebhookBody = 1 << 20
)

// Event kinds a delivery decodes to; they are the values of common.ScmEvent.Kind.
const (
	KindPROpened  = "pr_opened"
	KindPRUpdated = "pr_updated"
	KindPush      = "push"
	KindComment   = "comment"
)

// Event is a verified delivery with the fields the port event has no room for.
// The embedded ScmEvent is what WebhookVerify returns: Ref is the source
// branch and SHA the head commit.
type Event struct {
	common.ScmEvent
	// HeadSHA is the head commit of the merge request or the pushed commit.
	HeadSHA string `json:"headSha,omitempty"`
	// Branch is the merge request source branch or the pushed branch.
	Branch string `json:"branch,omitempty"`
	// TicketKey is the first tracker key found in the branch, title or description.
	TicketKey string `json:"ticketKey,omitempty"`
	// Action is GitLab's merge request action (open, reopen, update, merge).
	Action string `json:"action,omitempty"`
	// Command is the text after /forge-qa in a note event.
	Command string `json:"command,omitempty"`
}

type hookProject struct {
	PathWithNamespace string `json:"path_with_namespace"`
}

type hookMR struct {
	IID          int    `json:"iid"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	SourceBranch string `json:"source_branch"`
	Action       string `json:"action"`
	LastCommit   struct {
		ID string `json:"id"`
	} `json:"last_commit"`
}

type hookPayload struct {
	ObjectKind string      `json:"object_kind"`
	Project    hookProject `json:"project"`
	User       struct {
		Username string `json:"username"`
	} `json:"user"`
	UserUsername string `json:"user_username"`
	Ref          string `json:"ref"`
	CheckoutSHA  string `json:"checkout_sha"`
	After        string `json:"after"`
	Commits      []struct {
		Message string `json:"message"`
	} `json:"commits"`
	ObjectAttributes json.RawMessage `json:"object_attributes"`
	MergeRequest     *hookMR         `json:"merge_request"`
}

var eventHeaderKinds = map[string]string{
	"Merge Request Hook": "merge_request",
	"Push Hook":          "push",
	"Note Hook":          "note",
}

// WebhookVerify implements ports.Scm. It compares X-Gitlab-Token with the
// configured token in constant time and decodes merge_request (open, reopen,
// update, merge), push and note (a /forge-qa command on a merge request) events.
// A wrong or missing token returns ErrBadSignature; a verified delivery the
// pipeline does not act on returns ErrUnsupportedEvent.
func (a *Adapter) WebhookVerify(ctx context.Context, r *http.Request) (common.ScmEvent, error) {
	ev, err := a.ParseWebhook(ctx, r)
	if err != nil {
		return common.ScmEvent{}, err
	}
	return ev.ScmEvent, nil
}

// ParseWebhook is WebhookVerify with the full Event.
func (a *Adapter) ParseWebhook(_ context.Context, r *http.Request) (Event, error) {
	if !a.tokenMatches(r.Header.Get(TokenHeader)) {
		return Event{}, ErrBadSignature
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		return Event{}, fmt.Errorf("gitlab: read webhook body: %w", err)
	}
	if len(body) > maxWebhookBody {
		return Event{}, fmt.Errorf("%w: gitlab webhook body is over %d bytes", ports.ErrInvalid, maxWebhookBody)
	}
	var p hookPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return Event{}, fmt.Errorf("%w: gitlab webhook body: %v", ports.ErrInvalid, err)
	}
	kind := p.ObjectKind
	if kind == "" {
		kind = eventHeaderKinds[r.Header.Get("X-Gitlab-Event")]
	}
	switch kind {
	case "merge_request":
		return decodeMergeRequest(p)
	case "push":
		return decodePush(p)
	case "note":
		return decodeNote(p)
	}
	return Event{}, fmt.Errorf("%w: %q", ErrUnsupportedEvent, kind)
}

// tokenMatches compares digests so neither the length nor the content of the
// configured token shows in the timing. An unset token matches nothing.
func (a *Adapter) tokenMatches(got string) bool {
	if a.webhook.Empty() || got == "" {
		return false
	}
	want := sha256.Sum256([]byte(a.webhook.Reveal()))
	have := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(want[:], have[:]) == 1
}

func decodeMergeRequest(p hookPayload) (Event, error) {
	var attrs hookMR
	if err := json.Unmarshal(p.ObjectAttributes, &attrs); err != nil {
		return Event{}, fmt.Errorf("%w: gitlab merge_request attributes: %v", ports.ErrInvalid, err)
	}
	var kind string
	switch attrs.Action {
	case "open", "reopen":
		kind = KindPROpened
	case "update", "merge":
		kind = KindPRUpdated
	default:
		return Event{}, fmt.Errorf("%w: merge_request action %q", ErrUnsupportedEvent, attrs.Action)
	}
	return Event{
		ScmEvent: common.ScmEvent{
			Kind:  kind,
			Repo:  p.Project.PathWithNamespace,
			PRID:  fmt.Sprint(attrs.IID),
			Ref:   attrs.SourceBranch,
			SHA:   attrs.LastCommit.ID,
			Actor: p.User.Username,
		},
		HeadSHA:   attrs.LastCommit.ID,
		Branch:    attrs.SourceBranch,
		TicketKey: ExtractTicketKey(attrs.SourceBranch, attrs.Title, attrs.Description),
		Action:    attrs.Action,
	}, nil
}

func decodePush(p hookPayload) (Event, error) {
	branch, ok := strings.CutPrefix(p.Ref, "refs/heads/")
	if !ok || branch == "" {
		return Event{}, fmt.Errorf("%w: push to %q is not a branch", ErrUnsupportedEvent, p.Ref)
	}
	sha := p.CheckoutSHA
	if sha == "" {
		sha = p.After
	}
	texts := []string{branch}
	for _, c := range p.Commits {
		texts = append(texts, c.Message)
	}
	return Event{
		ScmEvent: common.ScmEvent{
			Kind:  KindPush,
			Repo:  p.Project.PathWithNamespace,
			Ref:   branch,
			SHA:   sha,
			Actor: p.UserUsername,
		},
		HeadSHA:   sha,
		Branch:    branch,
		TicketKey: ExtractTicketKey(texts...),
	}, nil
}

func decodeNote(p hookPayload) (Event, error) {
	var attrs struct {
		Note         string `json:"note"`
		NoteableType string `json:"noteable_type"`
	}
	if err := json.Unmarshal(p.ObjectAttributes, &attrs); err != nil {
		return Event{}, fmt.Errorf("%w: gitlab note attributes: %v", ports.ErrInvalid, err)
	}
	if attrs.NoteableType != "MergeRequest" || p.MergeRequest == nil {
		return Event{}, fmt.Errorf("%w: note on %q", ErrUnsupportedEvent, attrs.NoteableType)
	}
	cmd, ok := parseCommand(attrs.Note)
	if !ok {
		return Event{}, fmt.Errorf("%w: note without a %s command", ErrUnsupportedEvent, Command)
	}
	mr := p.MergeRequest
	return Event{
		ScmEvent: common.ScmEvent{
			Kind:  KindComment,
			Repo:  p.Project.PathWithNamespace,
			PRID:  fmt.Sprint(mr.IID),
			Ref:   mr.SourceBranch,
			SHA:   mr.LastCommit.ID,
			Actor: p.User.Username,
		},
		HeadSHA:   mr.LastCommit.ID,
		Branch:    mr.SourceBranch,
		TicketKey: ExtractTicketKey(mr.SourceBranch, mr.Title, mr.Description),
		Command:   cmd,
	}, nil
}

// parseCommand finds a line that starts with /forge-qa and returns the text after it.
func parseCommand(note string) (string, bool) {
	for _, line := range strings.Split(note, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, Command)
		if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		return strings.TrimSpace(rest), true
	}
	return "", false
}

var ticketKeyRE = regexp.MustCompile(`\b[A-Z][A-Z0-9_]+-[0-9]+\b`)

// ExtractTicketKey returns the first tracker key (PROJ-123) found in texts,
// searched in the order given: pass the branch name first, then the title, then
// the description. It returns "" when none matches.
func ExtractTicketKey(texts ...string) string {
	for _, t := range texts {
		if k := ticketKeyRE.FindString(t); k != "" {
			return k
		}
	}
	return ""
}

func decode(raw []byte, out any) error {
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("gitlab: decode response: %w", err)
	}
	return nil
}
