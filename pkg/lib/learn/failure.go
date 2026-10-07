package learn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// maxEvidence bounds the evidence list of one proposal.
const maxEvidence = 20

var (
	reUUID      = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reTimestamp = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[t ]\d{2}:\d{2}:\d{2}(\.\d+)?(z|[+-]\d{2}:?\d{2})?`)
	reHex       = regexp.MustCompile(`0x[0-9a-f]+|\b[0-9a-f]{16,}\b`)
	reDuration  = regexp.MustCompile(`\b\d+(\.\d+)?\s?(ms|us|µs|ns|s|sec|secs|seconds|m|min|minutes)\b`)
	reLongInt   = regexp.MustCompile(`\b\d{6,}\b`)
)

// failureSignature reduces a failure message to the part that repeats: its
// first non-empty line, redacted, lower case, with identifiers, timestamps, durations and
// long numbers replaced. Hosts and ports stay, because they say where it failed.
func failureSignature(msg string) string {
	line := ""
	for _, l := range strings.Split(msg, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			line = l
			break
		}
	}
	line = strings.ToLower(redact.String(line))
	line = reUUID.ReplaceAllString(line, "<id>")
	line = reTimestamp.ReplaceAllString(line, "<time>")
	line = reHex.ReplaceAllString(line, "<hex>")
	line = reDuration.ReplaceAllString(line, "<duration>")
	line = reLongInt.ReplaceAllString(line, "<n>")
	line = strings.Join(strings.Fields(line), " ")
	if r := []rune(line); len(r) > 160 {
		line = string(r[:160])
	}
	return line
}

func signatureHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

// learnableClass maps a failure classification to the MEMORY section that
// records it. Product failures are real defects and test defects are the
// author's to fix, so neither is hidden behind a memory entry.
func learnableClass(c common.Classification) (common.MemorySection, bool) {
	switch c {
	case common.ClassEnvironment, common.ClassInfra:
		return common.MemorySectionEnvironments, true
	case common.ClassFlaky:
		return common.MemorySectionKnownFlakes, true
	}
	return "", false
}

type failureGroup struct {
	class   common.Classification
	sig     string
	records []FailureRecord
	runs    map[string]bool
}

// detectFailurePatterns proposes a MEMORY entry and a strategy note for every
// classified failure signature seen in at least MinFailureRuns runs.
func (e *Engine) detectFailurePatterns(ctx context.Context, projectID string) (Report, error) {
	fails, err := e.deps.Source.Failures(ctx, projectID)
	if err != nil {
		return Report{}, fmt.Errorf("learn: read failures of %s: %w", projectID, err)
	}
	groups := map[string]*failureGroup{}
	var order []string
	for _, f := range fails {
		if _, ok := learnableClass(f.Classification); !ok || f.RunID == "" {
			continue
		}
		sig := failureSignature(f.Message)
		if sig == "" {
			continue
		}
		key := string(f.Classification) + "|" + sig
		g, ok := groups[key]
		if !ok {
			g = &failureGroup{class: f.Classification, sig: sig, runs: map[string]bool{}}
			groups[key] = g
			order = append(order, key)
		}
		g.records = append(g.records, f)
		g.runs[f.RunID] = true
	}
	sort.Strings(order)
	var rep Report
	var errs []error
	for _, key := range order {
		g := groups[key]
		if len(g.runs) < e.opts.MinFailureRuns {
			continue
		}
		r, err := e.proposeFailurePattern(ctx, projectID, g)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		rep.add(r)
	}
	return rep, joinErrors(errs)
}

func (e *Engine) proposeFailurePattern(ctx context.Context, projectID string, g *failureGroup) (Report, error) {
	section, _ := learnableClass(g.class)
	seen := map[string]bool{}
	var ev []Evidence
	sort.SliceStable(g.records, func(i, j int) bool {
		if g.records[i].RunID != g.records[j].RunID {
			return g.records[i].RunID < g.records[j].RunID
		}
		return g.records[i].CaseID < g.records[j].CaseID
	})
	for _, r := range g.records {
		k := r.RunID + "/" + r.CaseID
		if seen[k] || len(ev) >= maxEvidence {
			continue
		}
		seen[k] = true
		ev = append(ev, Evidence{RunID: r.RunID, CaseID: r.CaseID, Excerpt: r.Message})
	}
	signature := fmt.Sprintf("failure:%s:%s", g.class, signatureHash(g.sig))
	return e.submit(ctx, projectID, KindFailurePattern, signature, ev, func() (Draft, error) {
		n := len(g.runs)
		var body, note string
		if section == common.MemorySectionKnownFlakes {
			body = fmt.Sprintf("`%s` failed and passed again in %d runs: a known flake, not a product defect.", g.sig, n)
			note = fmt.Sprintf("Retry and quarantine tests that fail with `%s` before counting them against a ticket.", g.sig)
		} else {
			body = fmt.Sprintf("`%s` failed %d runs and was classified %s: the environment is the cause, not the change under test.", g.sig, n, g.class)
			note = fmt.Sprintf("Check the environment capability behind `%s` before blaming the change under test.", g.sig)
		}
		return Draft{
			Summary:      fmt.Sprintf("Record the recurring %s failure `%s` in MEMORY %s.", g.class, g.sig, section),
			Memory:       &MemoryDraft{Section: section, Body: body},
			StrategyNote: note,
			Facts: map[string]string{
				"classification": string(g.class), "signature": g.sig, "runs": fmt.Sprint(n),
			},
		}, nil
	})
}
