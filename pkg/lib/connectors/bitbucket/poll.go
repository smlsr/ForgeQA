package bitbucket

import (
	"context"
	"time"
)

// PollResult is what Poll found since a watermark and the watermark to pass next time.
type PollResult struct {
	Events    []Event   `json:"events"`
	Watermark time.Time `json:"watermark"`
}

// Poll is the webhook-free path. It lists the open pull requests and returns
// pr_opened for one created after since and pr_updated for one updated after it.
// For an open pull request that did not change, it lists the commits on its
// branch and returns a push event when one is newer than since. The new
// watermark is the newest timestamp seen (since when nothing is newer), so feeding
// it back returns each change once. A zero since is the baseline: every open
// pull request is reported.
func (a *Adapter) Poll(ctx context.Context, since time.Time) (PollResult, error) {
	prs, err := a.be.listPRs(ctx)
	if err != nil {
		return PollResult{}, err
	}
	res := PollResult{Events: []Event{}, Watermark: since}
	bump := func(t time.Time) {
		if t.After(res.Watermark) {
			res.Watermark = t
		}
	}
	for _, p := range prs {
		ev := Event{
			Repo:      a.be.repoName(),
			PRID:      p.ID,
			HeadSHA:   p.HeadSHA,
			Branch:    p.Head,
			Base:      p.Base,
			TicketKey: ExtractTicketKey(a.cfg.JiraKey, p.Head, p.Title, p.Description),
			Actor:     p.Author,
		}
		switch {
		case p.CreatedAt.After(since):
			ev.Kind = KindPROpened
			res.Events = append(res.Events, ev)
			bump(p.CreatedAt)
			bump(p.UpdatedAt)
			continue
		case p.UpdatedAt.After(since):
			ev.Kind = KindPRUpdated
			res.Events = append(res.Events, ev)
			bump(p.UpdatedAt)
			continue
		}
		commits, err := a.be.prCommits(ctx, p.ID)
		if err != nil {
			return PollResult{}, err
		}
		var newest commitInfo
		for _, c := range commits {
			if c.Date.After(since) && c.Date.After(newest.Date) {
				newest = c
			}
		}
		if newest.SHA != "" {
			ev.Kind, ev.HeadSHA = KindPush, newest.SHA
			res.Events = append(res.Events, ev)
			bump(newest.Date)
		}
	}
	return res, nil
}
