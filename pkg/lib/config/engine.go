package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Layers a key can come from. A revision is "revision:<id>".
const (
	SourceDefault = "default"
	SourceRepo    = "repo"
)

// Warning codes.
const (
	// WarnDrift says the repository file and the store disagree on keys; the
	// store wins.
	WarnDrift = "config_drift"
	// WarnRepoInvalid says a repository file was ignored because it does not
	// pass the schema of its kind.
	WarnRepoInvalid = "repo_file_invalid"
	// WarnRepoUnavailable says the repository could not be read; the store and
	// the defaults were used.
	WarnRepoUnavailable = "repo_unavailable"
)

// Sources maps "<kind>.<dotted key>" to the layer that supplied the value.
type Sources = common.ConfigSources

// Warning is a non-fatal finding while merging.
type Warning struct {
	Code string `json:"code"`
	Kind Kind   `json:"kind,omitempty"`
	// Keys are the dotted keys involved, prefixed with the kind.
	Keys    []string `json:"keys,omitempty"`
	Message string   `json:"message,omitempty"`
}

// Config is the merged configuration of a project: one document per kind.
type Config struct {
	Docs map[Kind]Doc `json:"config"`
	// Revisions maps a kind to the id of the revision applied, when there is one.
	Revisions map[Kind]string `json:"revisions,omitempty"`
	Warnings  []Warning       `json:"warnings"`
	// RepoCommit is the commit of the repository files used, when any were.
	RepoCommit string `json:"repoCommit,omitempty"`
}

// QA returns the merged qa document as the typed project configuration.
func (c Config) QA() (common.ProjectConfig, error) {
	var out common.ProjectConfig
	b, _ := json.Marshal(c.Docs[KindQA])
	if err := json.Unmarshal(b, &out); err != nil {
		return common.ProjectConfig{}, fmt.Errorf("config: decode qa: %w", err)
	}
	return out, nil
}

// Thresholds returns the merged thresholds document in its typed form.
func (c Config) Thresholds() (common.Thresholds, error) {
	var out common.Thresholds
	b, _ := json.Marshal(c.Docs[KindThresholds])
	if err := json.Unmarshal(b, &out); err != nil {
		return common.Thresholds{}, fmt.Errorf("config: decode thresholds: %w", err)
	}
	return out, nil
}

// Options builds an Engine.
type Options struct {
	// Store is required.
	Store Store
	// Repo reads the optional repository files; nil means none.
	Repo RepoSource
	// Writer proposes files to the repository for Sync push; nil disables push.
	Writer RepoWriter
	// Bus publishes com.forgeqa.config.revised; nil publishes nothing.
	Bus    bus.Publisher
	Clock  clock.Clock
	Logger zerolog.Logger
}

// Engine is the config engine.
type Engine struct {
	store  Store
	repo   RepoSource
	writer RepoWriter
	bus    bus.Publisher
	clock  clock.Clock
	log    zerolog.Logger
	// mu serialises writes of one process so two identical PUTs cannot both
	// insert a revision.
	mu sync.Mutex
}

// New returns an Engine.
func New(o Options) (*Engine, error) {
	if o.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalid)
	}
	e := &Engine{store: o.Store, repo: o.Repo, writer: o.Writer, bus: o.Bus, clock: o.Clock, log: o.Logger}
	if e.clock == nil {
		e.clock = clock.Real{}
	}
	return e, nil
}

func revisionSource(id string) string { return "revision:" + id }

func decodeBody(rev Revision) Doc {
	var d Doc
	if err := json.Unmarshal(rev.Body, &d); err != nil || d == nil {
		return Doc{}
	}
	return d
}

// Effective merges, for every kind, the built-in defaults, the repository file
// (only when configSync is repo_file or both) and the latest revision, in that
// order, and returns the key to layer map. An unknown project returns ErrNotFound.
func (e *Engine) Effective(ctx context.Context, projectID string) (Config, Sources, error) {
	if projectID == "" {
		return Config{}, nil, fmt.Errorf("%w: project id is required", ErrInvalid)
	}
	if err := e.store.CheckProject(ctx, projectID); err != nil {
		return Config{}, nil, err
	}
	latest := map[Kind]Revision{}
	for _, k := range Kinds {
		rev, ok, err := e.store.Latest(ctx, projectID, k)
		if err != nil {
			return Config{}, nil, fmt.Errorf("config: read %s revision: %w", k, err)
		}
		if ok {
			latest[k] = rev
		}
	}

	cfg := Config{Docs: map[Kind]Doc{}, Revisions: map[Kind]string{}, Warnings: []Warning{}}
	sources := Sources{}

	var snap RepoSnapshot
	if mode := merge(Defaults(KindQA), decodeBody(latest[KindQA]))["configSync"]; (mode == "repo_file" || mode == "both") && e.repo != nil {
		s, err := e.repo.Snapshot(ctx, projectID)
		switch {
		case errors.Is(err, ErrNoRepo):
		case err != nil:
			e.log.Warn().Str("service", "config").Str("project_id", projectID).Err(err).Msg("config_repo_unavailable")
			cfg.Warnings = append(cfg.Warnings, Warning{Code: WarnRepoUnavailable, Message: "repository files could not be read; the store and the defaults were used"})
		default:
			snap = s
			cfg.RepoCommit = s.Commit
		}
	}

	for _, k := range Kinds {
		merged := Defaults(k)
		for key := range leaves(merged) {
			sources[string(k)+"."+key] = SourceDefault
		}
		overlay := func(layer Doc, source string) {
			merge(merged, layer)
			for key := range leaves(layer) {
				sources[string(k)+"."+key] = source
			}
		}

		var repoDoc Doc
		if doc, ok := snap.Docs[k]; ok {
			if err := Validate(k, canonical(merge(Defaults(k), cloneValue(doc).(Doc)))); err != nil {
				cfg.Warnings = append(cfg.Warnings, Warning{Code: WarnRepoInvalid, Kind: k, Message: err.Error()})
			} else {
				repoDoc = doc
				overlay(doc, SourceRepo)
			}
		}
		for kind, why := range snap.Unreadable {
			if kind == k {
				cfg.Warnings = append(cfg.Warnings, Warning{Code: WarnRepoInvalid, Kind: k, Message: why})
			}
		}
		if rev, ok := latest[k]; ok {
			body := decodeBody(rev)
			overlay(body, revisionSource(rev.ID))
			cfg.Revisions[k] = rev.ID
			if keys := driftKeys(k, repoDoc, body); len(keys) > 0 {
				cfg.Warnings = append(cfg.Warnings, Warning{Code: WarnDrift, Kind: k, Keys: keys, Message: "the repository file differs from the store; the store wins"})
			}
		}
		cfg.Docs[k] = merged
	}
	return cfg, sources, nil
}

// driftKeys lists the keys the repository file and the revision both set, to
// different values.
func driftKeys(kind Kind, repoDoc, revBody Doc) []string {
	if repoDoc == nil {
		return nil
	}
	rl := leaves(revBody)
	var keys []string
	for key, rv := range leaves(repoDoc) {
		if sv, ok := rl[key]; ok && !equalJSON(rv, sv) {
			keys = append(keys, string(kind)+"."+key)
		}
	}
	sort.Strings(keys)
	return keys
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// KindView is the effective document of one kind.
type KindView struct {
	Kind Kind `json:"kind"`
	// Config is the merged document.
	Config Doc `json:"config"`
	// Sources maps each dotted key of Config to its layer.
	Sources map[string]string `json:"sources"`
	// RevisionID is the revision applied, empty when there is none.
	RevisionID string    `json:"revisionId,omitempty"`
	Warnings   []Warning `json:"warnings"`
}

// EffectiveKind returns the effective document of one kind.
func (e *Engine) EffectiveKind(ctx context.Context, projectID string, kind Kind) (KindView, error) {
	cfg, sources, err := e.Effective(ctx, projectID)
	if err != nil {
		return KindView{}, err
	}
	return kindView(cfg, sources, kind), nil
}

func kindView(cfg Config, sources Sources, kind Kind) KindView {
	v := KindView{Kind: kind, Config: cfg.Docs[kind], Sources: map[string]string{}, RevisionID: cfg.Revisions[kind], Warnings: []Warning{}}
	prefix := string(kind) + "."
	for key, src := range sources {
		if strings.HasPrefix(key, prefix) {
			v.Sources[strings.TrimPrefix(key, prefix)] = src
		}
	}
	for _, w := range cfg.Warnings {
		if w.Kind == kind || w.Kind == "" {
			v.Warnings = append(v.Warnings, w)
		}
	}
	return v
}

// RevisionView is a revision with what it changed.
type RevisionView struct {
	Revision
	// Diff is what the revision changed in the effective document of its kind,
	// against the revision before it, or against the defaults for the first.
	Diff []Change `json:"diff"`
}

// MarshalJSON writes the revision fields and the diff in one object.
func (v RevisionView) MarshalJSON() ([]byte, error) {
	type wire struct {
		ID         string          `json:"id"`
		ProjectID  string          `json:"projectId"`
		Kind       Kind            `json:"kind"`
		Body       json.RawMessage `json:"body"`
		Actor      string          `json:"actor"`
		RollbackOf string          `json:"rollbackOf,omitempty"`
		CreatedAt  time.Time       `json:"createdAt"`
		Diff       []Change        `json:"diff"`
	}
	r := v.Revision
	return json.Marshal(wire{r.ID, r.ProjectID, r.Kind, r.Body, r.Actor, r.RollbackOf, r.CreatedAt, v.Diff})
}

// PutResult is the outcome of Put and Rollback.
type PutResult struct {
	Revision RevisionView
	// Created is false when the body equalled the current revision, so nothing
	// was written.
	Created bool
	// View is the effective document of the kind as it stood right after this
	// call, read under the write lock so no other write can come between. Set
	// only by PutWithView and RollbackWithView.
	View KindView
}

// Put validates body, a document of kind that holds only the keys to set, and
// writes it as a new revision. The built-in defaults fill every other key, so a
// kind whose schema requires keys can still be set key by key. An invalid body
// returns a *ValidationError and writes nothing. A body equal to the current
// revision returns that revision with Created false; a rollback to a different
// revision always writes a row.
func (e *Engine) Put(ctx context.Context, projectID string, kind Kind, body []byte, actor string) (PutResult, error) {
	return e.put(ctx, projectID, kind, body, actor, "", false)
}

// PutWithView is Put, and also returns in PutResult.View the effective
// document of kind that includes the revision the result describes.
func (e *Engine) PutWithView(ctx context.Context, projectID string, kind Kind, body []byte, actor string) (PutResult, error) {
	return e.put(ctx, projectID, kind, body, actor, "", true)
}

func (e *Engine) put(ctx context.Context, projectID string, kind Kind, body []byte, actor, rollbackOf string, withView bool) (PutResult, error) {
	if projectID == "" {
		return PutResult{}, fmt.Errorf("%w: project id is required", ErrInvalid)
	}
	if _, err := ParseKind(string(kind)); err != nil {
		return PutResult{}, err
	}
	doc, err := decodeDoc(body)
	if err != nil {
		return PutResult{}, err
	}
	effective := merge(Defaults(kind), cloneValue(doc).(Doc))
	if err := Validate(kind, canonical(effective)); err != nil {
		return PutResult{}, err
	}
	if err := e.store.CheckProject(ctx, projectID); err != nil {
		return PutResult{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	prev, hadPrev, err := e.store.Latest(ctx, projectID, kind)
	if err != nil {
		return PutResult{}, fmt.Errorf("config: read current %s revision: %w", kind, err)
	}
	before := Defaults(kind)
	if hadPrev {
		merge(before, decodeBody(prev))
		sameTarget := rollbackOf == "" || rollbackOf == prev.ID
		if sameTarget && bytes.Equal(canonical(decodeBody(prev)), canonical(doc)) {
			res := PutResult{Revision: RevisionView{Revision: prev, Diff: []Change{}}}
			return e.withView(ctx, res, withView)
		}
	}
	rev := Revision{
		ID: ids.New(), ProjectID: projectID, Kind: kind, Body: canonical(doc), Actor: actor,
		RollbackOf: rollbackOf, CreatedAt: e.clock.Now().UTC(),
	}
	var settings Doc
	if kind == KindQA {
		settings = effective
	}
	if err := e.store.Append(ctx, rev, settings); err != nil {
		return PutResult{}, fmt.Errorf("config: write %s revision: %w", kind, err)
	}
	e.publish(ctx, rev)
	return e.withView(ctx, PutResult{Revision: RevisionView{Revision: rev, Diff: Diff(before, effective)}, Created: true}, withView)
}

// withView fills res.View when asked to. The caller holds e.mu.
func (e *Engine) withView(ctx context.Context, res PutResult, want bool) (PutResult, error) {
	if !want {
		return res, nil
	}
	view, err := e.EffectiveKind(ctx, res.Revision.ProjectID, res.Revision.Kind)
	if err != nil {
		return PutResult{}, err
	}
	res.View = view
	return res, nil
}

func (e *Engine) publish(ctx context.Context, rev Revision) {
	if e.bus == nil {
		return
	}
	err := e.bus.Publish(ctx, bus.Event{Type: bus.TypeConfigRevised, Data: map[string]any{
		"projectId": rev.ProjectID, "revisionId": rev.ID, "kind": string(rev.Kind), "actor": rev.Actor,
	}})
	if err != nil {
		e.log.Warn().Str("service", "config").Str("project_id", rev.ProjectID).Str("revision_id", rev.ID).Err(err).Msg("config_revised_not_published")
	}
}

// Rollback writes a new revision whose body equals revisionID's. History is
// never deleted: the rollback is one more row, marked with the revision it copied.
func (e *Engine) Rollback(ctx context.Context, projectID, revisionID, actor string) (PutResult, error) {
	return e.rollback(ctx, projectID, revisionID, actor, false)
}

// RollbackWithView is Rollback, and also returns in PutResult.View the
// effective document of the kind that includes the revision the result describes.
func (e *Engine) RollbackWithView(ctx context.Context, projectID, revisionID, actor string) (PutResult, error) {
	return e.rollback(ctx, projectID, revisionID, actor, true)
}

func (e *Engine) rollback(ctx context.Context, projectID, revisionID, actor string, withView bool) (PutResult, error) {
	if err := e.store.CheckProject(ctx, projectID); err != nil {
		return PutResult{}, err
	}
	target, ok, err := e.store.Get(ctx, projectID, revisionID)
	if err != nil {
		return PutResult{}, fmt.Errorf("config: read revision %s: %w", revisionID, err)
	}
	if !ok {
		return PutResult{}, fmt.Errorf("%w: revision %s", ErrNotFound, revisionID)
	}
	return e.put(ctx, projectID, target.Kind, target.Body, actor, target.ID, withView)
}

// Revisions lists the revisions of a project, newest first, each with its diff.
// An empty kind lists every kind. cursor is the id of the last item of the
// previous page; next is the cursor of the following page, empty on the last.
func (e *Engine) Revisions(ctx context.Context, projectID string, kind Kind, limit int, cursor string) (items []RevisionView, next string, err error) {
	if kind != "" {
		if _, err := ParseKind(string(kind)); err != nil {
			return nil, "", err
		}
	}
	if err := e.store.CheckProject(ctx, projectID); err != nil {
		return nil, "", err
	}
	all, err := e.store.List(ctx, projectID, "")
	if err != nil {
		return nil, "", fmt.Errorf("config: list revisions: %w", err)
	}
	prev := map[Kind]Doc{}
	var views []RevisionView
	for _, r := range all {
		before, ok := prev[r.Kind]
		if !ok {
			before = Defaults(r.Kind)
		}
		after := merge(Defaults(r.Kind), decodeBody(r))
		if kind == "" || r.Kind == kind {
			views = append(views, RevisionView{Revision: r, Diff: Diff(before, after)})
		}
		prev[r.Kind] = after
	}
	for i, j := 0, len(views)-1; i < j; i, j = i+1, j-1 {
		views[i], views[j] = views[j], views[i]
	}
	if cursor != "" {
		idx := -1
		for i, v := range views {
			if v.ID == cursor {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, "", fmt.Errorf("%w: cursor", ErrInvalid)
		}
		views = views[idx+1:]
	}
	if limit > 0 && len(views) > limit {
		views = views[:limit]
		next = views[len(views)-1].ID
	}
	return views, next, nil
}
