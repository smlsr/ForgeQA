//go:build integration

package observe_test

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/observe"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// TestObserve_AC1_processStdoutAndQaObservationsRow runs a real process whose
// stdout is captured, verifies the log assertion on the wall clock and checks the
// qa_observations row in Postgres.
func TestObserve_AC1_processStdoutAndQaObservationsRow(t *testing.T) {
	env := dbtest.New(t)
	run := models.Run{ID: "01OBSERVEINTEGRATION0000000", ProjectID: dbtest.ProjectHOS, TicketRef: "LOG-1", Pass: 1, Mode: "full", Status: "running", Trigger: "manual"}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Create(&run).Error; err != nil {
			t.Fatalf("seed run: %v", err)
		}
	})
	ctx := observe.WithRun(context.Background(), common.Run{ID: run.ID, ProjectID: run.ProjectID, TicketRef: run.TicketRef, Pass: run.Pass})
	ev := fakes.NewEvidence()
	capture := observe.NewCapture(clock.Real{})
	v, err := observe.New(observe.Options{
		Adapters: []observe.ObservationAdapter{observe.NewStdout(capture)},
		Evidence: ev,
		Store:    observe.DBStore{DB: env.DB},
		Marker:   "req-int-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	v.Mark("before")
	time.Sleep(5 * time.Millisecond)
	cmd := exec.Command("sh", "-c", `echo "logs.retention.trimmed tenant_id=t-default removed=1 req_id=$`+observe.RunEnv+`"`)
	cmd.Env = append(cmd.Environ(), observe.RunEnv+"=req-int-1")
	cmd.Stdout = capture
	if err := cmd.Run(); err != nil {
		t.Fatalf("fixture process: %v", err)
	}
	capture.Flush()
	v.Mark("after")

	obs, err := v.Verify(ctx, []observe.Assertion{{
		Kind: observe.KindLog, Source: observe.SourceStdout, Query: "logs.retention.trimmed",
		Window: observe.Window{FromMark: "before", ToMark: "after"},
		Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"removed": {Equals: "1"}}}, ACID: "AC-1",
	}})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	o := obs[0]
	if !o.Matched {
		t.Fatalf("not matched: %s %s", o.Hint, o.Detail)
	}
	rc, err := ev.Open(ctx, o.Excerpt)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	_, _ = body.ReadFrom(rc)
	rc.Close()
	if !bytes.Contains(body.Bytes(), []byte("logs.retention.trimmed tenant_id=t-default removed=1 req_id=req-int-1")) {
		t.Fatalf("excerpt = %q", body.String())
	}

	var rows []models.Observation
	if err := env.WithSystem(ctx, run.ProjectID, func(tx *gorm.DB) error { return tx.Where("run_id = ?", run.ID).Find(&rows).Error }); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("qa_observations has %d rows for the run, want 1", len(rows))
	}
	r := rows[0]
	if r.ID != o.ID || !r.Matched || r.Kind != "log" || r.Source != "stdout" || r.ExcerptKey == nil || *r.ExcerptKey != o.ExcerptKey || r.Query == nil || *r.Query != "logs.retention.trimmed" {
		t.Fatalf("row = %+v, observation = %+v", r, o)
	}
}

func TestObserve_DBStoreNeedsAProject(t *testing.T) {
	if err := (observe.DBStore{}).Save(context.Background(), common.Observation{ID: "x"}); err == nil {
		t.Fatalf("a run without a project must not reach the database")
	}
}
