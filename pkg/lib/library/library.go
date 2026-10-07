package library

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Deps are the collaborators of a Library.
type Deps struct {
	// Store, Bus, Memory and Audit are required.
	Store  Store
	Bus    bus.Publisher
	Memory ports.Memory
	Audit  Auditor
	// Models embeds text for Search. Without it search ranks by trigram.
	Models ports.Models
	// Config supplies library.autoApproveAfterPasses and library.retireAfterFails.
	// Without it the defaults (2 and 3) apply.
	Config ports.ConfigReader
	// Objects reads assets registered by ObjectKey alone.
	Objects ports.ObjectStore
}

// Options tune a Library.
type Options struct {
	// Clock stamps lastUsedAt and versions; the real clock when nil.
	Clock clock.Clock
}

// Library is the approved test library. It implements the engine behind
// ports.Library (see Port). All methods are safe for concurrent use; the
// engine serializes its read-modify-write cycles, and a Store shared by
// several processes must make Save atomic.
type Library struct {
	deps  Deps
	clock clock.Clock

	mu    sync.Mutex
	vecMu sync.Mutex
	vecs  map[string][]float32
}

// New builds a Library and reports every missing required collaborator.
func New(deps Deps, opts Options) (*Library, error) {
	var missing []string
	if deps.Store == nil {
		missing = append(missing, "Store")
	}
	if deps.Bus == nil {
		missing = append(missing, "Bus")
	}
	if deps.Memory == nil {
		missing = append(missing, "Memory")
	}
	if deps.Audit == nil {
		missing = append(missing, "Audit")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: library.Deps missing %v", ports.ErrInvalid, missing)
	}
	if opts.Clock == nil {
		opts.Clock = clock.Real{}
	}
	return &Library{deps: deps, clock: opts.Clock, vecs: map[string][]float32{}}, nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ports.ErrInvalid, fmt.Sprintf(format, args...))
}

// Register stores an asset authored in run. A new identity (project, path,
// name) becomes version 1, a candidate whose origin is the run. The same
// fingerprint again changes nothing; a different one stores version n+1 that
// supersedes the previous version, and the asset returns to candidate with its
// counters cleared because the new content has not passed anything yet.
// asset.registered is published whenever a version is stored. When the event
// cannot be published the stored Registration is returned with the error.
func (l *Library) Register(ctx context.Context, run Run, in Asset) (Registration, error) {
	if err := validateAsset(run, in); err != nil {
		return Registration{}, err
	}
	content, err := l.contentOf(ctx, in)
	if err != nil {
		return Registration{}, err
	}
	fp := fingerprintOf(in.Kind, content)
	excerpt := ""
	if in.Kind != common.AssetKindWav {
		excerpt = excerptOf(content)
	}
	return l.register(ctx, run, in, fp, excerpt)
}

func validateAsset(run Run, in Asset) error {
	switch {
	case run.ProjectID == "":
		return invalid("run.ProjectID is required")
	case !in.Kind.Valid():
		return invalid("asset kind %q is not a declared kind", in.Kind)
	case in.SkillKey == "" || in.Path == "" || in.Name == "":
		return invalid("asset needs skillKey, path and name")
	case len(in.Content) == 0 && in.ObjectKey == "":
		return invalid("asset needs content or objectKey")
	case in.Origin != "" && !in.Origin.Valid():
		return invalid("asset origin %q is not a declared origin", in.Origin)
	}
	return nil
}

func (l *Library) contentOf(ctx context.Context, in Asset) ([]byte, error) {
	if len(in.Content) > 0 {
		return in.Content, nil
	}
	if l.deps.Objects == nil {
		return nil, invalid("asset %s has only an objectKey and the library has no object store", in.Name)
	}
	r, _, err := l.deps.Objects.Get(ctx, in.ObjectKey)
	if err != nil {
		return nil, fmt.Errorf("library: read object %s: %w", in.ObjectKey, err)
	}
	defer func() { _ = r.Close() }()
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("library: read object %s: %w", in.ObjectKey, err)
	}
	return b, nil
}

func (l *Library) register(ctx context.Context, run Run, in Asset, fp, excerpt string) (Registration, error) {
	l.mu.Lock()
	rec, exists, err := l.deps.Store.Find(ctx, run.ProjectID, in.Path, in.Name)
	if err != nil {
		l.mu.Unlock()
		return Registration{}, fmt.Errorf("library: find asset: %w", err)
	}
	if exists && rec.Asset.Fingerprint == fp {
		l.mu.Unlock()
		return Registration{Asset: rec.Asset, Version: rec.Version}, nil
	}

	origin := in.Origin
	if origin == "" {
		origin = common.AssetOriginRun
	}
	kind := in.Kind
	next := Record{
		Asset: common.TestAsset{
			ID: rec.Asset.ID, ProjectID: run.ProjectID, SkillKey: in.SkillKey, Path: in.Path, Name: in.Name,
			Fingerprint: fp, Origin: origin, Approval: common.AssetApprovalCandidate, Kind: kind,
			Reusable: true, ObjectKey: in.ObjectKey,
			Provenance: &common.AssetProvenance{RunID: run.RunID, TicketRef: run.TicketRef, StepsRev: run.StepsRev, ACIDs: append([]string(nil), in.ACIDs...)},
			Stats:      &common.AssetStats{},
		},
		Version: rec.Version + 1,
		ACTexts: append([]string(nil), in.ACTexts...),
		Excerpt: excerpt,
	}
	supersedes := ""
	if !exists {
		next.Asset.ID = ids.New()
	} else if prev, err := l.deps.Store.Versions(ctx, rec.Asset.ID); err != nil {
		l.mu.Unlock()
		return Registration{}, fmt.Errorf("library: read versions: %w", err)
	} else if len(prev) > 0 {
		supersedes = prev[len(prev)-1].ID
	}
	ver := Version{
		ID: ids.New(), AssetID: next.Asset.ID, Version: next.Version, Fingerprint: fp,
		Supersedes: supersedes, CreatedAt: l.clock.Now().UTC(),
	}
	if err := l.deps.Store.Save(ctx, next, &ver); err != nil {
		l.mu.Unlock()
		return Registration{}, fmt.Errorf("library: save asset: %w", err)
	}
	l.mu.Unlock()

	reg := Registration{Asset: next.Asset, Version: next.Version, Created: !exists, Changed: true, Supersedes: supersedes}
	if err := l.publishRegistered(ctx, run.RunID, next); err != nil {
		return reg, err
	}
	return reg, nil
}

func (l *Library) publishRegistered(ctx context.Context, runID string, rec Record) error {
	data := map[string]any{
		"assetId": rec.Asset.ID, "projectId": rec.Asset.ProjectID, "skillKey": rec.Asset.SkillKey,
		"approval": string(rec.Asset.Approval), "kind": string(rec.Asset.Kind),
		"version": rec.Version, "fingerprint": rec.Asset.Fingerprint,
	}
	if runID != "" {
		data["runId"] = runID
	}
	if err := l.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeAssetRegistered, Data: data}); err != nil {
		return fmt.Errorf("library: publish %s: %w", bus.TypeAssetRegistered, err)
	}
	return nil
}

func (l *Library) publishApproval(ctx context.Context, rec Record, actor, reason string) error {
	data := map[string]any{
		"assetId": rec.Asset.ID, "projectId": rec.Asset.ProjectID,
		"approval": string(rec.Asset.Approval), "actor": actor,
	}
	if reason != "" {
		data["reason"] = reason
	}
	if err := l.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeAssetApproved, Data: data}); err != nil {
		return fmt.Errorf("library: publish %s: %w", bus.TypeAssetApproved, err)
	}
	return nil
}

type thresholds struct{ approveAfter, retireAfter int }

func (l *Library) thresholds(ctx context.Context, projectID string) (thresholds, error) {
	t := thresholds{DefaultAutoApproveAfterPasses, DefaultRetireAfterFails}
	if l.deps.Config == nil {
		return t, nil
	}
	cfg, _, err := l.deps.Config.Effective(ctx, projectID)
	if err != nil {
		return t, fmt.Errorf("library: read config: %w", err)
	}
	if lc := cfg.Library; lc != nil {
		if lc.AutoApproveAfterPasses > 0 {
			t.approveAfter = lc.AutoApproveAfterPasses
		}
		if lc.RetireAfterFails > 0 {
			t.retireAfter = lc.RetireAfterFails
		}
	}
	return t, nil
}

// RecordResult counts one result of a reused asset (S10 and S11 call it).
// pass adds a use and a pass; fail and error add a use and a fail; skipped
// changes nothing. flaky adds a flake to any of them.
//
// A candidate becomes approved, by actor system, after
// library.autoApproveAfterPasses passes in a row that were not flaky. An
// asset that is not retired retires after library.retireAfterFails failures in
// a row: approval retired, reusable false, and when any of those failures was
// classified flaky a known_flakes memory proposal. Both transitions publish
// asset.approved. When the event or the proposal fails the stored Change is
// returned with the error.
func (l *Library) RecordResult(ctx context.Context, assetID string, status common.TestStatus, flaky bool) (Change, error) {
	if !status.Valid() {
		return Change{}, invalid("status %q is not a declared test status", status)
	}
	l.mu.Lock()
	rec, err := l.deps.Store.Get(ctx, assetID)
	if err != nil {
		l.mu.Unlock()
		return Change{}, err
	}
	if status == common.TestStatusSkipped {
		l.mu.Unlock()
		return Change{Asset: rec.Asset}, nil
	}
	th, err := l.thresholds(ctx, rec.Asset.ProjectID)
	if err != nil {
		l.mu.Unlock()
		return Change{}, err
	}

	stats := common.AssetStats{}
	if rec.Asset.Stats != nil {
		stats = *rec.Asset.Stats
	}
	stats.Uses++
	ts := common.NewTimestamp(l.clock.Now())
	stats.LastUsedAt = &ts
	if flaky {
		stats.Flakes++
	}
	if status == common.TestStatusPass {
		stats.Passes++
		rec.Streak.Fails, rec.Streak.FlakyFail = 0, false
		if flaky {
			rec.Streak.CleanPasses = 0
		} else {
			rec.Streak.CleanPasses++
		}
	} else {
		stats.Fails++
		rec.Streak.CleanPasses = 0
		rec.Streak.Fails++
		rec.Streak.FlakyFail = rec.Streak.FlakyFail || flaky
	}
	rec.Asset.Stats = &stats

	var ch Change
	var reason string
	switch {
	case rec.Asset.Approval == common.AssetApprovalCandidate && rec.Streak.CleanPasses >= th.approveAfter:
		rec.Asset.Approval = common.AssetApprovalApproved
		ch.Approved, reason = true, fmt.Sprintf("%d clean passes", rec.Streak.CleanPasses)
	case rec.Asset.Approval != common.AssetApprovalRetired && rec.Streak.Fails >= th.retireAfter:
		rec.Asset.Approval = common.AssetApprovalRetired
		rec.Asset.Reusable, rec.Asset.Retired = false, true
		ch.Retired, reason = true, fmt.Sprintf("%d consecutive failures", rec.Streak.Fails)
	}
	if err := l.deps.Store.Save(ctx, rec, nil); err != nil {
		l.mu.Unlock()
		return Change{}, fmt.Errorf("library: save asset: %w", err)
	}
	l.mu.Unlock()

	ch.Asset = rec.Asset
	if !ch.Approved && !ch.Retired {
		return ch, nil
	}
	if err := l.publishApproval(ctx, rec, SystemActor, reason); err != nil {
		return ch, err
	}
	if ch.Retired && rec.Streak.FlakyFail {
		p, err := l.deps.Memory.Propose(ctx, flakeProposal(rec))
		if err != nil {
			return ch, fmt.Errorf("library: propose known flake: %w", err)
		}
		ch.Proposal = &p
	}
	return ch, nil
}

func flakeProposal(rec Record) common.MemoryEntry {
	return common.MemoryEntry{
		ProjectID: rec.Asset.ProjectID,
		Section:   common.MemorySectionKnownFlakes,
		Body: fmt.Sprintf("Library asset %q (%s) failed %d runs in a row and at least one failure was classified flaky; the library retired it. Treat it as a known flake.",
			rec.Asset.Name, rec.Asset.Path, rec.Streak.Fails),
		Status:     common.MemoryStatusProposed,
		Confidence: 0.6,
		Source:     &common.MemorySource{Kind: common.MemorySourceKindRunLearning, Actor: SystemActor},
	}
}

// Approve is the human approval of a candidate (A-006). An approved asset is
// returned unchanged; a retired one must be reinstated first.
func (l *Library) Approve(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error) {
	return l.decide(ctx, assetID, actor, reason, AuditApprove, func(rec *Record) (bool, error) {
		switch rec.Asset.Approval {
		case common.AssetApprovalApproved:
			return false, nil
		case common.AssetApprovalRetired:
			return false, fmt.Errorf("%w: asset %s is retired; reinstate it first", ports.ErrInvalidState, rec.Asset.ID)
		}
		rec.Asset.Approval = common.AssetApprovalApproved
		rec.Asset.Reusable = true
		return true, nil
	})
}

// Retire takes an asset out of reuse; a reason is required. A retired asset is
// returned unchanged.
func (l *Library) Retire(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error) {
	if strings.TrimSpace(reason) == "" {
		return common.TestAsset{}, invalid("retire needs a reason")
	}
	return l.decide(ctx, assetID, actor, reason, AuditRetire, func(rec *Record) (bool, error) {
		if rec.Asset.Approval == common.AssetApprovalRetired {
			return false, nil
		}
		rec.Asset.Approval = common.AssetApprovalRetired
		rec.Asset.Reusable, rec.Asset.Retired = false, true
		return true, nil
	})
}

// Reinstate returns a retired asset to candidate with its streaks cleared, so
// it earns approval again; a reason is required. Only a retired asset can be
// reinstated.
func (l *Library) Reinstate(ctx context.Context, assetID, actor, reason string) (common.TestAsset, error) {
	if strings.TrimSpace(reason) == "" {
		return common.TestAsset{}, invalid("reinstate needs a reason")
	}
	return l.decide(ctx, assetID, actor, reason, AuditReinstate, func(rec *Record) (bool, error) {
		if rec.Asset.Approval != common.AssetApprovalRetired {
			return false, fmt.Errorf("%w: asset %s is %s, not retired", ports.ErrInvalidState, rec.Asset.ID, rec.Asset.Approval)
		}
		rec.Asset.Approval = common.AssetApprovalCandidate
		rec.Asset.Reusable, rec.Asset.Retired = true, false
		rec.Streak = Streak{}
		return true, nil
	})
}

// decide runs one human decision: the audit row is written first, so a change
// is never stored without a trace; then the row is saved and asset.approved is
// published with the person as actor.
func (l *Library) decide(ctx context.Context, assetID, actor, reason, action string, apply func(*Record) (bool, error)) (common.TestAsset, error) {
	if strings.TrimSpace(actor) == "" {
		return common.TestAsset{}, invalid("%s needs an actor", action)
	}
	l.mu.Lock()
	rec, err := l.deps.Store.Get(ctx, assetID)
	if err != nil {
		l.mu.Unlock()
		return common.TestAsset{}, err
	}
	from := rec.Asset.Approval
	changed, err := apply(&rec)
	if err != nil {
		l.mu.Unlock()
		return common.TestAsset{}, err
	}
	if !changed {
		l.mu.Unlock()
		return rec.Asset, nil
	}
	payload := map[string]any{"assetId": assetID, "from": string(from), "to": string(rec.Asset.Approval)}
	if reason != "" {
		payload["reason"] = reason
	}
	if err := l.deps.Audit.Audit(ctx, AuditEntry{ProjectID: rec.Asset.ProjectID, Actor: actor, Action: action, Payload: payload}); err != nil {
		l.mu.Unlock()
		return common.TestAsset{}, fmt.Errorf("library: audit %s: %w", action, err)
	}
	if err := l.deps.Store.Save(ctx, rec, nil); err != nil {
		l.mu.Unlock()
		return common.TestAsset{}, fmt.Errorf("library: save asset: %w", err)
	}
	l.mu.Unlock()
	if err := l.publishApproval(ctx, rec, actor, reason); err != nil {
		return rec.Asset, err
	}
	return rec.Asset, nil
}

// Versions returns the version history of an asset, oldest first.
func (l *Library) Versions(ctx context.Context, assetID string) ([]Version, error) {
	if _, err := l.deps.Store.Get(ctx, assetID); err != nil {
		return nil, err
	}
	return l.deps.Store.Versions(ctx, assetID)
}
