package memory

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func runSource(runID string) common.MemorySource {
	return common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: runID}
}

func (e *Engine) learn(ctx context.Context, projectID, runID string, section common.MemorySection, body string) (common.MemoryEntry, error) {
	return e.ProposeFact(ctx, projectID, section, body, runSource(runID))
}

// TestCommandPassed is the S09 hook: a test command that ran green becomes a
// test_commands proposal. The same command seen in another run raises its
// confidence.
func (e *Engine) TestCommandPassed(ctx context.Context, projectID, runID, command string) (common.MemoryEntry, error) {
	if strings.TrimSpace(command) == "" {
		return common.MemoryEntry{}, fmt.Errorf("%w: a test command is required", ports.ErrInvalid)
	}
	return e.learn(ctx, projectID, runID, common.MemorySectionTestCommands, "`"+strings.TrimSpace(command)+"`")
}

// FlakyTestDetected proposes a known_flakes entry for a test that failed and
// then passed on retry.
func (e *Engine) FlakyTestDetected(ctx context.Context, projectID, runID, test, detail string) (common.MemoryEntry, error) {
	return e.learn(ctx, projectID, runID, common.MemorySectionKnownFlakes, named(test, "flaked", detail))
}

// EnvironmentQuirk proposes an environments entry, for example a probe that
// flaps or a capability that is missing.
func (e *Engine) EnvironmentQuirk(ctx context.Context, projectID, runID, environment, quirk string) (common.MemoryEntry, error) {
	return e.learn(ctx, projectID, runID, common.MemorySectionEnvironments, named(environment, "", quirk))
}

// RouteDiscovered proposes a voice entry for a SIP route the run found.
func (e *Engine) RouteDiscovered(ctx context.Context, projectID, runID, route, detail string) (common.MemoryEntry, error) {
	return e.learn(ctx, projectID, runID, common.MemorySectionVoice, named(route, "route", detail))
}

// StrategyDecided proposes a strategies entry for a selection decision or its outcome.
func (e *Engine) StrategyDecided(ctx context.Context, projectID, runID, decision string) (common.MemoryEntry, error) {
	return e.learn(ctx, projectID, runID, common.MemorySectionStrategies, decision)
}

func named(subject, verb, detail string) string {
	subject, detail = strings.TrimSpace(subject), strings.TrimSpace(detail)
	var b strings.Builder
	if subject != "" {
		b.WriteString("`" + subject + "`")
	}
	if verb != "" {
		b.WriteString(" " + verb)
	}
	if detail != "" {
		if b.Len() > 0 {
			b.WriteString(": ")
		}
		b.WriteString(detail)
	}
	return strings.TrimSpace(b.String())
}

// FactFailed records that the fact an entry states did not hold in runID, for
// example its test command failed. The second failure in two different
// consecutive runs marks the entry stale (Config.StaleAfter runs); a repeat
// inside one run counts once. It reports whether the entry is now stale.
// Strikes live in this process: a restart forgets them, which delays staleness
// and never causes it.
func (e *Engine) FactFailed(ctx context.Context, id, runID, reason string) (bool, error) {
	if _, err := e.cfg.Store.Get(ctx, id); err != nil {
		return false, err
	}
	e.mu.Lock()
	s := e.strikes[id]
	if runID == "" || runID != s.lastRun {
		s.count++
		s.lastRun = runID
	}
	e.strikes[id] = s
	stale := s.count >= e.cfg.StaleAfter
	if stale {
		delete(e.strikes, id)
	}
	e.mu.Unlock()
	if !stale {
		return false, nil
	}
	if reason == "" {
		reason = fmt.Sprintf("failed in %d consecutive runs", e.cfg.StaleAfter)
	}
	return true, e.MarkStale(ctx, id, reason)
}

// FactWorked records that the fact held, which clears its failure count.
func (e *Engine) FactWorked(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.strikes, id)
}

// TestCommandFailed is the S09 hook for a test command that failed: it finds
// the live test_commands entries that state the command and calls FactFailed
// on each. It returns the ids it marked stale.
func (e *Engine) TestCommandFailed(ctx context.Context, projectID, runID, command string) ([]string, error) {
	e.mu.Lock()
	entries, err := e.freshLocked(ctx, projectID)
	e.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var marked []string
	for _, en := range entries {
		if en.Section != common.MemorySectionTestCommands || (en.Status != common.MemoryStatusActive && en.Status != common.MemoryStatusProposed) {
			continue
		}
		if !mentions(en.Body, command) {
			continue
		}
		stale, err := e.FactFailed(ctx, en.ID, runID, "test command failed: "+strings.TrimSpace(command))
		if err != nil {
			return marked, err
		}
		if stale {
			marked = append(marked, en.ID)
		}
	}
	return marked, nil
}

// mentions reports whether body states command, either as the whole entry or
// as a part of a longer sentence.
func mentions(body, command string) bool {
	cmd := Normalize(command)
	return cmd != "" && (strings.Contains(Normalize(body), cmd) || Similarity(body, command) >= DuplicateThreshold)
}
