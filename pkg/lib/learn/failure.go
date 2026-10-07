package learn

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

var (
	reTimestamp = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[t ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:z|[+-]\d{2}:?\d{2})?`)
	reUUID      = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reULID      = regexp.MustCompile(`\b[0-9a-hjkmnp-tv-z]{26}\b`)
	reHex       = regexp.MustCompile(`\b(?:0x)?[0-9a-f]{8,}\b`)
	reDuration  = regexp.MustCompile(`\b\d+(?:\.\d+)?\s?(?:ns|us|µs|ms|s|m|h|sec|secs|seconds|minutes)\b`)
	rePID       = regexp.MustCompile(`\b(pid|port|attempt|try|retry|line)[ =:#]+\d+`)
	reSpace     = regexp.MustCompile(`\s+`)
)

// Signature normalises a failure message so the same failure looks the same
// across runs: it is lower-cased and redacted, and timestamps, ids, hex
// digests, durations and attempt counters become placeholders. Hosts and ports
// stay, because the host that refused a connection is the signal.
func Signature(msg string) string {
	s := strings.ToLower(redact.String(msg))
	s = reTimestamp.ReplaceAllString(s, "<ts>")
	s = reUUID.ReplaceAllString(s, "<id>")
	s = reULID.ReplaceAllString(s, "<id>")
	s = reHex.ReplaceAllString(s, "<id>")
	s = reDuration.ReplaceAllString(s, "<dur>")
	s = rePID.ReplaceAllString(s, "$1 <n>")
	s = reSpace.ReplaceAllString(strings.TrimSpace(s), " ")
	if len(s) > 200 {
		s = strings.ToValidUTF8(s[:200], "")
	}
	return s
}

type failureKey struct {
	class common.Classification
	sig   string
}

// detectFailures proposes, for every classified failure signature seen in at
// least FailureMinRuns distinct runs, a MEMORY entry and a strategy note. Product
// failures are what the system is for and never become a proposal.
func (e *Engine) detectFailures(ctx context.Context, projectID string) ([]Proposal, error) {
	obs, err := e.d.Store.Failures(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("learn: read failures: %w", err)
	}
	groups := map[failureKey][]FailureObs{}
	var order []failureKey
	for _, f := range obs {
		if f.Classification == common.ClassProduct {
			continue
		}
		k := failureKey{f.Classification, f.Signature}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], f)
	}
	slices.SortFunc(order, func(a, b failureKey) int {
		if c := strings.Compare(string(a.class), string(b.class)); c != 0 {
			return c
		}
		return strings.Compare(a.sig, b.sig)
	})
	var created []Proposal
	var errs []error
	for _, k := range order {
		g := groups[k]
		if distinctRuns(g, func(f FailureObs) string { return f.RunID }) < e.cfg.FailureMinRuns {
			continue
		}
		ev := make([]Evidence, 0, len(g))
		for _, f := range g {
			ev = append(ev, Evidence{RunID: f.RunID, CaseID: f.CaseID, Excerpt: f.Excerpt})
		}
		p, err := e.create(ctx, projectID, KindFailurePattern, ev, failureDraft(k, g))
		if p != nil {
			created = append(created, *p)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return created, errors.Join(errs...)
}

func distinctRuns[T any](items []T, run func(T) string) int {
	seen := map[string]bool{}
	for _, it := range items {
		seen[run(it)] = true
	}
	return len(seen)
}

func failureDraft(k failureKey, g []FailureObs) Draft {
	runs := distinctRuns(g, func(f FailureObs) string { return f.RunID })
	d := Draft{
		Signature: "failure:" + string(k.class) + ":" + k.sig,
		Summary:   fmt.Sprintf("%s failure seen in %d runs: %s", k.class, runs, k.sig),
	}
	skill := ""
	for _, f := range g {
		if f.SkillKey != "" {
			skill = f.SkillKey
			break
		}
	}
	fact := fmt.Sprintf("`%s` fails with %q (%d runs)", k.class, k.sig, runs)
	switch k.class {
	case common.ClassEnvironment, common.ClassInfra:
		d.Memory = []MemorySuggestion{{Section: common.MemorySectionEnvironments, Body: fact + "; check the dependency before blaming the product"}}
		d.Note = "Treat this signature as an environment problem: probe the dependency first and report RISK instead of FAIL."
	case common.ClassFlaky:
		d.Memory = []MemorySuggestion{{Section: common.MemorySectionKnownFlakes, Body: fact}}
		d.Note = "Known flake: retry once and report it separately."
		d.weigh(skill, 0.8)
	case common.ClassTestDefect:
		d.Note = "The authored test is at fault: lower the weight of the skill until its template is fixed."
		d.weigh(skill, 0.5)
	}
	return d
}

// weigh adds a strategy body that multiplies the skill's score.
func (d *Draft) weigh(skill string, w float64) {
	if skill == "" {
		return
	}
	d.SkillKey = skill
	d.StrategyBody = &common.StrategyBody{
		Key:     "learned-weight-" + skill,
		Title:   fmt.Sprintf("Weight %s by %.1f after repeated failures", skill, w),
		Status:  common.StrategyStatusDraft,
		Weights: map[string]float64{skill: w},
	}
}
