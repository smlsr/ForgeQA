package gitlab

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Poller is the fallback for a GitLab that cannot reach the webhook endpoint. It
// lists the open merge requests and reports the ones it has not seen (pr_opened)
// and the ones whose head commit moved (pr_updated), as the same Event a webhook
// produces. It keeps the last head per merge request in memory, so the first
// Poll after a restart reports every open merge request as opened; consumers
// are idempotent by (prId, headSha). It is safe for concurrent use.
type Poller struct {
	a    *Adapter
	mu   sync.Mutex
	seen map[string]string
}

// NewPoller returns a poller with no history.
func (a *Adapter) NewPoller() *Poller { return &Poller{a: a, seen: map[string]string{}} }

// Poll reads the open merge requests once and returns what changed since the
// previous call, ordered by merge request number.
func (p *Poller) Poll(ctx context.Context) ([]Event, error) {
	mrs, err := p.a.listMRs(ctx, url.Values{})
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	sort.Slice(mrs, func(i, j int) bool { return mrs[i].IID < mrs[j].IID })
	current := make(map[string]string, len(mrs))
	var events []Event
	for _, m := range mrs {
		id := strconv.Itoa(m.IID)
		current[id] = m.SHA
		prev, known := p.seen[id]
		var kind string
		switch {
		case !known:
			kind = KindPROpened
		case prev != m.SHA:
			kind = KindPRUpdated
		default:
			continue
		}
		events = append(events, Event{
			ScmEvent:  common.ScmEvent{Kind: kind, Repo: p.a.cfg.ProjectPath, PRID: id, Ref: m.SourceBranch, SHA: m.SHA},
			HeadSHA:   m.SHA,
			Branch:    m.SourceBranch,
			TicketKey: ExtractTicketKey(m.SourceBranch, m.Title, m.Description),
		})
	}
	p.seen = current
	return events, nil
}
