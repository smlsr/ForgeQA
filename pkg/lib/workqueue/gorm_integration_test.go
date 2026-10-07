//go:build integration

package workqueue_test

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

// Needs the compose Postgres with db/migrations applied (make schema);
// DATABASE_URL overrides the default URL.
func TestWorkqueueIntegration_AC1_GormStoreFollowsTheStateMachine(t *testing.T) {
	env := dbtest.New(t)
	env.Admin(func(tx *gorm.DB) {
		run := models.Run{ID: "r-wq", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-1", Pass: 1, Mode: "fresh", Status: "queued", Trigger: "manual"}
		if err := tx.Create(&run).Error; err != nil {
			t.Fatal(err)
		}
	})
	q := workqueue.New(workqueue.NewGormStore(env.DB), nil)

	if _, err := q.Get(ctx, dbtest.ProjectHOS, "r-wq"); !errors.Is(err, workqueue.ErrNotFound) {
		t.Fatalf("Get before Ensure = %v, want ErrNotFound", err)
	}
	it, err := q.Ensure(ctx, dbtest.ProjectHOS, "r-wq", "FQA-1", "A")
	if err != nil || it.State != common.WorkStateQueued {
		t.Fatalf("Ensure = %+v, %v", it, err)
	}
	for _, to := range []workqueue.State{common.WorkStateRunning, common.WorkStateAwaitingClarification, common.WorkStateRunning} {
		if _, err := q.Transition(ctx, dbtest.ProjectHOS, "r-wq", to, workqueue.WithStage(common.StageS06), workqueue.WithReason("why")); err != nil {
			t.Fatalf("-> %s: %v", to, err)
		}
	}
	got, err := q.Get(ctx, dbtest.ProjectHOS, "r-wq")
	if err != nil || got.State != common.WorkStateRunning || got.Stage != "S06" || got.Phase != "A" || got.TicketRef != "FQA-1" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := q.Transition(ctx, dbtest.ProjectHOS, "r-wq", common.WorkStateQueued); !errors.Is(err, workqueue.ErrIllegalTransition) {
		t.Errorf("running -> queued = %v", err)
	}
	if _, err := q.Transition(ctx, dbtest.ProjectHOS, "r-wq", common.WorkStateKickedBack, workqueue.WithReason("fail")); err != nil {
		t.Fatal(err)
	}
	got, _ = q.Get(ctx, dbtest.ProjectHOS, "r-wq")
	if got.State != common.WorkStateKickedBack || got.Reason != "fail" {
		t.Errorf("final item = %+v", got)
	}
	if _, err := q.Get(ctx, dbtest.ProjectLoom, "r-wq"); !errors.Is(err, workqueue.ErrNotFound) {
		t.Errorf("another project can see the item: %v", err)
	}
}
