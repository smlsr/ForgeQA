package config_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/config"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestConfig_AC1_NoRevisionsEveryKeyIsTheDocumentedDefault(t *testing.T) {
	r := newRig(t)
	cfg, sources, err := r.engine.Effective(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) == 0 {
		t.Fatal("no sources")
	}
	for key, src := range sources {
		if src != config.SourceDefault {
			t.Errorf("source of %s = %q, want default", key, src)
		}
	}
	for _, c := range []struct {
		path []string
		want any
	}{
		{[]string{"qa", "manualQueue", "slaHours"}, 24.0},
		{[]string{"qa", "budget", "perRunUsd"}, 25.0},
		{[]string{"qa", "evidence", "ttlDays"}, 90.0},
		{[]string{"qa", "clarification", "ttlHours"}, 72.0},
		{[]string{"qa", "configSync"}, "store_only"},
		{[]string{"thresholds", "coverageChangedPct"}, 80.0},
		{[]string{"thresholds", "voice", "werMax"}, 0.15},
	} {
		docs := config.Doc{"qa": cfg.Docs[config.KindQA], "thresholds": cfg.Docs[config.KindThresholds]}
		if got := value(t, docs, c.path...); got != c.want {
			t.Errorf("%v = %v, want %v", c.path, got, c.want)
		}
		if src := sources[strings.Join(c.path, ".")]; src != config.SourceDefault {
			t.Errorf("source of %v = %q", c.path, src)
		}
	}
	qa, err := cfg.QA()
	if err != nil || qa.ManualQueue == nil || qa.ManualQueue.SLAHours != 24 || qa.Budget.PerRunUsd != 25 || qa.Evidence.TTLDays != 90 {
		t.Errorf("typed qa = %+v, err %v", qa, err)
	}
	th, err := cfg.Thresholds()
	if err != nil || th.CoverageChangedPct != 80 || th.Retries != 2 {
		t.Errorf("typed thresholds = %+v, err %v", th, err)
	}
	if len(cfg.Warnings) != 0 || len(cfg.Revisions) != 0 {
		t.Errorf("warnings %v revisions %v, want none", cfg.Warnings, cfg.Revisions)
	}
}

func TestConfig_AC1_EveryKindHasDefaultsThatPassItsSchema(t *testing.T) {
	for _, k := range config.Kinds {
		if err := config.Validate(k, mustMarshal(t, config.Defaults(k))); err != nil {
			t.Errorf("defaults of %s: %v", k, err)
		}
	}
	tpl := config.Defaults(config.KindTemplate)
	if tpl["version"] != "3.0" || value(t, tpl, "acIgnoreTags") == nil {
		t.Errorf("template defaults are not v3: %v", tpl["version"])
	}
	if tags, _ := tpl["acIgnoreTags"].([]any); len(tags) != 2 || tags[0] != "proposed" || tags[1] != "declined" {
		t.Errorf("acIgnoreTags = %v", tpl["acIgnoreTags"])
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestConfig_AC2_PutThresholdsWritesOneRevisionWithTheDiffAndTheActor(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	res, err := r.engine.Put(ctx, project, config.KindThresholds, []byte(`{"coverageChangedPct":85}`), "user-7")
	if err != nil || !res.Created {
		t.Fatalf("Put = %+v, %v", res, err)
	}
	items, next, err := r.engine.Revisions(ctx, project, "", 50, "")
	if err != nil || next != "" || len(items) != 1 {
		t.Fatalf("Revisions = %v, %q, %v", items, next, err)
	}
	rev := items[0]
	if rev.Kind != config.KindThresholds || rev.Actor != "user-7" || rev.ID != res.Revision.ID {
		t.Errorf("revision = %+v", rev)
	}
	if len(rev.Diff) != 1 || rev.Diff[0].Path != "/coverageChangedPct" || rev.Diff[0].Op != "replace" ||
		string(rev.Diff[0].From) != "80" || string(rev.Diff[0].To) != "85" {
		t.Errorf("diff = %+v, want 80 -> 85", rev.Diff)
	}
	cfg, sources, err := r.engine.Effective(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Docs[config.KindThresholds]["coverageChangedPct"]; got != 85.0 {
		t.Errorf("coverageChangedPct = %v", got)
	}
	if want := "revision:" + rev.ID; sources["thresholds.coverageChangedPct"] != want {
		t.Errorf("source = %q, want %q", sources["thresholds.coverageChangedPct"], want)
	}
	if sources["thresholds.retries"] != config.SourceDefault {
		t.Errorf("a key the revision did not set is %q, want default", sources["thresholds.retries"])
	}
}

func TestConfig_AC2_PutPublishesConfigRevisedAndIdenticalBodyWritesNothing(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	first := r.put(t, config.KindThresholds, `{"coverageChangedPct":85}`)
	evts := r.bus.EventsOfType(bus.TypeConfigRevised)
	if len(evts) != 1 {
		t.Fatalf("%d config.revised events, want 1", len(evts))
	}
	data := evts[0].Data
	if data["projectId"] != project || data["revisionId"] != first.Revision.ID || data["kind"] != "thresholds" || data["actor"] != "user-1" {
		t.Errorf("event data = %v", data)
	}
	again, err := r.engine.Put(ctx, project, config.KindThresholds, []byte(`{ "coverageChangedPct": 85 }`), "user-2")
	if err != nil {
		t.Fatal(err)
	}
	if again.Created || again.Revision.ID != first.Revision.ID {
		t.Errorf("identical PUT = %+v, want the current revision and Created=false", again)
	}
	items, _, _ := r.engine.Revisions(ctx, project, "", 50, "")
	if len(items) != 1 || len(r.bus.EventsOfType(bus.TypeConfigRevised)) != 1 {
		t.Errorf("%d revisions, %d events after an identical PUT, want 1 and 1", len(items), len(r.bus.EventsOfType(bus.TypeConfigRevised)))
	}
}

func TestConfig_AC2_QARevisionStoresTheMergedSnapshotInProjectSettings(t *testing.T) {
	r := newRig(t)
	r.put(t, config.KindQA, `{"manualQueue":{"slaHours":48}}`)
	settings := r.store.Settings(project)
	if got := value(t, settings, "manualQueue", "slaHours"); got != 48.0 {
		t.Errorf("settings manualQueue.slaHours = %v, want 48", got)
	}
	if got := value(t, settings, "budget", "perRunUsd"); got != 25.0 {
		t.Errorf("settings keeps the defaults it was merged with: perRunUsd = %v", got)
	}
	if err := config.Validate(config.KindQA, mustMarshal(t, settings)); err != nil {
		t.Errorf("snapshot does not pass project-config.json: %v", err)
	}
	r.put(t, config.KindThresholds, `{"retries":3}`)
	if got := value(t, r.store.Settings(project), "manualQueue", "slaHours"); got != 48.0 {
		t.Errorf("a thresholds revision changed the qa snapshot: %v", got)
	}
}

func TestConfig_AC3_InvalidEnumIsAValidationErrorAtTheJSONPointerAndWritesNothing(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	_, err := r.engine.Put(ctx, project, config.KindQA, []byte(`{"pipeline":{"planApproval":"maybe"}}`), "user-1")
	var ve *config.ValidationError
	if !errors.As(err, &ve) || !ve.Has("/pipeline/planApproval") {
		t.Fatalf("err = %v, want a ValidationError at /pipeline/planApproval", err)
	}
	if strings.Contains(err.Error(), "maybe") {
		t.Errorf("error repeats the value: %v", err)
	}
	if revs, _ := r.store.List(ctx, project, ""); len(revs) != 0 {
		t.Errorf("%d revisions written for an invalid body", len(revs))
	}
	if n := len(r.bus.EventsOfType(bus.TypeConfigRevised)); n != 0 {
		t.Errorf("%d events for an invalid body", n)
	}
	for body, pointer := range map[string]string{
		`{"clarification":{"mode":"sometimes"}}`: "/clarification/mode",
		`{"manualQueue":{"slaHours":0}}`:         "/manualQueue/slaHours",
		`{"configSync":"always"}`:                "/configSync",
	} {
		if _, err := r.engine.Put(ctx, project, config.KindQA, []byte(body), "u"); !errors.As(err, &ve) || !ve.Has(pointer) {
			t.Errorf("%s: err = %v, want a violation at %s", body, err, pointer)
		}
	}
}

func TestConfig_AC3_NonObjectBodyAndUnknownKindAreInvalid(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	for _, body := range []string{`[]`, `"x"`, `null`, `{`, ``} {
		if _, err := r.engine.Put(ctx, project, config.KindQA, []byte(body), "u"); !errors.Is(err, config.ErrInvalid) {
			t.Errorf("body %q: err = %v, want ErrInvalid", body, err)
		}
	}
	if _, err := r.engine.Put(ctx, project, config.Kind("nope"), []byte(`{}`), "u"); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("unknown kind: err = %v", err)
	}
	if _, err := r.engine.Put(ctx, "p-missing", config.KindQA, []byte(`{}`), "u"); !errors.Is(err, config.ErrNotFound) {
		t.Errorf("unknown project: err = %v, want ErrNotFound", err)
	}
}

const repoThresholds = "retries: 3\nmutationScore: 70\n"

func setRepo(r *rig, files map[string]string) {
	for kind, content := range files {
		r.scm.SetFile("main", ".forge/qa/"+kind+".yaml", []byte(content))
	}
}

func TestConfig_AC4_StoreWinsOverTheRepoFileAndDriftIsReported(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	setRepo(r, map[string]string{"thresholds": repoThresholds})
	r.put(t, config.KindQA, `{"configSync":"both"}`)
	rev := r.put(t, config.KindThresholds, `{"retries":2}`).Revision

	cfg, sources, err := r.engine.Effective(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	th := cfg.Docs[config.KindThresholds]
	if th["retries"] != 2.0 || sources["thresholds.retries"] != "revision:"+rev.ID {
		t.Errorf("retries = %v from %q, want 2 from the revision", th["retries"], sources["thresholds.retries"])
	}
	if th["mutationScore"] != 70.0 || sources["thresholds.mutationScore"] != config.SourceRepo {
		t.Errorf("mutationScore = %v from %q, want 70 from repo (the store has no opinion)", th["mutationScore"], sources["thresholds.mutationScore"])
	}
	var drift *config.Warning
	for i := range cfg.Warnings {
		if cfg.Warnings[i].Code == config.WarnDrift {
			drift = &cfg.Warnings[i]
		}
	}
	if drift == nil || drift.Kind != config.KindThresholds || len(drift.Keys) != 1 || drift.Keys[0] != "thresholds.retries" {
		t.Errorf("warnings = %+v, want config_drift listing thresholds.retries only", cfg.Warnings)
	}
	if cfg.RepoCommit != "c1" {
		t.Errorf("RepoCommit = %q", cfg.RepoCommit)
	}
}

func TestConfig_AC4_StoreOnlyIgnoresTheRepoAndRepoFileModeUsesIt(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	setRepo(r, map[string]string{"thresholds": repoThresholds})

	_, sources, err := r.engine.Effective(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if sources["thresholds.retries"] != config.SourceDefault || len(r.scm.CallsTo("GetFile")) != 0 {
		t.Errorf("store_only read the repo: source %q, %d GetFile calls", sources["thresholds.retries"], len(r.scm.CallsTo("GetFile")))
	}

	r.put(t, config.KindQA, `{"configSync":"repo_file"}`)
	cfg, sources, err := r.engine.Effective(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docs[config.KindThresholds]["retries"] != 3.0 || sources["thresholds.retries"] != config.SourceRepo {
		t.Errorf("repo_file: retries = %v from %q", cfg.Docs[config.KindThresholds]["retries"], sources["thresholds.retries"])
	}
	for _, w := range cfg.Warnings {
		if w.Code == config.WarnDrift {
			t.Errorf("drift without a revision: %+v", w)
		}
	}
}

func TestConfig_AC4_RepoFilesAreCachedByCommit(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	setRepo(r, map[string]string{"thresholds": repoThresholds})
	r.put(t, config.KindQA, `{"configSync":"both"}`)
	for i := 0; i < 3; i++ {
		if _, _, err := r.engine.Effective(ctx, project); err != nil {
			t.Fatal(err)
		}
	}
	reads := len(r.scm.CallsTo("GetFile"))
	if reads != len(config.Kinds) {
		t.Errorf("%d GetFile calls for three Effective calls on one commit, want %d (one read of every kind)", reads, len(config.Kinds))
	}
	r.commit = "c2"
	setRepo(r, map[string]string{"thresholds": "retries: 4\n"})
	cfg, _, err := r.engine.Effective(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docs[config.KindThresholds]["retries"] != 4.0 || cfg.RepoCommit != "c2" {
		t.Errorf("after a new commit: retries = %v, commit %q", cfg.Docs[config.KindThresholds]["retries"], cfg.RepoCommit)
	}
}

func TestConfig_AC4_InvalidRepoFileIsIgnoredWithAWarning(t *testing.T) {
	r := newRig(t)
	setRepo(r, map[string]string{"thresholds": "retries: many\n", "areas": "- not\n- a mapping\n"})
	r.put(t, config.KindQA, `{"configSync":"both"}`)
	cfg, sources, err := r.engine.Effective(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Docs[config.KindThresholds]["retries"] != 2.0 || sources["thresholds.retries"] != config.SourceDefault {
		t.Errorf("an invalid repo file leaked: retries = %v from %q", cfg.Docs[config.KindThresholds]["retries"], sources["thresholds.retries"])
	}
	codes := map[config.Kind]string{}
	for _, w := range cfg.Warnings {
		codes[w.Kind] = w.Code
	}
	if codes[config.KindThresholds] != config.WarnRepoInvalid || codes[config.KindAreas] != config.WarnRepoInvalid {
		t.Errorf("warnings = %+v, want repo_file_invalid for thresholds and areas", cfg.Warnings)
	}
}

func TestConfig_AC4_AnUnreachableRepoDegradesToTheStore(t *testing.T) {
	r := newRig(t)
	r.put(t, config.KindQA, `{"configSync":"both"}`)
	r.scm.FailWith("GetFile", errors.New("scm down"))
	cfg, _, err := r.engine.Effective(context.Background(), project)
	if err != nil {
		t.Fatalf("Effective failed because the repo is down: %v", err)
	}
	if len(cfg.Warnings) != 1 || cfg.Warnings[0].Code != config.WarnRepoUnavailable {
		t.Errorf("warnings = %+v", cfg.Warnings)
	}
	r2 := newRig(t, func(o *config.Options, _ *rig) {
		o.Repo = &config.ScmRepo{Resolve: func(context.Context, string) (config.Repo, error) { return config.Repo{}, config.ErrNoRepo }}
	})
	r2.put(t, config.KindQA, `{"configSync":"both"}`)
	cfg, _, err = r2.engine.Effective(context.Background(), project)
	if err != nil || len(cfg.Warnings) != 0 {
		t.Errorf("a project without a repo: warnings %+v, err %v", cfg.Warnings, err)
	}
}

func TestConfig_AC5_RollbackWritesANewRevisionEqualToTheTarget(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	first := r.put(t, config.KindThresholds, `{"coverageChangedPct":85}`).Revision
	r.put(t, config.KindThresholds, `{"coverageChangedPct":90,"retries":5}`)

	res, err := r.engine.Rollback(ctx, project, first.ID, "user-9")
	if err != nil || !res.Created {
		t.Fatalf("Rollback = %+v, %v", res, err)
	}
	if res.Revision.ID == first.ID || res.Revision.RollbackOf != first.ID || res.Revision.Actor != "user-9" {
		t.Errorf("rollback revision = %+v", res.Revision.Revision)
	}
	view, err := r.engine.EffectiveKind(ctx, project, config.KindThresholds)
	if err != nil {
		t.Fatal(err)
	}
	if view.Config["coverageChangedPct"] != 85.0 || view.Config["retries"] != 2.0 {
		t.Errorf("after rollback: coverageChangedPct %v retries %v, want 85 and the default 2", view.Config["coverageChangedPct"], view.Config["retries"])
	}
	if view.RevisionID != res.Revision.ID {
		t.Errorf("effective revision = %q, want the rollback row %q", view.RevisionID, res.Revision.ID)
	}
	items, _, _ := r.engine.Revisions(ctx, project, config.KindThresholds, 50, "")
	if len(items) != 3 {
		t.Fatalf("%d revisions, want 3: nothing is deleted", len(items))
	}
	if string(items[2].Body) != string(first.Body) || items[0].ID != res.Revision.ID {
		t.Errorf("history = %+v", items)
	}
	back := items[0].Diff
	if len(back) != 2 || back[0].Path != "/coverageChangedPct" || string(back[0].From) != "90" || string(back[0].To) != "85" ||
		back[1].Path != "/retries" || string(back[1].To) != "2" {
		t.Errorf("rollback diff = %+v", back)
	}
	if n := len(r.bus.EventsOfType(bus.TypeConfigRevised)); n != 3 {
		t.Errorf("%d events, want 3 (the rollback publishes too)", n)
	}
}

func TestConfig_AC5_RollbackToAnotherRevisionWithTheHeadBodyStillAppendsARow(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	first := r.put(t, config.KindThresholds, `{"coverageChangedPct":85}`).Revision
	r.put(t, config.KindThresholds, `{"coverageChangedPct":90}`)
	head := r.put(t, config.KindThresholds, `{"coverageChangedPct":85}`).Revision
	if head.ID == first.ID {
		t.Fatal("setup: the third put must be a new revision")
	}

	res, err := r.engine.Rollback(ctx, project, first.ID, "user-9")
	if err != nil || !res.Created {
		t.Fatalf("Rollback = %+v, %v; want a new row", res, err)
	}
	if res.Revision.ID == head.ID || res.Revision.RollbackOf != first.ID || res.Revision.Actor != "user-9" {
		t.Errorf("rollback revision = %+v", res.Revision.Revision)
	}
	items, _, _ := r.engine.Revisions(ctx, project, config.KindThresholds, 50, "")
	if len(items) != 4 || items[0].ID != res.Revision.ID {
		t.Errorf("%d revisions, want 4 with the rollback row first", len(items))
	}
}

func TestConfig_AC5_RollbackErrors(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	if _, err := r.engine.Rollback(ctx, project, "no-such-revision", "u"); !errors.Is(err, config.ErrNotFound) {
		t.Errorf("unknown revision: %v", err)
	}
	only := r.put(t, config.KindQA, `{"manualQueue":{"slaHours":48}}`).Revision
	res, err := r.engine.Rollback(ctx, project, only.ID, "u")
	if err != nil || res.Created || res.Revision.ID != only.ID {
		t.Errorf("rollback to the current revision = %+v, %v; want it returned unchanged", res, err)
	}
	other := newRig(t)
	other.store = config.NewMemoryStore(project, "p-other")
	if _, err := other.engine.Rollback(ctx, project, only.ID, "u"); !errors.Is(err, config.ErrNotFound) {
		t.Errorf("a revision of another store: %v", err)
	}
}

func TestConfig_AC5_RevisionsPageNewestFirstWithACursor(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	for _, n := range []string{"81", "82", "83"} {
		r.put(t, config.KindThresholds, `{"coverageChangedPct":`+n+`}`)
	}
	r.put(t, config.KindQA, `{"manualQueue":{"slaHours":30}}`)
	page1, next, err := r.engine.Revisions(ctx, project, "", 2, "")
	if err != nil || len(page1) != 2 || next != page1[1].ID || page1[0].Kind != config.KindQA {
		t.Fatalf("page 1 = %+v, next %q, err %v", page1, next, err)
	}
	page2, next2, err := r.engine.Revisions(ctx, project, "", 2, next)
	if err != nil || len(page2) != 2 || next2 != "" {
		t.Fatalf("page 2 = %d items, next %q, err %v", len(page2), next2, err)
	}
	if string(page2[1].Diff[0].From) != "80" || string(page2[1].Diff[0].To) != "81" || string(page2[0].Diff[0].From) != "81" || string(page2[0].Diff[0].To) != "82" {
		t.Errorf("diffs chain badly: %+v / %+v", page2[0].Diff, page2[1].Diff)
	}
	if _, _, err := r.engine.Revisions(ctx, project, "", 2, "bogus"); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("bad cursor: %v", err)
	}
	only, _, _ := r.engine.Revisions(ctx, project, config.KindQA, 10, "")
	if len(only) != 1 {
		t.Errorf("kind filter returned %d", len(only))
	}
}

var exampleFiles = map[config.Kind]string{
	config.KindQA: "qa.yaml", config.KindThresholds: "thresholds.yaml", config.KindEnvironments: "environments.yaml",
	config.KindAreas: "areas.yaml", config.KindTemplate: "template.yaml", config.KindVoice: "voice.yaml",
	config.KindStrategy: "strategy.yaml", config.KindMemory: "memory.yaml",
}

func TestConfig_AC6_EveryExampleFileIsValidForItsKind(t *testing.T) {
	for kind, file := range exampleFiles {
		doc, err := config.ParseYAML(readExample(t, file))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		effective := mergeOver(config.Defaults(kind), doc)
		if err := config.Validate(kind, mustMarshal(t, effective)); err != nil {
			t.Errorf("%s as %s: %v", file, kind, err)
		}
	}
	if _, err := config.ParseYAML(readExample(t, "template.full.yaml")); err != nil {
		t.Errorf("template.full.yaml: %v", err)
	} else if err := config.Validate(config.KindTemplate, mustMarshal(t, mustYAML(t, "template.full.yaml"))); err != nil {
		t.Errorf("template.full.yaml as template: %v", err)
	}
}

func mustYAML(t *testing.T, file string) config.Doc {
	t.Helper()
	d, err := config.ParseYAML(readExample(t, file))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mergeOver(base, over config.Doc) config.Doc {
	out := config.Doc{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		bm, bok := out[k].(map[string]any)
		om, ook := v.(map[string]any)
		if bok && ook {
			out[k] = mergeOver(bm, om)
			continue
		}
		out[k] = v
	}
	return out
}

func TestConfig_AC6_EveryExampleIsAcceptedByPutAndAMutatedCopyIsRefused(t *testing.T) {
	mutations := map[config.Kind]struct {
		mutate  func(d config.Doc)
		pointer string
	}{
		config.KindQA:           {func(d config.Doc) { d["pipeline"].(map[string]any)["planApproval"] = "maybe" }, "/pipeline/planApproval"},
		config.KindThresholds:   {func(d config.Doc) { d["apiBreaking"] = "ignore" }, "/apiBreaking"},
		config.KindEnvironments: {func(d config.Doc) { d["environments"].([]any)[0].(map[string]any)["allowLoad"] = "yes" }, "/environments/0/allowLoad"},
		config.KindAreas:        {func(d config.Doc) { d["areas"].([]any)[0].(map[string]any)["slug"] = "Not A Slug" }, "/areas/0/slug"},
		config.KindTemplate:     {func(d config.Doc) { d["descriptionSections"] = []any{} }, "/descriptionSections"},
		config.KindVoice:        {func(d config.Doc) { d["audio"].(map[string]any)["sampleRate"] = "high" }, "/audio/sampleRate"},
		config.KindStrategy:     {func(d config.Doc) { d["strategies"].([]any)[0].(map[string]any)["status"] = "live" }, "/strategies/0/status"},
		config.KindMemory:       {func(d config.Doc) { d["sync"] = "sometimes" }, "/sync"},
	}
	for _, kind := range config.Kinds {
		r := newRig(t)
		doc := mustYAML(t, exampleFiles[kind])
		if _, err := r.engine.Put(context.Background(), project, kind, mustMarshal(t, doc), "u"); err != nil {
			t.Errorf("%s: example rejected: %v", kind, err)
			continue
		}
		bad := mustYAML(t, exampleFiles[kind])
		m := mutations[kind]
		m.mutate(bad)
		_, err := r.engine.Put(context.Background(), project, kind, mustMarshal(t, bad), "u")
		var ve *config.ValidationError
		if !errors.As(err, &ve) || ve.Kind != kind {
			t.Errorf("%s: mutated copy: err = %v, want a ValidationError", kind, err)
			continue
		}
		if m.pointer != "" && !ve.Has(m.pointer) {
			t.Errorf("%s: violations %+v, want one at %s", kind, ve.Violations, m.pointer)
		}
	}
}

func TestConfig_AC6_MergePrecedenceIsDefaultThenRepoThenRevision(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	setRepo(r, map[string]string{
		"qa":         "configSync: both\nmanualQueue:\n  slaHours: 12\nbudget:\n  perRunUsd: 10\njira:\n  transitions:\n    qaPassed: Passed\n",
		"thresholds": "mutationScore: 70\nvoice:\n  werMax: 0.1\n",
	})
	r.put(t, config.KindQA, `{"configSync":"both","budget":{"perRunUsd":40},"jira":{"transitions":{"qaFailed":"Failed"}}}`)
	cfg, sources, err := r.engine.Effective(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	qa := cfg.Docs[config.KindQA]
	rev := "revision:" + cfg.Revisions[config.KindQA]
	for _, c := range []struct {
		key  string
		path []string
		want any
		src  string
	}{
		{"qa.budget.perRunUsd", []string{"budget", "perRunUsd"}, 40.0, rev},
		{"qa.manualQueue.slaHours", []string{"manualQueue", "slaHours"}, 12.0, config.SourceRepo},
		{"qa.evidence.ttlDays", []string{"evidence", "ttlDays"}, 90.0, config.SourceDefault},
		{"qa.jira.transitions.qaPassed", []string{"jira", "transitions", "qaPassed"}, "Passed", config.SourceRepo},
		{"qa.jira.transitions.qaFailed", []string{"jira", "transitions", "qaFailed"}, "Failed", rev},
		{"qa.jira.stepsTarget", []string{"jira", "stepsTarget"}, "description_section", config.SourceDefault},
	} {
		if got := value(t, qa, c.path...); got != c.want || sources[c.key] != c.src {
			t.Errorf("%s = %v from %q, want %v from %q", c.key, got, sources[c.key], c.want, c.src)
		}
	}
	th := cfg.Docs[config.KindThresholds]
	if value(t, th, "voice", "werMax") != 0.1 || value(t, th, "voice", "judgeMin") != 4.0 || sources["thresholds.voice.werMax"] != config.SourceRepo || sources["thresholds.voice.judgeMin"] != config.SourceDefault {
		t.Errorf("nested merge lost a key: %v / %v", th["voice"], sources)
	}
}

func TestConfig_AC6_ArraysAreReplacedNotMerged(t *testing.T) {
	r := newRig(t)
	r.put(t, config.KindQA, `{"skills":{"basePack":["a","b"]}}`)
	r.put(t, config.KindQA, `{"skills":{"basePack":["c"]}}`)
	cfg, _, _ := r.engine.Effective(context.Background(), project)
	got, _ := value(t, cfg.Docs[config.KindQA], "skills", "basePack").([]any)
	if len(got) != 1 || got[0] != "c" {
		t.Errorf("basePack = %v, want [c]", got)
	}
	if value(t, cfg.Docs[config.KindQA], "skills", "costCeiling") != "low" {
		t.Error("a sibling default was lost when the array was replaced")
	}
}

func TestConfig_AC6_DiffListsAddRemoveAndReplace(t *testing.T) {
	a := config.Doc{"keep": 1.0, "gone": "x", "n": config.Doc{"a": 1.0, "arr": []any{1.0, 2.0}}, "a/b": true}
	b := config.Doc{"keep": 1.0, "new": []any{"y"}, "n": config.Doc{"a": 2.0, "arr": []any{1.0, 3.0}}, "a/b": false}
	got := config.Diff(a, b)
	want := []struct{ path, op, from, to string }{
		{"/a~1b", "replace", "true", "false"},
		{"/gone", "remove", `"x"`, ""},
		{"/n/a", "replace", "1", "2"},
		{"/n/arr", "replace", "[1,2]", "[1,3]"},
		{"/new", "add", "", `["y"]`},
	}
	if len(got) != len(want) {
		t.Fatalf("diff = %+v", got)
	}
	for i, w := range want {
		g := got[i]
		if g.Path != w.path || g.Op != w.op || string(g.From) != w.from || string(g.To) != w.to {
			t.Errorf("change %d = %+v, want %+v", i, g, w)
		}
	}
	if d := config.Diff(a, a); d == nil || len(d) != 0 {
		t.Errorf("Diff of equal documents = %#v, want an empty list", d)
	}
}

func TestConfig_AC6_LoaderCachesFor30SecondsAndTheEventInvalidates(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	loader := &config.Loader{Engine: r.engine, Clock: r.clock}
	if err := loader.Subscribe(subscriberOf{r.bus}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := loader.Load(ctx, project)
	if err != nil || cfg.Docs[config.KindThresholds]["retries"] != 2.0 {
		t.Fatalf("first Load: %v %v", cfg.Docs[config.KindThresholds]["retries"], err)
	}

	// A write that publishes no event is invisible until the TTL passes.
	quiet := newRigWith(t, r, func(o *config.Options) { o.Bus = nil })
	if _, err := quiet.Put(ctx, project, config.KindThresholds, []byte(`{"retries":4}`), "u"); err != nil {
		t.Fatal(err)
	}
	cfg, _, _ = loader.Load(ctx, project)
	if cfg.Docs[config.KindThresholds]["retries"] != 2.0 {
		t.Errorf("cache was bypassed inside the TTL: retries = %v", cfg.Docs[config.KindThresholds]["retries"])
	}
	r.clock.Advance(29 * time.Second)
	if cfg, _, _ = loader.Load(ctx, project); cfg.Docs[config.KindThresholds]["retries"] != 2.0 {
		t.Error("cache expired before 30 s")
	}
	r.clock.Advance(2 * time.Second)
	if cfg, _, _ = loader.Load(ctx, project); cfg.Docs[config.KindThresholds]["retries"] != 4.0 {
		t.Errorf("cache outlived 30 s: retries = %v", cfg.Docs[config.KindThresholds]["retries"])
	}

	// A write that publishes config.revised drops the entry at once.
	if _, err := r.engine.Put(ctx, project, config.KindThresholds, []byte(`{"retries":5}`), "u"); err != nil {
		t.Fatal(err)
	}
	if cfg, _, _ = loader.Load(ctx, project); cfg.Docs[config.KindThresholds]["retries"] != 5.0 {
		t.Errorf("config.revised did not invalidate: retries = %v", cfg.Docs[config.KindThresholds]["retries"])
	}
}

func TestConfig_AC6_EventForAnotherProjectKeepsTheCache(t *testing.T) {
	r := newRig(t)
	loader := &config.Loader{Engine: r.engine, Clock: r.clock}
	if err := loader.Subscribe(subscriberOf{r.bus}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loader.Load(context.Background(), project); err != nil {
		t.Fatal(err)
	}
	quiet := newRigWith(t, r, func(o *config.Options) { o.Bus = nil })
	if _, err := quiet.Put(context.Background(), project, config.KindThresholds, []byte(`{"retries":4}`), "u"); err != nil {
		t.Fatal(err)
	}
	if err := r.bus.Publish(context.Background(), bus.Event{Type: bus.TypeConfigRevised, Data: map[string]any{
		"projectId": "p-other", "revisionId": "x", "kind": "qa", "actor": "u",
	}}); err != nil {
		t.Fatal(err)
	}
	cfg, _, _ := loader.Load(context.Background(), project)
	if cfg.Docs[config.KindThresholds]["retries"] != 2.0 {
		t.Error("an event for another project dropped this project's cache")
	}
}

type subscriberOf struct{ b *bus.FakeBus }

func (s subscriberOf) Handle(eventType string, h bus.Handler) error {
	return s.b.Subscribe("qa-worker", eventType, h)
}

func newRigWith(t *testing.T, r *rig, tweak func(*config.Options)) *config.Engine {
	t.Helper()
	o := config.Options{Store: r.store, Repo: r.repo, Bus: r.bus, Clock: r.clock}
	tweak(&o)
	e, err := config.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestConfig_AC6_ReaderImplementsTheConfigReaderPort(t *testing.T) {
	r := newRig(t)
	r.put(t, config.KindQA, `{"manualQueue":{"slaHours":36}}`)
	var reader ports.ConfigReader = config.Reader{From: r.engine}
	cfg, sources, err := reader.Effective(context.Background(), project)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ManualQueue == nil || cfg.ManualQueue.SLAHours != 36 || cfg.Evidence == nil || cfg.Evidence.TTLDays != 90 {
		t.Errorf("config = %+v", cfg)
	}
	if !strings.HasPrefix(sources["manualQueue.slaHours"], "revision:") || sources["evidence.ttlDays"] != config.SourceDefault {
		t.Errorf("sources = %v", sources)
	}
	if _, _, err := reader.Effective(context.Background(), "p-missing"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown project: %v, want ports.ErrNotFound", err)
	}
	if _, _, err := reader.Effective(context.Background(), ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty project: %v, want ports.ErrInvalid", err)
	}
	cached := config.Reader{From: config.LoaderSource{Loader: &config.Loader{Engine: r.engine, Clock: r.clock}}}
	if c, _, err := cached.Effective(context.Background(), project); err != nil || c.ManualQueue.SLAHours != 36 {
		t.Errorf("cached reader = %+v, %v", c, err)
	}
}

// gitScm mirrors a push into the fake Scm, which has no Git behind it.
type gitScm struct {
	*fakes.Git
	scm      *fakes.Scm
	dir      string
	nothing  bool
	pushedTo string
}

func (g *gitScm) Commit(ctx context.Context, dir, msg string, tr map[string]string) (string, error) {
	g.dir = dir
	if g.nothing {
		return "", ports.ErrNothingToCommit
	}
	return g.Git.Commit(ctx, dir, msg, tr)
}

func (g *gitScm) Push(ctx context.Context, dir, remote, branch string) error {
	if err := g.Git.Push(ctx, dir, remote, branch); err != nil {
		return err
	}
	g.pushedTo = branch
	if err := g.scm.CreateBranch(ctx, branch, "main"); err != nil {
		return err
	}
	return filepath.WalkDir(filepath.Join(dir, ".forge"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		g.scm.SetFile(branch, filepath.ToSlash(rel), b)
		return nil
	})
}

func syncRig(t *testing.T, nothing bool) (*rig, *gitScm) {
	t.Helper()
	g := &gitScm{Git: fakes.NewGit(), nothing: nothing}
	r := newRig(t, func(o *config.Options, r *rig) {
		g.scm = r.scm
		o.Writer = config.GitWriter{
			Resolve: func(context.Context, string) (config.GitTarget, error) {
				return config.GitTarget{Git: g, Scm: r.scm, URL: "https://scm.fake/hos.git", Base: "main"}, nil
			},
			Now: func() time.Time { return time.Date(2026, 10, 7, 12, 30, 0, 0, time.UTC) }, TempDir: t.TempDir(),
		}
	})
	return r, g
}

func TestConfig_AC6_SyncPushOpensAPullRequestLimitedToForgeQAFiles(t *testing.T) {
	r, g := syncRig(t, false)
	ctx := context.Background()
	r.scm.SetFile("main", "src/main.go", []byte("package main"))
	r.put(t, config.KindThresholds, `{"coverageChangedPct":85}`)
	r.put(t, config.KindQA, `{"manualQueue":{"slaHours":48}}`)

	res, err := r.engine.Sync(ctx, project, config.SyncPush, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.PullRequest == nil || res.PullRequest.Base != "main" || !strings.HasPrefix(res.PullRequest.Head, "forge-qa/config-20261007-123000") {
		t.Fatalf("pull request = %+v", res.PullRequest)
	}
	want := []string{".forge/qa/qa.yaml", ".forge/qa/thresholds.yaml"}
	if strings.Join(res.Files, ",") != strings.Join(want, ",") {
		t.Errorf("files = %v, want %v", res.Files, want)
	}
	files, _ := r.scm.ListFiles(ctx, g.pushedTo, ".forge/qa")
	if len(files) != 2 {
		t.Errorf("branch has %+v under .forge/qa", files)
	}
	body, err := r.scm.GetFile(ctx, g.pushedTo, ".forge/qa/thresholds.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.ParseYAML(body)
	if err != nil || doc["coverageChangedPct"] != 85.0 || len(doc) != 1 {
		t.Errorf("thresholds.yaml = %q (%v): want the store's body, YAML, only the keys that were set", body, err)
	}
	if _, err := r.scm.GetFile(ctx, "main", ".forge/qa/qa.yaml"); !errors.Is(err, ports.ErrNotFound) {
		t.Error("push wrote to the base branch")
	}
	if _, err := os.Stat(g.dir); !os.IsNotExist(err) {
		t.Errorf("working copy %s was left behind", g.dir)
	}
}

func TestConfig_AC6_SyncPushRefusesPathsOutsideForgeQAAndHandlesNoChange(t *testing.T) {
	r, _ := syncRig(t, false)
	w := config.GitWriter{Resolve: func(context.Context, string) (config.GitTarget, error) {
		t.Fatal("resolved a target for a path outside .forge/qa")
		return config.GitTarget{}, nil
	}}
	for _, p := range []string{"src/main.go", ".forge/qa/../../etc/passwd", ".forge/other/x.yaml", "/.forge/qa/a.yaml", ".forge/qa"} {
		if _, _, err := w.Propose(context.Background(), project, map[string][]byte{p: []byte("x")}, "t", "b"); !errors.Is(err, config.ErrInvalid) {
			t.Errorf("%q: err = %v, want ErrInvalid", p, err)
		}
	}

	r2, _ := syncRig(t, true)
	r2.put(t, config.KindQA, `{"manualQueue":{"slaHours":48}}`)
	res, err := r2.engine.Sync(context.Background(), project, config.SyncPush, "u")
	if err != nil || res.PullRequest != nil || len(res.Unchanged) != 1 || len(r2.scm.CallsTo("OpenPR")) != 0 {
		t.Errorf("nothing to commit: %+v, %v", res, err)
	}
	res, err = r.engine.Sync(context.Background(), project, config.SyncPush, "u")
	if err != nil || res.PullRequest != nil || len(res.Files) != 0 {
		t.Errorf("an empty store: %+v, %v", res, err)
	}
}

func TestConfig_AC6_SyncPullImportsRepoFilesAsRevisions(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	setRepo(r, map[string]string{
		"thresholds": "coverageChangedPct: 88\n",
		"qa":         "pipeline:\n  planApproval: maybe\n",
		"areas":      string(readExample(t, "areas.yaml")),
	})
	res, err := r.engine.Sync(ctx, project, config.SyncPull, "sync-user")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Revisions) != 2 || res.Revisions[0].Kind != config.KindThresholds || res.Revisions[1].Kind != config.KindAreas {
		t.Fatalf("revisions = %+v", res.Revisions)
	}
	if res.Revisions[0].Actor != "sync-user" || string(res.Revisions[0].Diff[0].To) != "88" {
		t.Errorf("revision = %+v", res.Revisions[0])
	}
	if why := res.Skipped[config.KindQA]; !strings.Contains(why, "/pipeline/planApproval") {
		t.Errorf("skipped = %v, want qa skipped at /pipeline/planApproval", res.Skipped)
	}
	if revs, _ := r.store.List(ctx, project, config.KindQA); len(revs) != 0 {
		t.Error("an invalid file became a revision")
	}
	again, err := r.engine.Sync(ctx, project, config.SyncPull, "sync-user")
	if err != nil || len(again.Revisions) != 0 || len(again.Unchanged) != 2 {
		t.Errorf("second pull = %+v, %v; want no new revisions", again, err)
	}
	cfg, _, _ := r.engine.Effective(ctx, project)
	if cfg.Docs[config.KindThresholds]["coverageChangedPct"] != 88.0 {
		t.Error("pulled value is not effective")
	}
}

func TestConfig_AC6_SyncRejectsABadDirectionAndAProjectWithoutARepo(t *testing.T) {
	r := newRig(t, func(o *config.Options, _ *rig) { o.Repo, o.Writer = nil, nil })
	ctx := context.Background()
	if _, err := r.engine.Sync(ctx, project, "sideways", "u"); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("direction: %v", err)
	}
	for _, d := range []string{config.SyncPull, config.SyncPush} {
		if _, err := r.engine.Sync(ctx, project, d, "u"); !errors.Is(err, config.ErrNoRepo) {
			t.Errorf("%s without a repo: %v, want ErrNoRepo", d, err)
		}
	}
	if _, err := r.engine.Sync(ctx, "p-missing", config.SyncPull, "u"); !errors.Is(err, config.ErrNotFound) {
		t.Errorf("unknown project: %v", err)
	}
}

func TestConfig_AC6_SchemasOfEveryKindRejectWrongTypes(t *testing.T) {
	if _, err := config.ParseKind("qa"); err != nil {
		t.Fatal(err)
	}
	if _, err := config.ParseKind("secrets"); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("ParseKind(secrets) = %v", err)
	}
	if err := config.Validate(config.Kind("secrets"), []byte(`{}`)); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("Validate unknown kind = %v", err)
	}
	if err := config.Validate(config.KindQA, []byte(`not json`)); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("Validate bad json = %v", err)
	}
	if _, err := config.New(config.Options{}); !errors.Is(err, config.ErrInvalid) {
		t.Errorf("New without a store = %v", err)
	}
	for _, k := range config.Kinds {
		if k.RepoPath() != ".forge/qa/"+string(k)+".yaml" {
			t.Errorf("RepoPath(%s) = %s", k, k.RepoPath())
		}
	}
	var _ = common.ProjectConfig{}
	var _ = fakes.NewScm
}
