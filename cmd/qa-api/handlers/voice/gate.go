package voice

import (
	"context"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SkillKey is the skill that switches the voice area on for a project.
const SkillKey = "twoway-voice-e2e"

// DefaultCacheTTL is how long a skill answer is reused before the port is asked again.
const DefaultCacheTTL = 30 * time.Second

type gateEntry struct {
	enabled bool
	until   time.Time
}

// Gate answers whether a project has the twoway skill enabled. It reads through
// ports.Skills, keeps each answer for the TTL, and drops a project's answer when
// com.forgeqa.skill.changed names it.
type Gate struct {
	skills ports.Skills
	ttl    time.Duration
	now    func() time.Time

	mu    sync.Mutex
	cache map[string]gateEntry
}

// NewGate returns a gate over skills. A nil port keeps every project disabled.
func NewGate(skills ports.Skills, ttl time.Duration, now func() time.Time) *Gate {
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	if now == nil {
		now = time.Now
	}
	return &Gate{skills: skills, ttl: ttl, now: now, cache: map[string]gateEntry{}}
}

// Enabled reports whether projectID may use the voice routes. A port error is
// returned and not cached.
func (g *Gate) Enabled(ctx context.Context, projectID string) (bool, error) {
	if g.skills == nil {
		return false, nil
	}
	g.mu.Lock()
	e, ok := g.cache[projectID]
	g.mu.Unlock()
	if ok && g.now().Before(e.until) {
		return e.enabled, nil
	}
	enabled, err := g.skills.Enabled(ctx, projectID, SkillKey)
	if err != nil {
		return false, err
	}
	g.mu.Lock()
	g.cache[projectID] = gateEntry{enabled: enabled, until: g.now().Add(g.ttl)}
	g.mu.Unlock()
	return enabled, nil
}

// Invalidate forgets the cached answer of projectID.
func (g *Gate) Invalidate(projectID string) {
	g.mu.Lock()
	delete(g.cache, projectID)
	g.mu.Unlock()
}

// HandleSkillChanged is the bus handler for com.forgeqa.skill.changed: it drops
// the cached answer of the project in the event when the skill is the twoway one.
func (g *Gate) HandleSkillChanged(_ context.Context, e bus.CloudEvent) error {
	project, _ := e.Data["projectId"].(string)
	key, _ := e.Data["skillKey"].(string)
	if project != "" && key == SkillKey {
		g.Invalidate(project)
	}
	return nil
}
