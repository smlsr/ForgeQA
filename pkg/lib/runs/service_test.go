//go:build integration

package runs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs/runstest"
)

func TestRuns_AC1_startCreatesQueuedRunLockAndEvent(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{Trigger: common.TriggerManual, Mode: common.RunModeFresh})

	if run.Pass != 1 || run.Status != common.RunStatusQueued || run.ID == "" || run.ProjectID != project {
		t.Fatalf("run = %+v, want pass 1 queued in %s", run, project)
	}
	if run.PreviousRunID != "" {
		t.Errorf("first pass has previous run %q", run.PreviousRunID)
	}
	lock, held := r.lock(ticket)
	if !held || lock.Holder != run.ID {
		t.Errorf("lock = %+v held=%v, want held by %s", lock, held, run.ID)
	}
	if q := r.queue(run.ID); q.State != string(common.WorkStateQueued) || q.TicketRef != ticket {
		t.Errorf("queue row = %+v, want state queued for %s", q, ticket)
	}
	evts := r.bus.EventsOfType(bus.TypeRunStarted)
	if len(evts) != 1 {
		t.Fatalf("%d run.started events, want 1", len(evts))
	}
	d := evts[0].Data
	for key, want := range map[string]string{"runId": run.ID, "projectId": project, "ticketRef": ticket, "mode": "fresh", "phase": "", "fromStage": "S00"} {
		if got, ok := d[key]; !ok || got != want {
			t.Errorf("event data %s = %v (present %v), want %q", key, got, ok, want)
		}
	}
	if pass := d["pass"]; fmt.Sprint(pass) != "1" {
		t.Errorf("event pass = %v, want 1", pass)
	}
}

func TestRuns_AC2_heldLockIsLockedErrorWithHolderAndExpiry(t *testing.T) {
	r := newRig(t)
	first := r.mustStart(common.RunRequest{})

	_, err := r.start(common.RunRequest{})
	var locked *runs.LockedError
	if !errors.As(err, &locked) {
		t.Fatalf("second start error = %v, want *LockedError", err)
	}
	if locked.Holder != first.ID {
		t.Errorf("holder = %q, want %q", locked.Holder, first.ID)
	}
	if want := r.clock.Now().Add(runs.DefaultLockTTL); !locked.ExpiresAt.Equal(want) {
		t.Errorf("expiresAt = %v, want %v (now + 2 h)", locked.ExpiresAt, want)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunStarted)); got != 1 {
		t.Errorf("%d run.started events after a refused start, want 1", got)
	}

	if _, err := r.svc.Start(context.Background(), r.qa, "", common.RunRequest{TicketRef: ticket}); !errors.Is(err, runs.ErrProjectRequired) {
		t.Errorf("start without a project = %v, want ErrProjectRequired", err)
	}
}

func TestRuns_PassNumberingAndPreviousRun(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-old", Project: project, Ticket: ticket, Pass: 4, Status: "pass", Overall: "pass"}.Insert(t, r.env)

	second := r.mustStart(common.RunRequest{Mode: common.RunModeRetest})
	if second.Pass != 5 || second.PreviousRunID != "run-old" {
		t.Fatalf("pass %d previous %q, want 5 and run-old", second.Pass, second.PreviousRunID)
	}
	if _, err := r.svc.Cancel(context.Background(), r.scope(), second.ID); err != nil {
		t.Fatal(err)
	}
	third := r.mustStart(common.RunRequest{})
	if third.Pass != 6 || third.PreviousRunID != second.ID {
		t.Errorf("pass %d previous %q, want 6 and %s", third.Pass, third.PreviousRunID, second.ID)
	}
}

func TestRuns_PassNumberingIsPerTicket(t *testing.T) {
	r := newRig(t)
	runstest.Ticket(t, r.env, project, "HOS-2")
	a := r.mustStart(common.RunRequest{TicketRef: "HOS-1"})
	b := r.mustStart(common.RunRequest{TicketRef: "HOS-2"})
	if a.Pass != 1 || b.Pass != 1 {
		t.Errorf("passes %d and %d, want 1 for each ticket", a.Pass, b.Pass)
	}
}

func TestRuns_ExpiredLockIsTakenOver(t *testing.T) {
	r := newRig(t)
	first := r.mustStart(common.RunRequest{})
	r.clock.Advance(runs.DefaultLockTTL + time.Minute)

	second := r.mustStart(common.RunRequest{})
	lock, _ := r.lock(ticket)
	if lock.Holder != second.ID || second.Pass != 2 || second.PreviousRunID != first.ID {
		t.Errorf("holder %q pass %d previous %q, want the new run to hold the lock at pass 2", lock.Holder, second.Pass, second.PreviousRunID)
	}
	if want := r.clock.Now().Add(runs.DefaultLockTTL); !lock.ExpiresAt.Equal(want) {
		t.Errorf("lock expires %v, want %v", lock.ExpiresAt, want)
	}
}

func TestRuns_LockTTLIsConfigurable(t *testing.T) {
	r := newRig(t, func(c *runs.Config) { c.LockTTL = 10 * time.Minute })
	run := r.mustStart(common.RunRequest{})
	lock, _ := r.lock(ticket)
	if want := r.clock.Now().Add(10 * time.Minute); !lock.ExpiresAt.Equal(want) || lock.Holder != run.ID {
		t.Errorf("lock = %+v, want expiry %v", lock, want)
	}
}

func TestRuns_IdempotencyKeyReturnsTheSameRunAndRejectsADifferentRequest(t *testing.T) {
	r := newRig(t)
	runstest.Ticket(t, r.env, project, "HOS-2")
	first := r.mustStart(common.RunRequest{IdempotencyKey: "k-1", Mode: common.RunModeFresh})

	again, err := r.start(common.RunRequest{IdempotencyKey: "k-1", Mode: common.RunModeFresh})
	if err != nil {
		t.Fatalf("same key, same request: %v", err)
	}
	if again.ID != first.ID || again.Pass != 1 {
		t.Errorf("replay returned %s pass %d, want %s pass 1", again.ID, again.Pass, first.ID)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunStarted)); got != 1 {
		t.Errorf("%d run.started events, want 1: a replay publishes nothing", got)
	}

	if _, err := r.start(common.RunRequest{IdempotencyKey: "k-1", TicketRef: "HOS-2"}); !errors.Is(err, runs.ErrIdempotencyConflict) {
		t.Errorf("same key for another ticket = %v, want ErrIdempotencyConflict", err)
	}
	if _, err := r.start(common.RunRequest{IdempotencyKey: "k-1", Mode: common.RunModeRetest}); !errors.Is(err, runs.ErrIdempotencyConflict) {
		t.Errorf("same key for another mode = %v, want ErrIdempotencyConflict", err)
	}
}

func TestRuns_PublishFailureReleasesTheTicket(t *testing.T) {
	r := newRig(t, func(c *runs.Config) { c.Bus = failingBus{} })
	_, err := r.start(common.RunRequest{})
	if !errors.Is(err, errBusDown) {
		t.Fatalf("start error = %v, want the bus error", err)
	}
	if _, held := r.lock(ticket); held {
		t.Error("the ticket stays locked by a run no worker heard of")
	}
	var status string
	r.env.Admin(func(tx *gorm.DB) {
		tx.Raw("SELECT status FROM qa_runs WHERE ticket_ref = ?", ticket).Scan(&status)
	})
	if status != string(common.RunStatusFailed) {
		t.Errorf("run status = %q, want failed", status)
	}
}

type tracker struct {
	ports.Tracker
	known map[string]bool
	err   error
}

func (k tracker) GetIssue(_ context.Context, key string) (common.RawIssue, error) {
	switch {
	case k.err != nil:
		return common.RawIssue{}, k.err
	case !k.known[key]:
		return common.RawIssue{}, ports.ErrNotFound
	}
	return common.RawIssue{Key: key}, nil
}

func TestRuns_UnknownTicketIsRefusedWithoutALock(t *testing.T) {
	r := newRig(t)
	if _, err := r.start(common.RunRequest{TicketRef: "NOPE-9"}); !errors.Is(err, runs.ErrTicketNotFound) {
		t.Errorf("unknown ticket = %v, want ErrTicketNotFound", err)
	}
	if _, held := r.lock("NOPE-9"); held {
		t.Error("a refused start left a lock")
	}
}

func TestRuns_TrackerConfirmsATicketThatIsNotLocal(t *testing.T) {
	tr := &tracker{known: map[string]bool{"HOS-77": true}}
	r := newRig(t, func(c *runs.Config) { c.Tracker = tr })
	if run, err := r.start(common.RunRequest{TicketRef: "HOS-77"}); err != nil || run.TicketRef != "HOS-77" {
		t.Errorf("tracker ticket: run %+v err %v", run, err)
	}
	if _, err := r.start(common.RunRequest{TicketRef: "HOS-78"}); !errors.Is(err, runs.ErrTicketNotFound) {
		t.Errorf("ticket unknown to the tracker = %v, want ErrTicketNotFound", err)
	}
	tr.err = errors.New("tracker down")
	if _, err := r.start(common.RunRequest{TicketRef: "HOS-79"}); err == nil || errors.Is(err, runs.ErrTicketNotFound) {
		t.Errorf("tracker failure = %v, want a plain error, not ticket_not_found", err)
	}
}

func TestRuns_ArchivedProjectTakesNoRuns(t *testing.T) {
	r := newRig(t)
	runstest.Archive(t, r.env, project)
	if _, err := r.start(common.RunRequest{}); !errors.Is(err, runs.ErrProjectArchived) {
		t.Errorf("archived project = %v, want ErrProjectArchived", err)
	}
}

func TestRuns_UnknownProjectIsNotFound(t *testing.T) {
	r := newRig(t)
	if _, err := r.svc.Start(context.Background(), r.qa, "p-nope", common.RunRequest{TicketRef: ticket}); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("unknown project = %v, want ErrNotFound", err)
	}
	if _, err := r.svc.Start(context.Background(), r.qa, dbtest.ProjectOther, common.RunRequest{TicketRef: ticket}); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("project of another tenant = %v, want ErrNotFound", err)
	}
}

func TestRuns_BudgetComesFromOptionsThenConfigThenDefault(t *testing.T) {
	r := newRig(t)
	runstest.Ticket(t, r.env, project, "HOS-2")
	runstest.Ticket(t, r.env, project, "HOS-3")

	if run := r.mustStart(common.RunRequest{}); run.BudgetUsdMicros != runs.DefaultBudgetUSDMicros {
		t.Errorf("default budget = %d, want %d", run.BudgetUsdMicros, runs.DefaultBudgetUSDMicros)
	}
	runstest.Settings(t, r.env, project, `{"budget":{"perRunUsd":7.5}}`)
	if run := r.mustStart(common.RunRequest{TicketRef: "HOS-2"}); run.BudgetUsdMicros != 7_500_000 {
		t.Errorf("project budget = %d, want 7500000", run.BudgetUsdMicros)
	}
	run := r.mustStart(common.RunRequest{TicketRef: "HOS-3", Options: common.RunOptions{BudgetUsdMicros: 1_250_000}})
	if run.BudgetUsdMicros != 1_250_000 {
		t.Errorf("option budget = %d, want 1250000", run.BudgetUsdMicros)
	}
}

func TestRuns_StartValidation(t *testing.T) {
	r := newRig(t)
	cases := map[string]common.RunRequest{
		"empty ticketRef":      {TicketRef: " "},
		"long ticketRef":       {TicketRef: strings.Repeat("A", 201)},
		"unknown trigger":      {Trigger: "carrier-pigeon"},
		"unknown mode":         {Mode: "chaos"},
		"manual_only mode":     {Mode: common.RunModeManualOnly},
		"unknown stage":        {Options: common.RunOptions{Stages: []common.StageID{"S99"}}},
		"unknown fromStage":    {FromStage: "S99"},
		"unknown phase":        {Phase: "Z"},
		"negative budget":      {Options: common.RunOptions{BudgetUsdMicros: -1}},
		"too many stages":      {Options: common.RunOptions{Stages: make([]common.StageID, 33)}},
		"unknown option stage": {Options: common.RunOptions{Stages: []common.StageID{common.StageS00, "nope"}}},
	}
	for name, req := range cases {
		if req.TicketRef == "" {
			req.TicketRef = ticket
		}
		if _, err := r.svc.Start(context.Background(), r.qa, project, req); !errors.Is(err, runs.ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestRuns_EveryDocumentedTriggerAndModeStarts(t *testing.T) {
	r := newRig(t)
	for _, trig := range []common.Trigger{"manual", "webhook", "poll", "schedule", "console", "ci"} {
		run, err := r.start(common.RunRequest{Trigger: trig})
		if err != nil {
			t.Fatalf("trigger %s: %v", trig, err)
		}
		if _, err := r.svc.Cancel(context.Background(), r.scope(), run.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []common.RunMode{"fresh", "retest", "test_fix", "replan", "regression"} {
		run, err := r.start(common.RunRequest{Mode: m})
		if err != nil {
			t.Fatalf("mode %s: %v", m, err)
		}
		if _, err := r.svc.Cancel(context.Background(), r.scope(), run.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRuns_StartStoresRefOptionsAndStages(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{
		Ref:       &common.RunRef{Branch: "feature/x", Commit: "abc123", PRURL: "https://git.example.test/pr/1"},
		FromStage: common.StageS03,
		Options:   common.RunOptions{DryRun: true, PlanApproval: true, Stages: []common.StageID{common.StageS03, common.StageS04}},
	})
	if run.Ref == nil || run.Ref.Branch != "feature/x" || run.Ref.PRURL == "" || run.FromStage != common.StageS03 {
		t.Errorf("run = %+v, want ref and fromStage stored", run)
	}
	d := r.bus.EventsOfType(bus.TypeRunStarted)[0].Data
	if d["fromStage"] != "S03" || d["dryRun"] != true || d["planApproval"] != true {
		t.Errorf("event data = %v", d)
	}
	if st, _ := d["stages"].([]any); len(st) != 2 || st[0] != "S03" || st[1] != "S04" {
		t.Errorf("event stages = %v, want [S03 S04]", d["stages"])
	}
}

func TestRuns_StartWritesAnAuditRow(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{})
	var n int64
	r.env.Admin(func(tx *gorm.DB) {
		tx.Raw("SELECT count(*) FROM qa_audit WHERE action = 'run.started' AND actor = 'u-qa' AND project_id = ? AND payload->>'runId' = ?", project, run.ID).Scan(&n)
	})
	if n != 1 {
		t.Errorf("%d audit rows for the start, want 1", n)
	}
}

func TestRuns_AC6_phaseStagesAndStepsGate(t *testing.T) {
	r := newRig(t)
	runstest.Settings(t, r.env, project, `{"pipeline":{"requireAcceptedSteps":true}}`)
	runstest.Run{ID: "run-steps", Project: project, Ticket: ticket, Status: "pass", Overall: "pass"}.Insert(t, r.env)
	runstest.StepSet(t, r.env, project, "run-steps", ticket, 1, "in_review")

	_, err := r.svc.StartPhase(context.Background(), r.qa, project, runs.PhaseRequest{TicketRef: ticket, Phase: common.PhaseC})
	if !errors.Is(err, runs.ErrStepsNotAccepted) {
		t.Fatalf("phase C with in_review steps = %v, want ErrStepsNotAccepted", err)
	}
	if _, held := r.lock(ticket); held {
		t.Error("a refused phase C start took the lock")
	}

	a, err := r.svc.StartPhase(context.Background(), r.qa, project, runs.PhaseRequest{TicketRef: ticket, Phase: common.PhaseA})
	if err != nil {
		t.Fatalf("phase A: %v", err)
	}
	if a.Phase != common.PhaseA || a.Status != common.RunStatusQueued {
		t.Errorf("phase A run = %+v", a)
	}
	st, _ := r.bus.EventsOfType(bus.TypeRunStarted)[0].Data["stages"].([]any)
	if len(st) != 3 || st[0] != "S00" || st[1] != "S01" || st[2] != "S02" {
		t.Errorf("phase A stages = %v, want [S00 S01 S02]", st)
	}
}

func TestRuns_PhaseCStartsWhenStepsAreAcceptedOrNotRequired(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-steps", Project: project, Ticket: ticket, Status: "pass", Overall: "pass"}.Insert(t, r.env)

	run, err := r.svc.StartPhase(context.Background(), r.qa, project, runs.PhaseRequest{TicketRef: ticket, Phase: common.PhaseC})
	if err != nil {
		t.Fatalf("phase C without the requirement: %v", err)
	}
	if _, err := r.svc.Cancel(context.Background(), r.scope(), run.ID); err != nil {
		t.Fatal(err)
	}

	runstest.Settings(t, r.env, project, `{"pipeline":{"requireAcceptedSteps":true}}`)
	if _, err := r.svc.StartPhase(context.Background(), r.qa, project, runs.PhaseRequest{TicketRef: ticket, Phase: common.PhaseC}); !errors.Is(err, runs.ErrStepsNotAccepted) {
		t.Fatalf("no step set at all = %v, want ErrStepsNotAccepted", err)
	}
	runstest.StepSet(t, r.env, project, "run-steps", ticket, 1, "accepted")
	c, err := r.svc.StartPhase(context.Background(), r.qa, project, runs.PhaseRequest{TicketRef: ticket, Phase: common.PhaseC})
	if err != nil {
		t.Fatalf("phase C with accepted steps: %v", err)
	}
	if c.FromStage != common.StageS08 {
		t.Errorf("phase C fromStage = %s, want S08", c.FromStage)
	}
	if _, err := r.svc.StartPhase(context.Background(), r.qa, project, runs.PhaseRequest{TicketRef: ticket, Phase: "Q"}); !errors.Is(err, runs.ErrInvalid) {
		t.Errorf("phase Q = %v, want ErrInvalid", err)
	}
}

func TestRuns_PhaseStagesCoverThePipelineWithoutGaps(t *testing.T) {
	join := func(p common.Phase) string {
		var s []string
		for _, id := range runs.PhaseStages(p) {
			s = append(s, string(id))
		}
		return strings.Join(s, ",")
	}
	if got := join(common.PhaseA); got != "S00,S01,S02" {
		t.Errorf("A = %s", got)
	}
	if got := join(common.PhaseB); got != "S03,S03b,S04,S05,S06,S07" {
		t.Errorf("B = %s", got)
	}
	if got := join(common.PhaseC); got != "S08,S09,S10,S11" {
		t.Errorf("C = %s", got)
	}
	if runs.PhaseStages("Z") != nil {
		t.Error("an unknown phase has stages")
	}
}

func TestRuns_ListFiltersAndPagination(t *testing.T) {
	r := newRig(t)
	base := runstest.Epoch
	seed := []runstest.Run{
		{ID: "r1", Project: project, Ticket: "HOS-1", Pass: 1, Status: "pass", Mode: "fresh", Started: base},
		{ID: "r2", Project: project, Ticket: "HOS-1", Pass: 2, Status: "fail", Mode: "retest", Started: base.Add(time.Hour)},
		{ID: "r3", Project: project, Ticket: "HOS-2", Pass: 1, Status: "pass", Mode: "fresh", Started: base.Add(2 * time.Hour)},
		{ID: "r4", Project: project, Ticket: "HOS-2", Pass: 2, Status: "running", Mode: "test_fix", Started: base.Add(3 * time.Hour)},
		{ID: "r-loom", Project: dbtest.ProjectLoom, Ticket: "LOOM-1", Pass: 1, Status: "pass", Started: base},
	}
	for _, s := range seed {
		s.Insert(t, r.env)
	}
	list := func(f runs.ListFilter) []string {
		t.Helper()
		rows, _, err := r.svc.List(context.Background(), r.scope(), f)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, run := range rows {
			ids = append(ids, run.ID)
		}
		return ids
	}
	eq := func(name string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	from, to := base.Add(time.Hour), base.Add(3*time.Hour)

	eq("all, newest first", list(runs.ListFilter{}), "r4", "r3", "r2", "r1")
	eq("ticketRef", list(runs.ListFilter{TicketRef: "HOS-1"}), "r2", "r1")
	eq("status", list(runs.ListFilter{Status: common.RunStatusPass}), "r3", "r1")
	eq("mode", list(runs.ListFilter{Mode: common.RunModeRetest}), "r2")
	eq("from", list(runs.ListFilter{From: &from}), "r4", "r3", "r2")
	eq("to is exclusive", list(runs.ListFilter{To: &to}), "r3", "r2", "r1")
	eq("from and to", list(runs.ListFilter{From: &from, To: &to}), "r3", "r2")
	eq("no match", list(runs.ListFilter{TicketRef: "HOS-9"}))

	var seen []string
	cursor := ""
	for pages := 0; pages < 5; pages++ {
		rows, next, err := r.svc.List(context.Background(), r.scope(), runs.ListFilter{Limit: 3, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range rows {
			seen = append(seen, run.ID)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	eq("paged by 3", seen, "r4", "r3", "r2", "r1")

	if _, _, err := r.svc.List(context.Background(), r.scope(), runs.ListFilter{Cursor: "%%%"}); !errors.Is(err, runs.ErrBadCursor) {
		t.Errorf("garbage cursor = %v, want ErrBadCursor", err)
	}
	if _, _, err := r.svc.List(context.Background(), runs.Scope{Claims: r.qa}, runs.ListFilter{}); !errors.Is(err, runs.ErrProjectRequired) {
		t.Errorf("list without a project = %v, want ErrProjectRequired", err)
	}
}

func TestRuns_GetFollowsTheCallersGrants(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-1", Project: project, Ticket: ticket, Status: "pass", Overall: "pass",
		Cases: []runstest.Case{{ACID: "AC-1", SkillKey: "gotest-unit", Status: "pass"}}}.Insert(t, r.env)
	ctx := context.Background()
	claims := func(subject string, roles []common.Role, projects ...string) common.Claims {
		return common.Claims{TenantID: dbtest.TenantOne, Subject: subject, Roles: roles, ProjectIDs: projects}
	}

	allowed := map[string]runs.Scope{
		"header project": {Claims: claims("u-qa", []common.Role{common.RoleQa}, project), ProjectID: project},
		"token project":  {Claims: claims("u-qa", []common.Role{common.RoleQa}, project)},
		"tenant admin":   {Claims: claims("u-admin", []common.Role{common.RoleTenantAdmin})},
		"platform admin": {Claims: claims("u-root", []common.Role{common.RolePlatformAdmin})},
	}
	for name, sc := range allowed {
		if _, err := r.svc.Get(ctx, sc, "run-1"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	denied := map[string]runs.Scope{
		"other project in token":  {Claims: claims("u-loom", []common.Role{common.RoleQa}, dbtest.ProjectLoom)},
		"other project in header": {Claims: claims("u-loom", []common.Role{common.RoleQa}, dbtest.ProjectLoom), ProjectID: dbtest.ProjectLoom},
		"no grants":               {Claims: claims("u-nobody", []common.Role{common.RoleQa})},
		"other tenant":            {Claims: common.Claims{TenantID: dbtest.TenantTwo, Subject: "u-t2", Roles: []common.Role{common.RoleTenantAdmin}}},
	}
	for name, sc := range denied {
		if _, err := r.svc.Get(ctx, sc, "run-1"); !errors.Is(err, runs.ErrNotFound) {
			t.Errorf("%s: error = %v, want ErrNotFound", name, err)
		}
	}
	if _, err := r.svc.Get(ctx, r.scope(), "run-none"); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("unknown id = %v, want ErrNotFound", err)
	}

	r.env.Admin(func(tx *gorm.DB) {
		tx.Exec("INSERT INTO qa_project_members (id, project_id, subject, role) VALUES ('m1', ?, 'u-member', 'qa')", project)
	})
	if _, err := r.svc.Get(ctx, runs.Scope{Claims: claims("u-member", []common.Role{common.RoleQa})}, "run-1"); err != nil {
		t.Errorf("project member: %v", err)
	}
}

func TestRuns_GetBuildsTheDetail(t *testing.T) {
	r := newRig(t)
	runstest.Run{
		ID: "run-1", Project: project, Ticket: ticket, Status: "pass", Overall: "pass",
		Stages: []runstest.Stage{{Stage: "S00", Status: "ok"}, {Stage: "S01", Status: "ok"}},
		Cases:  []runstest.Case{{ACID: "AC-3", SkillKey: "gotest-unit", Status: "pass"}, {ACID: "AC-1", SkillKey: "gotest-unit", Status: "fail"}},
	}.Insert(t, r.env)
	runstest.Run{ID: "run-live", Project: project, Ticket: "HOS-2", Status: "running"}.Insert(t, r.env)

	d, err := r.svc.Get(context.Background(), r.scope(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Overall != "pass" || len(d.Stages) != 2 || d.Stages[0].Stage != "S00" || d.Stages[1].Stage != "S01" {
		t.Errorf("detail = %+v", d)
	}
	if len(d.Cases) != 2 || d.Cases[0].ACID != "AC-1" || d.Cases[1].ACID != "AC-3" {
		t.Errorf("cases = %+v, want ordered by acId", d.Cases)
	}
	if d.Verdict == nil || d.Verdict.Cases["pass"] != 1 || d.Verdict.Cases["fail"] != 1 {
		t.Errorf("verdict = %+v, want one pass and one fail", d.Verdict)
	}
	if d.Links.Bundle != "/v1/runs/run-1/bundle" || d.Links.Steps != "/v1/steps?ticketRef=HOS-1" || d.Links.Plan != "/v1/runs/run-1/plan" {
		t.Errorf("links = %+v", d.Links)
	}

	live, err := r.svc.Get(context.Background(), r.scope(), "run-live")
	if err != nil {
		t.Fatal(err)
	}
	if live.Overall != "running" || live.Verdict != nil || live.Cases == nil || live.Stages == nil {
		t.Errorf("live detail = %+v, want overall running, no verdict, empty arrays", live)
	}
}

func TestRuns_OverallOfStatus(t *testing.T) {
	for status, want := range map[common.RunStatus]string{
		common.RunStatusQueued: "running", common.RunStatusRunning: "running", common.RunStatusAwaiting: "running",
		common.RunStatusPass: "pass", common.RunStatusFail: "fail", common.RunStatusFailed: "fail", common.RunStatusRisk: "risk",
		common.RunStatusKickedBack: "kicked_back", common.RunStatusCancelled: "cancelled", "weird": "",
	} {
		if got := runs.OverallOf(status, ""); got != want {
			t.Errorf("OverallOf(%s) = %q, want %q", status, got, want)
		}
	}
	if got := runs.OverallOf(common.RunStatusFail, "risk"); got != "risk" {
		t.Errorf("a verdict wins over the status, got %q", got)
	}
}

func TestRuns_StagesAreRedacted(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-1", Project: project, Ticket: ticket, Status: "pass", Stages: []runstest.Stage{
		{Stage: "S00", Status: "ok", Output: `{"note":"fine"}`},
		{Stage: "S01", Status: "ok", Output: `{"password":"hunter2","excerpt":"Authorization: Bearer abc.def.ghi"}`},
	}}.Insert(t, r.env)

	out, err := r.svc.Stages(context.Background(), r.scope(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Stage != "S00" || out[1].Stage != "S01" {
		t.Fatalf("stages = %+v", out)
	}
	body := string(out[1].Output)
	if strings.Contains(body, "hunter2") || strings.Contains(body, "abc.def.ghi") {
		t.Errorf("stage output leaks a secret: %s", body)
	}
	if !strings.Contains(string(out[0].Output), "fine") {
		t.Errorf("an ordinary output was altered: %s", out[0].Output)
	}
}

func TestRuns_ReplayReturnsTheStageResultsAfterAPosition(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-1", Project: project, Ticket: ticket, Status: "running", Stages: []runstest.Stage{
		{Stage: "S00", Status: "ok"}, {Stage: "S01", Status: "ok"}, {Stage: "S02", Status: "ok"}, {Stage: "S03", Status: "ok"},
	}}.Insert(t, r.env)

	rp, err := r.svc.Replay(context.Background(), r.scope(), "run-1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Total != 4 || len(rp.Events) != 2 || rp.Events[0].ID != 3 || rp.Events[1].ID != 4 {
		t.Fatalf("replay = %+v, want events 3 and 4 of 4", rp)
	}
	if rp.Events[0].Data["stage"] != "S02" || rp.Events[1].Data["stage"] != "S03" || rp.Events[0].Data["runId"] != "run-1" {
		t.Errorf("event data = %v", rp.Events)
	}
	all, _ := r.svc.Replay(context.Background(), r.scope(), "run-1", 0)
	if len(all.Events) != 4 {
		t.Errorf("replay from 0 returned %d events, want 4", len(all.Events))
	}
	none, _ := r.svc.Replay(context.Background(), r.scope(), "run-1", 9)
	if len(none.Events) != 0 || none.Total != 4 {
		t.Errorf("replay past the end = %+v", none)
	}
	if _, err := r.svc.Replay(context.Background(), runs.Scope{Claims: r.qa, ProjectID: project}, "run-x", 0); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("replay of an unknown run = %v", err)
	}
}

func TestRuns_CancelReleasesTheLockAndPublishesFinished(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{})

	got, err := r.svc.Cancel(context.Background(), r.scope(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != common.RunStatusCancelled || got.EndedAt == nil {
		t.Errorf("cancelled run = %+v", got)
	}
	if _, held := r.lock(ticket); held {
		t.Error("the lock survives the cancel")
	}
	if q := r.queue(run.ID); q.State != string(common.WorkStateDone) || q.Reason == nil || *q.Reason != "cancelled" {
		t.Errorf("queue row = %+v, want done/cancelled", q)
	}
	evts := r.bus.EventsOfType(bus.TypeRunFinished)
	if len(evts) != 1 || evts[0].Data["overall"] != "cancelled" || evts[0].Data["runId"] != run.ID || evts[0].Data["ticketRef"] != ticket {
		t.Fatalf("run.finished events = %+v", evts)
	}

	again, err := r.svc.Cancel(context.Background(), r.scope(), run.ID)
	if err != nil || again.Status != common.RunStatusCancelled {
		t.Errorf("second cancel = %+v, %v; want the same cancelled run", again, err)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunFinished)); got != 1 {
		t.Errorf("%d run.finished events after a repeated cancel, want 1", got)
	}
	if next, err := r.start(common.RunRequest{}); err != nil || next.Pass != 2 {
		t.Errorf("start after cancel = %+v, %v; want pass 2", next, err)
	}
}

func TestRuns_CancelRefusesAFinishedRunAndHidesOthers(t *testing.T) {
	r := newRig(t)
	runstest.Run{ID: "run-done", Project: project, Ticket: ticket, Status: "pass"}.Insert(t, r.env)
	if _, err := r.svc.Cancel(context.Background(), r.scope(), "run-done"); !errors.Is(err, runs.ErrNotCancellable) {
		t.Errorf("cancel of a passed run = %v, want ErrNotCancellable", err)
	}
	loom := runs.Scope{Claims: common.Claims{TenantID: dbtest.TenantOne, Subject: "u-loom", Roles: []common.Role{common.RoleQa}, ProjectIDs: []string{dbtest.ProjectLoom}}}
	if _, err := r.svc.Cancel(context.Background(), loom, "run-done"); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("cancel across projects = %v, want ErrNotFound", err)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunFinished)); got != 0 {
		t.Errorf("%d run.finished events from refused cancels", got)
	}
}

func TestRuns_ResumeContinuesAnAwaitingRun(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{})
	r.setStatus(run.ID, "awaiting")
	r.env.Admin(func(tx *gorm.DB) {
		tx.Exec(`INSERT INTO qa_stage_results (id, run_id, stage, status, output, started_at) VALUES ('sr-park', ?, 'S06', 'awaiting', '{}'::jsonb, ?)`, run.ID, runstest.Epoch)
	})
	r.clock.Advance(time.Hour)

	got, err := r.svc.Resume(context.Background(), r.scope(), run.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != common.RunStatusRunning || got.FromStage != common.StageS06 {
		t.Errorf("resumed run = %+v, want running from the parked stage S06", got)
	}
	evts := r.bus.EventsOfType(bus.TypeRunResumed)
	if len(evts) != 1 || evts[0].Data["fromStage"] != "S06" || evts[0].Data["actor"] != "u-qa" || evts[0].Data["projectId"] != project {
		t.Fatalf("run.resumed events = %+v", evts)
	}
	if q := r.queue(run.ID); q.State != string(common.WorkStateRunning) {
		t.Errorf("queue state = %s, want running", q.State)
	}
	if lock, _ := r.lock(ticket); !lock.ExpiresAt.Equal(r.clock.Now().Add(runs.DefaultLockTTL)) {
		t.Errorf("resume did not renew the lock: expires %v", lock.ExpiresAt)
	}

	again, err := r.svc.Resume(context.Background(), r.scope(), run.ID, common.StageS06)
	if err != nil || again.Status != common.RunStatusRunning {
		t.Errorf("repeat resume from the same stage = %+v, %v; want the running run", again, err)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunResumed)); got != 1 {
		t.Errorf("%d run.resumed events after a repeat, want 1", got)
	}
	if _, err := r.svc.Resume(context.Background(), r.scope(), run.ID, common.StageS09); !errors.Is(err, runs.ErrNotAwaiting) {
		t.Errorf("resume of a running run from another stage = %v, want ErrNotAwaiting", err)
	}
}

func TestRuns_ResumeFromAChosenStageAndDefaults(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{FromStage: common.StageS04})
	r.setStatus(run.ID, "awaiting")

	got, err := r.svc.Resume(context.Background(), r.scope(), run.ID, common.StageS07)
	if err != nil || got.FromStage != common.StageS07 {
		t.Fatalf("resume from S07 = %+v, %v", got, err)
	}
	r.setStatus(run.ID, "awaiting")
	got, err = r.svc.Resume(context.Background(), r.scope(), run.ID, "")
	if err != nil || got.FromStage != common.StageS07 {
		t.Errorf("resume without a stage and without a parked one = %+v, %v; want the run's own fromStage", got, err)
	}
	if _, err := r.svc.Resume(context.Background(), r.scope(), run.ID, "S99"); !errors.Is(err, runs.ErrInvalid) {
		t.Errorf("resume from S99 = %v, want ErrInvalid", err)
	}
	if _, err := r.svc.Resume(context.Background(), r.scope(), "run-none", ""); !errors.Is(err, runs.ErrNotFound) {
		t.Errorf("resume of an unknown run = %v, want ErrNotFound", err)
	}
}

func TestRuns_ResumeRefusesARunThatIsNotAwaiting(t *testing.T) {
	r := newRig(t)
	run := r.mustStart(common.RunRequest{})
	if _, err := r.svc.Resume(context.Background(), r.scope(), run.ID, ""); !errors.Is(err, runs.ErrNotAwaiting) {
		t.Errorf("resume of a queued run = %v, want ErrNotAwaiting", err)
	}
	if got := len(r.bus.EventsOfType(bus.TypeRunResumed)); got != 0 {
		t.Errorf("%d run.resumed events from a refused resume", got)
	}
}

func TestRuns_NewNeedsDBAndBus(t *testing.T) {
	if _, err := runs.New(runs.Config{}); err == nil {
		t.Error("New without a DB and a bus succeeded")
	}
}

func TestRuns_CancelCommittedSurvivesAFailedFinishedPublish(t *testing.T) {
	var fb *bus.FakeBus
	r := newRig(t, func(c *runs.Config) {
		fb = c.Bus.(*bus.FakeBus)
		c.Bus = failingTypeBus{FakeBus: fb, typ: bus.TypeRunFinished}
	})
	run := r.mustStart(common.RunRequest{})

	got, err := r.svc.Cancel(context.Background(), r.scope(), run.ID)
	if err != nil {
		t.Fatalf("cancel = %v, want the cancelled run: the cancel is already committed", err)
	}
	if got.ID != run.ID || got.Status != common.RunStatusCancelled || got.EndedAt == nil {
		t.Errorf("cancelled run = %+v", got)
	}
	if st := r.row(run.ID).Status; st != string(common.RunStatusCancelled) {
		t.Errorf("stored status = %s, want cancelled", st)
	}
	if _, held := r.lock(ticket); held {
		t.Error("the lock survives the cancel")
	}
}

func TestRuns_ResumeCommittedSurvivesAFailedResumedPublish(t *testing.T) {
	var fb *bus.FakeBus
	r := newRig(t, func(c *runs.Config) {
		fb = c.Bus.(*bus.FakeBus)
		c.Bus = failingTypeBus{FakeBus: fb, typ: bus.TypeRunResumed}
	})
	run := r.mustStart(common.RunRequest{})
	r.setStatus(run.ID, "awaiting")

	got, err := r.svc.Resume(context.Background(), r.scope(), run.ID, common.StageS07)
	if err != nil {
		t.Fatalf("resume = %v, want the running run: the resume is already committed", err)
	}
	if got.ID != run.ID || got.Status != common.RunStatusRunning || got.FromStage != common.StageS07 {
		t.Errorf("resumed run = %+v", got)
	}
	if st := r.row(run.ID).Status; st != string(common.RunStatusRunning) {
		t.Errorf("stored status = %s, want running", st)
	}
	if q := r.queue(run.ID); q.State != string(common.WorkStateRunning) || q.Stage == nil || *q.Stage != "S07" {
		t.Errorf("queue row = %+v, want running at S07 so a worker still observes the resume", q)
	}
}
