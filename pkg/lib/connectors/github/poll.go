package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// PollState is what Poll remembers between calls. The poller persists it (a
// zero value is a first run).
type PollState struct {
	// PRs maps an open pull request id to the head sha last seen.
	PRs map[string]string `json:"prs,omitempty"`
	// Since is the creation time of the newest issue comment already handled.
	Since time.Time `json:"since,omitempty"`
	// LastCommentID is the newest comment id already handled.
	LastCommentID int64 `json:"lastCommentId,omitempty"`
}

// Poll is the fallback for a repository that cannot reach a webhook endpoint.
// It lists the open pull requests and the issue comments created since the last
// poll and returns what a webhook delivery would have: pr_opened for a new pull
// request, pr_updated when its head moved, pr_closed when it left the open list,
// and command events for /forge-qa comments on open pull requests. The first poll
// (empty state) reports every open pull request as opened and no comment.
func (a *Adapter) Poll(ctx context.Context, st PollState) ([]Event, PollState, error) {
	now := a.clock.Now()
	prs, err := a.ListPRs(ctx)
	if err != nil {
		return nil, st, err
	}
	next := PollState{PRs: make(map[string]string, len(prs)), Since: st.Since, LastCommentID: st.LastCommentID}
	var events []Event
	for _, pr := range prs {
		next.PRs[pr.ID] = pr.HeadSHA
		kind := ""
		switch old, known := st.PRs[pr.ID]; {
		case !known:
			kind = "pr_opened"
		case old != pr.HeadSHA:
			kind = "pr_updated"
		}
		if kind != "" {
			events = append(events, Event{ScmEvent: common.ScmEvent{Kind: kind, Repo: a.fullName(), PRID: pr.ID, Ref: pr.Head, SHA: pr.HeadSHA}})
		}
	}
	closed := make([]string, 0)
	for id := range st.PRs {
		if _, open := next.PRs[id]; !open {
			closed = append(closed, id)
		}
	}
	sort.Strings(closed)
	for _, id := range closed {
		events = append(events, Event{ScmEvent: common.ScmEvent{Kind: EventPRClosed, Repo: a.fullName(), PRID: id}})
	}

	if st.Since.IsZero() {
		next.Since = now
		return events, next, nil
	}
	cmds, newest, err := a.pollCommands(ctx, st, next.PRs)
	if err != nil {
		return nil, st, err
	}
	events = append(events, cmds...)
	if newest.id > next.LastCommentID {
		next.LastCommentID = newest.id
	}
	if newest.at.After(next.Since) {
		next.Since = newest.at
	}
	return events, next, nil
}

type newestComment struct {
	id int64
	at time.Time
}

func (a *Adapter) pollCommands(ctx context.Context, st PollState, open map[string]string) ([]Event, newestComment, error) {
	var (
		out    []Event
		newest newestComment
	)
	q := url.Values{"since": {st.Since.UTC().Format(time.RFC3339)}, "sort": {"created"}, "direction": {"asc"}}
	err := a.pages(ctx, request{method: http.MethodGet, path: a.repoPath("/issues/comments"), query: q}, func(b []byte) (bool, error) {
		var page []struct {
			ID        int64     `json:"id"`
			Body      string    `json:"body"`
			IssueURL  string    `json:"issue_url"`
			CreatedAt time.Time `json:"created_at"`
			User      struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := decode(b, &page); err != nil {
			return true, err
		}
		for _, c := range page {
			if c.ID <= st.LastCommentID {
				continue
			}
			if c.ID > newest.id {
				newest.id = c.ID
			}
			if c.CreatedAt.After(newest.at) {
				newest.at = c.CreatedAt
			}
			cmd, args, ok := ParseCommand(c.Body)
			prID := c.IssueURL[strings.LastIndex(c.IssueURL, "/")+1:]
			if _, isOpen := open[prID]; !ok || !isOpen {
				continue
			}
			out = append(out, Event{
				ScmEvent: common.ScmEvent{Kind: EventCommand, Repo: a.fullName(), PRID: prID, Actor: c.User.Login},
				Command:  cmd, Args: args,
			})
		}
		return false, nil
	})
	if err != nil {
		return nil, newestComment{}, fmt.Errorf("github: poll comments: %w", err)
	}
	return out, newest, nil
}

func (a *Adapter) fullName() string { return a.cfg.Owner + "/" + a.cfg.Repo }
