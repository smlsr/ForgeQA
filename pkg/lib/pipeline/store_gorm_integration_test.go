//go:build integration

package pipeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL.
func TestPipelineIntegration_AC1_StubRunPersistsThirteenRowsInPostgres(t *testing.T) {
	env := dbtest.New(t)
	const runID = "r-it-1"
	env.Admin(func(tx *gorm.DB) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(tx.Create(&models.Run{ID: runID, ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-IT", Pass: 1, Mode: "fresh", Status: "queued", Trigger: "manual"}).Error)
		must(tx.Create(&models.Lock{ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-IT", Holder: runID}).Error)
	})
	store := pipeline.NewGormStore(env.DB)
	fb := bus.NewFakeBus("qa-worker")
	runner, err := pipeline.NewRunner(pipeline.Options{
		Store: store, Queue: workqueue.New(workqueue.NewGormStore(env.DB), nil), Events: fb,
		Registry: pipeline.NewStubRegistry(), Logger: zerolog.Nop(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := runner.Handle(ctx, pipeline.RunStarted{RunID: runID, ProjectID: dbtest.ProjectHOS}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	rows, err := store.StageResults(ctx, dbtest.ProjectHOS, runID)
	if err != nil {
		t.Fatal(err)
	}
	var got []common.StageID
	for _, r := range rows {
		got = append(got, r.Stage)
	}
	if !slices.Equal(got, allStages) {
		t.Fatalf("rows = %v, want %v", got, allStages)
	}
	run, err := store.LoadRun(ctx, dbtest.ProjectHOS, runID)
	if err != nil || run.Status != common.RunStatusRisk || run.EndedAt == nil {
		t.Fatalf("run = %+v, %v; want status risk with an end time", run, err)
	}
	item, err := workqueue.NewGormStore(env.DB).Get(ctx, dbtest.ProjectHOS, runID)
	if err != nil || item.State != common.WorkStateDone {
		t.Fatalf("work item = %+v, %v; want done", item, err)
	}
	var locks int64
	env.Admin(func(tx *gorm.DB) { tx.Model(&models.Lock{}).Where("ticket_ref = ?", "FQA-IT").Count(&locks) })
	if locks != 0 {
		t.Errorf("%d locks left after the run", locks)
	}
	if n := len(fb.EventsOfType(bus.TypeRunFinished)); n != 1 {
		t.Errorf("run.finished = %d, want 1", n)
	}
	if _, err := store.LoadRun(ctx, dbtest.ProjectLoom, runID); !errors.Is(err, pipeline.ErrRunNotFound) {
		t.Errorf("another project reads the run: %v", err)
	}
}

func TestPipelineIntegration_AC6_FailedRowsAreStoredWithTheirReasonAndReplaceOnRewrite(t *testing.T) {
	env := dbtest.New(t)
	const runID = "r-it-2"
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Create(&models.Run{ID: runID, ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-IT2", Pass: 1, Mode: "fresh", Status: "queued", Trigger: "manual"}).Error; err != nil {
			t.Fatal(err)
		}
	})
	store := pipeline.NewGormStore(env.DB)
	ctx := context.Background()
	fail := common.StageResult{RunID: runID, Stage: "S04", Status: common.StageStatusFail, Output: json.RawMessage(`{"reason":"schema_invalid"}`), CostUsdMicros: 3, StartedAt: ptr(common.Now())}
	if err := store.SaveStageResult(ctx, dbtest.ProjectHOS, fail); err != nil {
		t.Fatalf("save fail row: %v", err)
	}
	ok := fail
	ok.Status, ok.Output = common.StageStatusOk, json.RawMessage(`{"task":{"kind":"task","score":1},"testing":{"kind":"testing","score":1},"blastRadius":{"kind":"blastRadius","score":1}}`)
	if err := store.SaveStageResult(ctx, dbtest.ProjectHOS, ok); err != nil {
		t.Fatalf("rewrite as ok: %v", err)
	}
	rows, _ := store.StageResults(ctx, dbtest.ProjectHOS, runID)
	if len(rows) != 1 || rows[0].Status != common.StageStatusOk {
		t.Fatalf("rows = %+v, want one ok row", rows)
	}
	bad := ok
	bad.Output = json.RawMessage(`{"task":1}`)
	if err := store.SaveStageResult(ctx, dbtest.ProjectHOS, bad); err == nil {
		t.Error("the model hook accepted an ok row that breaks its schema")
	}
	if err := store.SaveStageResult(ctx, dbtest.ProjectLoom, ok); !errors.Is(err, pipeline.ErrRunNotFound) {
		t.Errorf("save through another project = %v, want ErrRunNotFound", err)
	}
}

func ptr[T any](v T) *T { return &v }
