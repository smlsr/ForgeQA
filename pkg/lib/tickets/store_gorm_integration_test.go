//go:build integration

package tickets_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL.
func TestTicketsIntegration_AC6_GormStoreOverPostgres(t *testing.T) {
	env := dbtest.New(t)
	store := tickets.NewGormStore(env.DB)
	ctx := context.Background()
	raw, err := os.ReadFile("testdata/pasted-ticket.md")
	if err != nil {
		t.Fatal(err)
	}
	tk, _, err := tickets.Parse(common.TicketSourcePasted, raw)
	if err != nil {
		t.Fatal(err)
	}

	a, err := store.Create(ctx, dbtest.ProjectHOS, tickets.Record{Source: common.TicketSourcePasted, RawText: string(raw), Payload: tk, GateStatus: tickets.GateFail})
	if err != nil || a.Ref != "LOCAL-1" || a.GateStatus != tickets.GateFail || a.RawText == "" || a.UpdatedAt.IsZero() {
		t.Fatalf("create: %+v %v", a, err)
	}
	b, err := store.Create(ctx, dbtest.ProjectHOS, tickets.Record{Source: common.TicketSourcePasted, Payload: tk})
	if err != nil || b.Ref != "LOCAL-2" {
		t.Fatalf("second create: %+v %v", b, err)
	}
	if loom, err := store.Create(ctx, dbtest.ProjectLoom, tickets.Record{Source: common.TicketSourceApi, Payload: tk}); err != nil || loom.Ref != "LOCAL-1" {
		t.Errorf("LOCAL-n is counted per project: %+v %v", loom, err)
	}
	keyed, err := store.Create(ctx, dbtest.ProjectHOS, tickets.Record{Source: common.TicketSourceJira, JiraKey: "HOS-42", Payload: tk})
	if err != nil || keyed.Ref != "HOS-42" || keyed.JiraKey != "HOS-42" {
		t.Fatalf("keyed create: %+v %v", keyed, err)
	}
	if _, err := store.Create(ctx, dbtest.ProjectHOS, tickets.Record{JiraKey: "HOS-42", Payload: tk}); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("duplicate key: %v", err)
	}

	got, err := store.Get(ctx, dbtest.ProjectHOS, "LOCAL-1")
	if err != nil || got.Payload.Summary != tk.Summary || len(got.Payload.AcceptanceCriteria) != 3 || !got.UpdatedAt.Equal(a.UpdatedAt) {
		t.Fatalf("get: %+v %v", got, err)
	}
	if _, err := store.Get(ctx, dbtest.ProjectLoom, "LOCAL-2"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a project must not read another project's ticket: %v", err)
	}

	stale := a.UpdatedAt.Add(-time.Second)
	if _, err := store.Update(ctx, dbtest.ProjectHOS, "LOCAL-1", &stale, func(*tickets.Record) error { return nil }); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("stale if-match: %v", err)
	}
	up, err := store.Update(ctx, dbtest.ProjectHOS, "LOCAL-1", &a.UpdatedAt, func(r *tickets.Record) error {
		r.GateStatus = tickets.GatePass
		r.Payload.Notes = "edited"
		return nil
	})
	if err != nil || up.GateStatus != tickets.GatePass || up.Payload.Notes != "edited" || !up.UpdatedAt.After(a.UpdatedAt) {
		t.Fatalf("update: %+v %v", up, err)
	}
	if _, err := store.Update(ctx, dbtest.ProjectHOS, "LOCAL-9", nil, func(*tickets.Record) error { return nil }); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("update unknown: %v", err)
	}
	boom := errors.New("boom")
	if _, err := store.Update(ctx, dbtest.ProjectHOS, "LOCAL-1", nil, func(*tickets.Record) error { return boom }); !errors.Is(err, boom) {
		t.Errorf("a mutate error comes back as is: %v", err)
	}
	if _, err := store.Update(ctx, dbtest.ProjectHOS, "LOCAL-2", nil, func(r *tickets.Record) error { r.JiraKey = "HOS-42"; return nil }); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("linking to a key in use: %v", err)
	}
	linked, err := store.Update(ctx, dbtest.ProjectHOS, "LOCAL-2", nil, func(r *tickets.Record) error { r.JiraKey = "HOS-43"; return nil })
	if err != nil || linked.Ref != "LOCAL-2" || linked.JiraKey != "HOS-43" {
		t.Fatalf("link: %+v %v", linked, err)
	}
	if byKey, err := store.Get(ctx, dbtest.ProjectHOS, "HOS-43"); err != nil || byKey.Ref != "LOCAL-2" {
		t.Errorf("get by the linked key: %+v %v", byKey, err)
	}

	page, next, err := store.List(ctx, dbtest.ProjectHOS, tickets.ListFilter{Limit: 2})
	if err != nil || len(page) != 2 || next == "" {
		t.Fatalf("list page 1: %d %q %v", len(page), next, err)
	}
	rest, next2, err := store.List(ctx, dbtest.ProjectHOS, tickets.ListFilter{Limit: 2, Cursor: next})
	if err != nil || len(rest) != 1 || next2 != "" {
		t.Fatalf("list page 2: %d %q %v", len(rest), next2, err)
	}
	if jira, _, _ := store.List(ctx, dbtest.ProjectHOS, tickets.ListFilter{Source: common.TicketSourceJira}); len(jira) != 1 {
		t.Errorf("source filter: %d", len(jira))
	}
	if pass, _, _ := store.List(ctx, dbtest.ProjectHOS, tickets.ListFilter{GateStatus: tickets.GatePass}); len(pass) != 1 {
		t.Errorf("gate filter: %d", len(pass))
	}

	s1, _ := json.Marshal(common.CompletenessReport{Passed: true, Score: 1})
	steps, _ := json.Marshal(common.TestStepSet{Revision: 1, Status: common.StepSetStatusInReview, Source: common.StepSourceAi,
		Steps: []common.Step{{ID: "st-1", ACID: "AC-1", Order: 1, Action: "a", Expected: "b", Kind: common.StepKindManual}}})
	env.Admin(func(tx *gorm.DB) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(tx.Create(&models.Run{ID: "r-tk-1", ProjectID: dbtest.ProjectHOS, TicketRef: "HOS-43", Pass: 1, Mode: "fresh", Status: "passed", Trigger: "manual"}).Error)
		must(tx.Create(&models.StageResult{ID: "sr-tk-1", RunID: "r-tk-1", Stage: "S01", Status: "passed", Output: datatypes.JSON(s1)}).Error)
		must(tx.Create(&models.TestStepSet{ID: "ss-tk-1", ProjectID: dbtest.ProjectHOS, RunID: "r-tk-1", TicketRef: "LOCAL-2", Revision: 1, Status: "in_review", Source: "ai", Body: datatypes.JSON(steps)}).Error)
	})
	runs, err := store.Runs(ctx, dbtest.ProjectHOS, linked)
	if err != nil || len(runs) != 1 || runs[0].ID != "r-tk-1" {
		t.Errorf("runs of a linked ticket are found by its Jira key: %+v %v", runs, err)
	}
	if runs, _ := store.Runs(ctx, dbtest.ProjectHOS, got); len(runs) != 0 {
		t.Errorf("runs of another ticket: %+v", runs)
	}
	st, err := store.LatestStage(ctx, dbtest.ProjectHOS, linked, common.StageS01)
	if err != nil || st == nil || st.RunID != "r-tk-1" {
		t.Errorf("stage: %+v %v", st, err)
	}
	if st, _ := store.LatestStage(ctx, dbtest.ProjectHOS, linked, common.StageS02); st != nil {
		t.Errorf("S02 has no output: %+v", st)
	}
	rev, err := store.LatestSteps(ctx, dbtest.ProjectHOS, linked)
	if err != nil || rev == nil || rev.Revision != 1 || rev.Status != "in_review" {
		t.Errorf("steps: %+v %v", rev, err)
	}
	if rev, _ := store.LatestSteps(ctx, dbtest.ProjectHOS, got); rev != nil {
		t.Errorf("steps of another ticket: %+v", rev)
	}
}
