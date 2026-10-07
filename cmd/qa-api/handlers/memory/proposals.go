package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// ActionScoutApply is the Action of the audit row written for a non-memory
// object an apply created.
const ActionScoutApply = "scout.apply"

const kindMemory = "memory"

// Diff says how a proposal differs from what the project has now.
type Diff struct {
	State   scout.DiffState `json:"state"`
	Current string          `json:"current,omitempty"`
}

// Proposal is one thing the scout proposes, as the API shows it.
type Proposal struct {
	// ID is stable for a stored report: a digest of kind, section and body.
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Section    string  `json:"section,omitempty"`
	Body       string  `json:"body"`
	Confidence float64 `json:"confidence,omitempty"`
	// DiffVsCurrent is the comparison the scout made against the project.
	DiffVsCurrent Diff `json:"diffVsCurrent"`
	// Applied is true once the proposal was applied.
	Applied bool `json:"applied"`
}

// reportDoc is the part of a stored report the API reads. Everything else in
// the document is passed through untouched.
type reportDoc struct {
	Status    string                 `json:"status"`
	Proposals []common.ScoutProposal `json:"proposals"`
	Diff      []scout.DiffEntry      `json:"diff"`
	Applied   []string               `json:"applied"`
}

func parseReport(raw json.RawMessage) (reportDoc, error) {
	var d reportDoc
	if len(raw) == 0 {
		return d, nil
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, fmt.Errorf("stored report is not valid JSON: %w", err)
	}
	return d, nil
}

// status is pending or failed while the worker has not stored a report, and
// done once it has: a worker report carries no status of its own.
func (d reportDoc) status() string {
	switch d.Status {
	case StatusPending, StatusFailed:
		return d.Status
	}
	return StatusDone
}

func proposalID(p common.ScoutProposal) string {
	sum := sha256.Sum256([]byte(p.Kind + "\x00" + p.Section + "\x00" + p.Body))
	return "sp-" + hex.EncodeToString(sum[:6])
}

// proposals lists the report's proposals in report order, without repeats.
func (d reportDoc) proposals() []Proposal {
	out := make([]Proposal, 0, len(d.Proposals))
	seen := map[string]bool{}
	for _, p := range d.Proposals {
		id := proposalID(p)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, Proposal{
			ID: id, Kind: p.Kind, Section: p.Section, Body: p.Body, Confidence: p.Confidence,
			DiffVsCurrent: d.diffOf(p), Applied: slices.Contains(d.Applied, id),
		})
	}
	return out
}

// diffOf finds the scout's comparison of p. A report without one (a proposal
// the scout did not diff) is treated as new.
func (d reportDoc) diffOf(p common.ScoutProposal) Diff {
	for _, e := range d.Diff {
		if e.Kind == p.Kind && e.Section == p.Section && e.Proposed == p.Body {
			return Diff{State: e.State, Current: e.Current}
		}
	}
	return Diff{State: scout.DiffNew}
}

// withFields returns doc with the given top-level keys set and every other key
// kept as it was.
func withFields(doc json.RawMessage, set map[string]any) (json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if len(doc) > 0 {
		if err := json.Unmarshal(doc, &fields); err != nil {
			return nil, err
		}
	}
	for k, v := range set {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		fields[k] = raw
	}
	return json.Marshal(fields)
}

type skippedProposal struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type applyResponse struct {
	Applied []string          `json:"applied"`
	Skipped []skippedProposal `json:"skipped"`
}

// applyScout answers POST /v1/scout/{id}/apply {proposalIds[]}.
//
// A memory proposal becomes a memory entry with status proposed; any other kind
// is created by the Applier, directly and with an audit row, because those
// tables have no status. A proposal that was applied before is left alone and
// not listed, so repeating a request answers 200 with applied: [].
func (h *handler) applyScout(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := h.caller(r)
	if err != nil {
		return err
	}
	var in struct {
		ProposalIDs []string `json:"proposalIds"`
	}
	if err := httpx.DecodeJSON(r, &in, 64<<10, httpx.Strict()); err != nil {
		return err
	}
	if len(in.ProposalIDs) == 0 {
		return httpx.Unprocessable("proposalIds must name at least one proposal")
	}

	h.applyMu.Lock()
	defer h.applyMu.Unlock()
	ctx := r.Context()
	run, err := h.runOf(r, project)
	if err != nil {
		return err
	}
	doc, err := parseReport(run.Report)
	if err != nil {
		return fmt.Errorf("scout run %s: %w", run.ID, err)
	}
	if doc.status() != StatusDone {
		return httpx.Conflict("the scout run has no report to apply")
	}
	byID := map[string]Proposal{}
	for _, p := range doc.proposals() {
		byID[p.ID] = p
	}
	var unknown []string
	for _, id := range in.ProposalIDs {
		if _, ok := byID[id]; !ok {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > 0 {
		return httpx.Unprocessable("unknown proposal ids: " + strings.Join(unknown, ", "))
	}

	resp := applyResponse{Applied: []string{}, Skipped: []skippedProposal{}}
	done := slices.Clone(doc.Applied)
	var failure error
	handled := map[string]bool{}
	for _, id := range in.ProposalIDs {
		if handled[id] || slices.Contains(doc.Applied, id) {
			continue
		}
		handled[id] = true
		p := byID[id]
		reason, err := h.applyOne(r, claims, project, run.ID, p)
		if err != nil {
			failure = err
			break
		}
		if reason != "" {
			resp.Skipped = append(resp.Skipped, skippedProposal{ID: id, Reason: reason})
			continue
		}
		resp.Applied = append(resp.Applied, id)
		done = append(done, id)
	}
	if len(resp.Applied) > 0 {
		updated, err := withFields(run.Report, map[string]any{"applied": done})
		if err == nil {
			err = h.Scout.Update(ctx, project, run.ID, updated)
		}
		if err != nil && failure == nil {
			failure = err
		}
	}
	if failure != nil {
		return failure
	}
	l := log.FromCtx(ctx)
	l.Info().Str("module", "scout").Str("scout_run_id", run.ID).Int("applied", len(resp.Applied)).Int("skipped", len(resp.Skipped)).Msg("scout_applied")
	return httpx.WriteJSON(w, http.StatusOK, resp)
}

// applyOne applies one proposal. A non-empty reason means it was skipped.
func (h *handler) applyOne(r *http.Request, claims common.Claims, project, runID string, p Proposal) (string, error) {
	ctx := r.Context()
	if p.Kind == kindMemory {
		section := common.MemorySection(p.Section)
		if !section.Valid() {
			return "invalid_section", nil
		}
		_, err := h.Memory.Propose(ctx, common.MemoryEntry{
			ProjectID:  project,
			Section:    section,
			Body:       p.Body,
			Confidence: p.Confidence,
			Source:     &common.MemorySource{Kind: common.MemorySourceKindScout, Actor: claims.Subject},
		})
		return "", apiError(err)
	}
	if h.Applier == nil {
		return "not_supported", nil
	}
	if err := h.Applier.Apply(ctx, project, claims.Subject, p); err != nil {
		return "", apiError(err)
	}
	if h.Auditor != nil {
		ev := auth.AuditEvent{
			TenantID: claims.TenantID, SubTenantID: claims.SubTenantID, ProjectID: project,
			Actor: claims.Subject, Action: ActionScoutApply,
			Payload: map[string]any{"scoutRunId": runID, "proposalId": p.ID, "kind": p.Kind},
		}
		if err := h.Auditor.Record(ctx, ev); err != nil {
			l := log.FromCtx(ctx)
			l.Error().Err(err).Str("module", "scout").Str("scout_run_id", runID).Msg("audit_record_failed")
		}
	}
	return "", nil
}
