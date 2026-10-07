package library_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestLibrary_AC1_registerCreatesVersionedCandidate(t *testing.T) {
	e := newEnv(t)
	reg := mustRegister(t, e, run("01RUN1"), retentionAsset())

	a := reg.Asset
	if !reg.Created || !reg.Changed || reg.Version != 1 || reg.Supersedes != "" {
		t.Fatalf("registration = %+v, want created version 1", reg)
	}
	if a.Approval != common.AssetApprovalCandidate || a.Kind != common.AssetKindTest || a.SkillKey != "redis-inject" || a.Origin != common.AssetOriginRun {
		t.Errorf("asset = %+v, want candidate test of redis-inject from a run", a)
	}
	if len(a.Fingerprint) != 64 || !a.Reusable || a.Retired {
		t.Errorf("fingerprint %q reusable %v retired %v", a.Fingerprint, a.Reusable, a.Retired)
	}
	wantProv := &common.AssetProvenance{RunID: "01RUN1", TicketRef: "FQA-100", StepsRev: 3, ACIDs: []string{"AC-1"}}
	if !reflect.DeepEqual(a.Provenance, wantProv) {
		t.Errorf("provenance = %+v, want %+v", a.Provenance, wantProv)
	}
	rec := stored(t, e, a.ID)
	if rec.Asset.ProjectID != project || rec.Asset.Path != "tests/redis/retention_ac1_test.go" || rec.Version != 1 {
		t.Errorf("stored row = %+v", rec)
	}
	versions, err := e.lib.Versions(ctx, a.ID)
	if err != nil || len(versions) != 1 || versions[0].Version != 1 || versions[0].Fingerprint != a.Fingerprint || versions[0].Supersedes != "" {
		t.Fatalf("versions = %+v err %v, want one version 1 with no supersedes", versions, err)
	}

	evts := events(e, bus.TypeAssetRegistered)
	if len(evts) != 1 {
		t.Fatalf("asset.registered published %d times, want 1", len(evts))
	}
	if d := evts[0].Data; d["assetId"] != a.ID || d["projectId"] != project || d["skillKey"] != "redis-inject" || d["approval"] != "candidate" {
		t.Errorf("event data = %v", d)
	}

	again := mustRegister(t, e, run("01RUN2"), retentionAsset())
	if again.Changed || again.Created || again.Version != 1 || again.Asset.ID != a.ID {
		t.Errorf("identical content registered again as %+v, want the stored asset unchanged", again)
	}
	if got, _ := e.lib.Versions(ctx, a.ID); len(got) != 1 {
		t.Errorf("identical content created %d versions, want 1", len(got))
	}
	if n := len(events(e, bus.TypeAssetRegistered)); n != 1 {
		t.Errorf("identical content published asset.registered again (%d events)", n)
	}
	if rec := stored(t, e, a.ID); rec.Asset.Provenance.RunID != "01RUN1" {
		t.Errorf("identical content rewrote provenance to run %s", rec.Asset.Provenance.RunID)
	}

	changed := retentionAsset()
	changed.Content = append(changed.Content, []byte("\nfunc TestRetention_AC2_keepsRecent(t *testing.T) {}\n")...)
	v2 := mustRegister(t, e, run("01RUN3"), changed)
	if v2.Created || !v2.Changed || v2.Version != 2 || v2.Asset.ID != a.ID || v2.Asset.Fingerprint == a.Fingerprint {
		t.Fatalf("changed content registered as %+v, want version 2 of the same asset", v2)
	}
	versions, _ = e.lib.Versions(ctx, a.ID)
	if len(versions) != 2 || versions[1].Version != 2 || versions[1].Supersedes != versions[0].ID || v2.Supersedes != versions[0].ID {
		t.Fatalf("versions = %+v, want version 2 superseding version 1 (%s)", versions, versions[0].ID)
	}
	if v2.Asset.Provenance.RunID != "01RUN3" {
		t.Errorf("version 2 provenance run = %s, want 01RUN3", v2.Asset.Provenance.RunID)
	}
	if n := len(events(e, bus.TypeAssetRegistered)); n != 2 {
		t.Errorf("asset.registered published %d times after two versions, want 2", n)
	}
}

func TestLibrary_AC1_newVersionReturnsToCandidate(t *testing.T) {
	e := newEnv(t)
	reg := mustRegister(t, e, run("01RUN1"), retentionAsset())
	if _, err := e.lib.Approve(ctx, reg.Asset.ID, "user-ana", "reviewed"); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	record(t, e, reg.Asset.ID, common.TestStatusPass, false)

	changed := retentionAsset()
	changed.Content = []byte(retentionTest + "// reworked\n")
	v2 := mustRegister(t, e, run("01RUN2"), changed)
	if v2.Asset.Approval != common.AssetApprovalCandidate || v2.Asset.Stats.Uses != 0 {
		t.Errorf("new version = approval %s stats %+v, want a candidate with cleared stats", v2.Asset.Approval, v2.Asset.Stats)
	}
}

func TestLibrary_AC1_registerValidates(t *testing.T) {
	e := newEnv(t)
	good := retentionAsset()
	cases := map[string]struct {
		run library.Run
		in  func(a *library.Asset)
	}{
		"no project":     {library.Run{RunID: "r"}, func(*library.Asset) {}},
		"bad kind":       {run("r"), func(a *library.Asset) { a.Kind = "spreadsheet" }},
		"no skill":       {run("r"), func(a *library.Asset) { a.SkillKey = "" }},
		"no path":        {run("r"), func(a *library.Asset) { a.Path = "" }},
		"no name":        {run("r"), func(a *library.Asset) { a.Name = "" }},
		"no body":        {run("r"), func(a *library.Asset) { a.Content = nil }},
		"bad origin":     {run("r"), func(a *library.Asset) { a.Origin = "alien" }},
		"object missing": {run("r"), func(a *library.Asset) { a.Content, a.ObjectKey = nil, "no/such/key" }},
	}
	for name, c := range cases {
		a := good
		c.in(&a)
		_, err := e.lib.Register(ctx, c.run, a)
		if err == nil {
			t.Errorf("%s: Register succeeded, want an error", name)
			continue
		}
		if name != "object missing" && !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
		if name == "object missing" && !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
	if n := len(e.bus.Events()); n != 0 {
		t.Errorf("refused registrations published %d events", n)
	}
}

func TestLibrary_AC1_objectKeyAssetIsFingerprintedFromTheObject(t *testing.T) {
	store := fakes.NewObjectStore()
	e := newEnv(t, func(d *library.Deps, _ *env) { d.Objects = store })
	wav := append([]byte("RIFF\x00\x00\x00\x00WAVE"), bytes.Repeat([]byte{0x00, 0xFF, 0x7F}, 40)...)
	if _, err := store.Put(ctx, "voice/greeting.wav", bytes.NewReader(wav), int64(len(wav)), "audio/wav"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	reg := mustRegister(t, e, run("01RUN1"), library.Asset{
		Kind: common.AssetKindWav, SkillKey: "twoway-voice", Path: "voice/greeting.wav", Name: "greeting.wav", ObjectKey: "voice/greeting.wav",
	})
	if reg.Asset.Fingerprint != library.FingerprintRaw(wav) {
		t.Errorf("wav fingerprint = %s, want sha256 of the raw bytes %s", reg.Asset.Fingerprint, library.FingerprintRaw(wav))
	}
	if reg.Asset.ObjectKey != "voice/greeting.wav" || reg.Asset.Kind != common.AssetKindWav {
		t.Errorf("asset = %+v", reg.Asset)
	}
	if rec := stored(t, e, reg.Asset.ID); rec.Excerpt != "" {
		t.Errorf("a wav asset has the excerpt %q, want none", rec.Excerpt)
	}
}

func TestLibrary_AC1_publishFailureKeepsTheStoredAsset(t *testing.T) {
	e := newEnv(t, func(d *library.Deps, _ *env) { d.Bus = failingBus{} })
	reg, err := e.lib.Register(ctx, run("01RUN1"), retentionAsset())
	if err == nil || reg.Asset.ID == "" {
		t.Fatalf("Register = %+v, %v; want the stored asset and the publish error", reg, err)
	}
	if _, serr := e.store.Get(ctx, reg.Asset.ID); serr != nil {
		t.Errorf("asset not stored: %v", serr)
	}
}

type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return errors.New("bus down") }

func TestLibrary_AC2_twoCleanPassesApproveAutomatically(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset

	first := record(t, e, a.ID, common.TestStatusPass, false)
	if first.Approved || first.Asset.Approval != common.AssetApprovalCandidate {
		t.Fatalf("one pass approved the asset: %+v", first)
	}
	if n := len(events(e, bus.TypeAssetApproved)); n != 0 {
		t.Fatalf("asset.approved published after one pass (%d events)", n)
	}
	second := record(t, e, a.ID, common.TestStatusPass, false)
	if !second.Approved || second.Asset.Approval != common.AssetApprovalApproved {
		t.Fatalf("two passes left the asset %s, want approved", second.Asset.Approval)
	}
	if got := stored(t, e, a.ID).Asset.Approval; got != common.AssetApprovalApproved {
		t.Errorf("stored approval = %s, want approved", got)
	}
	evts := events(e, bus.TypeAssetApproved)
	if len(evts) != 1 {
		t.Fatalf("asset.approved published %d times, want 1", len(evts))
	}
	if d := evts[0].Data; d["assetId"] != a.ID || d["projectId"] != project || d["approval"] != "approved" || d["actor"] != "system" {
		t.Errorf("event data = %v, want approved by system", d)
	}
	st := second.Asset.Stats
	if st.Uses != 2 || st.Passes != 2 || st.Fails != 0 || st.Flakes != 0 || st.LastUsedAt == nil || !st.LastUsedAt.Equal(e.clock.Now()) {
		t.Errorf("stats = %+v, want 2 uses and 2 passes at the clock time", st)
	}

	record(t, e, a.ID, common.TestStatusPass, false)
	if n := len(events(e, bus.TypeAssetApproved)); n != 1 {
		t.Errorf("a third pass published asset.approved again (%d events)", n)
	}
}

func TestLibrary_AC2_flakyOrFailedRunsDoNotCountTowardApproval(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset

	record(t, e, a.ID, common.TestStatusPass, false)
	record(t, e, a.ID, common.TestStatusPass, true)
	ch := record(t, e, a.ID, common.TestStatusPass, false)
	if ch.Approved {
		t.Fatalf("a flaky pass between two clean passes still approved the asset")
	}
	record(t, e, a.ID, common.TestStatusFail, false)
	if ch := record(t, e, a.ID, common.TestStatusPass, false); ch.Approved {
		t.Fatalf("a failure between passes still approved the asset")
	}
	ch = record(t, e, a.ID, common.TestStatusPass, false)
	if !ch.Approved {
		t.Fatalf("two clean passes in a row did not approve: %+v", ch.Asset.Stats)
	}
	if st := ch.Asset.Stats; st.Uses != 6 || st.Passes != 5 || st.Fails != 1 || st.Flakes != 1 {
		t.Errorf("stats = %+v, want 6 uses, 5 passes, 1 fail, 1 flake", st)
	}
}

func TestLibrary_AC2_thresholdComesFromProjectConfig(t *testing.T) {
	e := newEnv(t, withConfig(common.LibraryConfig{AutoApproveAfterPasses: 3, RetireAfterFails: 1}))
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	record(t, e, a.ID, common.TestStatusPass, false)
	if ch := record(t, e, a.ID, common.TestStatusPass, false); ch.Approved {
		t.Fatalf("approved after 2 passes with autoApproveAfterPasses 3")
	}
	if ch := record(t, e, a.ID, common.TestStatusPass, false); !ch.Approved {
		t.Fatalf("not approved after 3 passes with autoApproveAfterPasses 3")
	}
	if ch := record(t, e, a.ID, common.TestStatusFail, false); !ch.Retired {
		t.Fatalf("not retired after 1 failure with retireAfterFails 1")
	}
}

func TestLibrary_AC2_skippedResultsAndUnknownIDs(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	ch := record(t, e, a.ID, common.TestStatusSkipped, false)
	if ch.Asset.Stats.Uses != 0 || stored(t, e, a.ID).Asset.Stats.Uses != 0 {
		t.Errorf("a skipped result counted as a use: %+v", ch.Asset.Stats)
	}
	if _, err := e.lib.RecordResult(ctx, "01NONE", common.TestStatusPass, false); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown asset: err = %v, want ErrNotFound", err)
	}
	if _, err := e.lib.RecordResult(ctx, a.ID, "maybe", false); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("bad status: err = %v, want ErrInvalid", err)
	}
}

func approved(t *testing.T, e *env) common.TestAsset {
	t.Helper()
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	record(t, e, a.ID, common.TestStatusPass, false)
	if ch := record(t, e, a.ID, common.TestStatusPass, false); !ch.Approved {
		t.Fatalf("setup: asset not approved")
	}
	return a
}

func TestLibrary_AC3_threeFailuresRetireAndProposeAKnownFlake(t *testing.T) {
	e := newEnv(t)
	a := approved(t, e)

	record(t, e, a.ID, common.TestStatusFail, false)
	record(t, e, a.ID, common.TestStatusFail, true)
	if got := stored(t, e, a.ID).Asset; got.Approval != common.AssetApprovalApproved || !got.Reusable {
		t.Fatalf("two failures changed the asset: %+v", got)
	}
	ch := record(t, e, a.ID, common.TestStatusError, false)

	if !ch.Retired || ch.Asset.Approval != common.AssetApprovalRetired || ch.Asset.Reusable || !ch.Asset.Retired {
		t.Fatalf("after three failures: %+v, want retired, not reusable", ch.Asset)
	}
	got := stored(t, e, a.ID).Asset
	if got.Approval != common.AssetApprovalRetired || got.Reusable || !got.Retired {
		t.Errorf("stored asset = %+v, want retired and not reusable", got)
	}
	props := e.memory.entries()
	if len(props) != 1 || ch.Proposal == nil {
		t.Fatalf("memory proposals = %+v, want exactly one known_flakes proposal", props)
	}
	p := props[0]
	if p.Section != common.MemorySectionKnownFlakes || p.Status != common.MemoryStatusProposed || p.ProjectID != project {
		t.Errorf("proposal = %+v, want a proposed known_flakes entry of the project", p)
	}
	if !strings.Contains(p.Body, "TestRetention_AC1_trimsOldEntries") || !strings.Contains(p.Body, "tests/redis/retention_ac1_test.go") {
		t.Errorf("proposal body %q does not name the test", p.Body)
	}
	evts := events(e, bus.TypeAssetApproved)
	last := evts[len(evts)-1].Data
	if last["approval"] != "retired" || last["actor"] != "system" || last["assetId"] != a.ID {
		t.Errorf("retire event = %v, want approval retired by system", last)
	}

	record(t, e, a.ID, common.TestStatusFail, false)
	if n := len(e.memory.entries()); n != 1 {
		t.Errorf("a fourth failure proposed again (%d proposals)", n)
	}
}

func TestLibrary_AC3_noProposalWithoutAFlakyFailure(t *testing.T) {
	e := newEnv(t)
	a := approved(t, e)
	record(t, e, a.ID, common.TestStatusFail, false)
	record(t, e, a.ID, common.TestStatusFail, false)
	ch := record(t, e, a.ID, common.TestStatusFail, false)
	if !ch.Retired || ch.Proposal != nil || len(e.memory.entries()) != 0 {
		t.Errorf("retired %v proposal %v entries %v, want retired without a proposal", ch.Retired, ch.Proposal, e.memory.entries())
	}
}

func TestLibrary_AC3_aPassBreaksTheFailureStreak(t *testing.T) {
	e := newEnv(t)
	a := approved(t, e)
	steps := []struct {
		status common.TestStatus
		flaky  bool
	}{
		{common.TestStatusFail, true}, {common.TestStatusFail, true}, {common.TestStatusPass, false},
		{common.TestStatusFail, false}, {common.TestStatusFail, false},
	}
	for _, s := range steps {
		if ch := record(t, e, a.ID, s.status, s.flaky); ch.Retired {
			t.Fatalf("retired although no three failures came in a row")
		}
	}
	if got := stored(t, e, a.ID).Asset; got.Approval != common.AssetApprovalApproved || !got.Reusable {
		t.Errorf("asset = %+v, want still approved", got)
	}
	if ch := record(t, e, a.ID, common.TestStatusFail, false); !ch.Retired {
		t.Errorf("the third failure in a row did not retire")
	}
	if n := len(e.memory.entries()); n != 0 {
		t.Errorf("a flaky failure before the streak's pass leaked into the proposal (%d)", n)
	}
}

func TestLibrary_AC3_proposalFailureIsReportedAfterTheRetirementIsStored(t *testing.T) {
	e := newEnv(t)
	a := approved(t, e)
	e.memory.fail = errors.New("memory down")
	record(t, e, a.ID, common.TestStatusFail, true)
	record(t, e, a.ID, common.TestStatusFail, false)
	ch, err := e.lib.RecordResult(ctx, a.ID, common.TestStatusFail, false)
	if err == nil || !ch.Retired {
		t.Fatalf("RecordResult = %+v, %v; want the retired change and the memory error", ch, err)
	}
	if got := stored(t, e, a.ID).Asset.Approval; got != common.AssetApprovalRetired {
		t.Errorf("stored approval = %s, want retired", got)
	}
}

func TestLibrary_Decisions_approveRetireReinstateWriteAuditAndEvents(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset

	got, err := e.lib.Approve(ctx, a.ID, "user-ana", "reviewed in the console")
	if err != nil || got.Approval != common.AssetApprovalApproved {
		t.Fatalf("Approve = %+v, %v", got, err)
	}
	if _, err := e.lib.Approve(ctx, a.ID, "user-ana", ""); err != nil {
		t.Fatalf("second Approve: %v", err)
	}
	if n := len(e.audit.entries); n != 1 {
		t.Fatalf("audit rows after approving twice = %d, want 1 (the second call changed nothing)", n)
	}

	if _, err := e.lib.Reinstate(ctx, a.ID, "user-ana", "not retired"); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("Reinstate of an approved asset: err = %v, want ErrInvalidState", err)
	}
	got, err = e.lib.Retire(ctx, a.ID, "user-ana", "tests a removed feature")
	if err != nil || got.Approval != common.AssetApprovalRetired || got.Reusable || !got.Retired {
		t.Fatalf("Retire = %+v, %v", got, err)
	}
	if _, err := e.lib.Approve(ctx, a.ID, "user-ana", ""); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("Approve of a retired asset: err = %v, want ErrInvalidState", err)
	}
	got, err = e.lib.Reinstate(ctx, a.ID, "user-bo", "feature is back")
	if err != nil || got.Approval != common.AssetApprovalCandidate || !got.Reusable || got.Retired {
		t.Fatalf("Reinstate = %+v, %v", got, err)
	}

	wantActions := []string{library.AuditApprove, library.AuditRetire, library.AuditReinstate}
	if len(e.audit.entries) != 3 {
		t.Fatalf("audit entries = %+v, want 3", e.audit.entries)
	}
	for i, en := range e.audit.entries {
		if en.Action != wantActions[i] || en.ProjectID != project || en.Payload["assetId"] != a.ID || en.Actor == "" {
			t.Errorf("audit[%d] = %+v, want %s on the asset", i, en, wantActions[i])
		}
	}
	if p := e.audit.entries[1].Payload; p["from"] != "approved" || p["to"] != "retired" || p["reason"] != "tests a removed feature" {
		t.Errorf("retire audit payload = %v", p)
	}
	evts := events(e, bus.TypeAssetApproved)
	if len(evts) != 3 || evts[0].Data["actor"] != "user-ana" || evts[2].Data["actor"] != "user-bo" || evts[2].Data["approval"] != "candidate" {
		t.Errorf("approval events = %+v", evts)
	}
}

func TestLibrary_Decisions_reinstatedAssetEarnsApprovalAgain(t *testing.T) {
	e := newEnv(t)
	a := approved(t, e)
	for range 3 {
		record(t, e, a.ID, common.TestStatusFail, false)
	}
	if _, err := e.lib.Reinstate(ctx, a.ID, "user-ana", "fixed the test"); err != nil {
		t.Fatalf("Reinstate: %v", err)
	}
	if ch := record(t, e, a.ID, common.TestStatusFail, false); ch.Retired {
		t.Errorf("one failure retired a reinstated asset: the failure streak was not cleared")
	}
	record(t, e, a.ID, common.TestStatusPass, false)
	if ch := record(t, e, a.ID, common.TestStatusPass, false); !ch.Approved {
		t.Errorf("two clean passes did not approve the reinstated asset")
	}
}

func TestLibrary_Decisions_needAnActorAReasonAndAnAudit(t *testing.T) {
	e := newEnv(t)
	a := mustRegister(t, e, run("01RUN1"), retentionAsset()).Asset
	if _, err := e.lib.Approve(ctx, a.ID, " ", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Approve without actor: err = %v, want ErrInvalid", err)
	}
	if _, err := e.lib.Retire(ctx, a.ID, "user-ana", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Retire without reason: err = %v, want ErrInvalid", err)
	}
	if _, err := e.lib.Reinstate(ctx, a.ID, "user-ana", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Reinstate without reason: err = %v, want ErrInvalid", err)
	}
	if _, err := e.lib.Approve(ctx, "01NONE", "user-ana", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Approve unknown: err = %v, want ErrNotFound", err)
	}
	e.audit.fail = errors.New("audit down")
	if _, err := e.lib.Approve(ctx, a.ID, "user-ana", ""); err == nil {
		t.Fatalf("Approve succeeded although the audit write failed")
	}
	if got := stored(t, e, a.ID).Asset.Approval; got != common.AssetApprovalCandidate {
		t.Errorf("approval = %s after a failed audit, want candidate", got)
	}
	if n := len(events(e, bus.TypeAssetApproved)); n != 0 {
		t.Errorf("asset.approved published after a failed audit (%d)", n)
	}
}

func TestLibrary_New_reportsMissingCollaborators(t *testing.T) {
	_, err := library.New(library.Deps{}, library.Options{})
	if !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("New(empty) err = %v, want ErrInvalid", err)
	}
	for _, name := range []string{"Store", "Bus", "Memory", "Audit"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
}

func TestLibrary_AC5_portConformance(t *testing.T) {
	portstest.LibrarySuite(t, func() ports.Library {
		return newEnv(t).lib.Port()
	})
}

func TestLibrary_AC5_portApprovedOnlyForReuse(t *testing.T) {
	e := newEnv(t)
	p := e.lib.Port()
	cand, err := p.Register(ctx, common.TestAsset{ProjectID: project, SkillKey: "redis-inject", Path: "tests/a_test.go", Name: "TestA", Fingerprint: "fp-a", Kind: common.AssetKindTest})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	apr, err := p.Register(ctx, common.TestAsset{ProjectID: project, SkillKey: "redis-inject", Path: "tests/b_test.go", Name: "TestB", Fingerprint: "fp-b"})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := e.lib.Approve(ctx, apr.ID, "user-ana", ""); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	got, err := p.ForReuse(ctx, project, nil, "redis-inject", "anything")
	if err != nil || len(got) != 1 || got[0].ID != apr.ID {
		t.Fatalf("port ForReuse = %+v, %v; want only the approved asset (candidate %s)", got, err, cand.ID)
	}
	if _, err := p.Register(ctx, common.TestAsset{ProjectID: project, Fingerprint: "x"}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Register without path and name: err = %v, want ErrInvalid", err)
	}
}
