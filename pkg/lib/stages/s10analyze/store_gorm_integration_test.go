//go:build integration

package s10analyze_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s10analyze"
)

func TestGormStore_persistsVerdictAndCaseStatuses(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	store := s10analyze.NewGormStore(env.DB)
	err := env.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		for _, sql := range []string{
			`INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger) VALUES ('w020-run', 'p-hos', 'FQA-1', 1, 'fresh', 'running', 'manual')`,
			`INSERT INTO qa_run_cases (id, run_id, ac_id) VALUES ('w020-c1', 'w020-run', 'AC-1'), ('w020-c2', 'w020-run', 'AC-2')`,
		} {
			if err := tx.Exec(sql).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	v := common.Verdict{
		RunID: "w020-run", ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-1", Pass: 1, Overall: common.OverallRisk,
		PerAC: []common.AcResult{{ACID: "AC-1", Status: common.AcStatusPass}, {ACID: "AC-2", Status: common.AcStatusRisk}},
	}
	for _, overall := range []common.Overall{common.OverallRisk, common.OverallFail} {
		v.Overall = overall
		if err := store.SaveVerdict(ctx, dbtest.ProjectHOS, v); err != nil {
			t.Fatalf("SaveVerdict %s: %v", overall, err)
		}
	}
	if err := store.SetCaseStatuses(ctx, dbtest.ProjectHOS, "w020-run", v.PerAC); err != nil {
		t.Fatal(err)
	}

	var gotOverall, gotPayload string
	var statuses []string
	err = env.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		row := tx.Raw(`SELECT overall, payload::text FROM qa_verdicts WHERE run_id = 'w020-run'`).Row()
		if err := row.Scan(&gotOverall, &gotPayload); err != nil {
			return err
		}
		return tx.Raw(`SELECT status FROM qa_run_cases WHERE run_id = 'w020-run' ORDER BY ac_id`).Scan(&statuses).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	var back common.Verdict
	if err := json.Unmarshal([]byte(gotPayload), &back); err != nil {
		t.Fatal(err)
	}
	if gotOverall != "fail" || back.Overall != common.OverallFail || len(statuses) != 2 || statuses[0] != "pass" || statuses[1] != "risk" {
		t.Fatalf("overall %q payload overall %q statuses %v, want the second save to replace the first", gotOverall, back.Overall, statuses)
	}
}

func TestGormStore_refusesAnotherProjectsRun(t *testing.T) {
	env := dbtest.New(t)
	store := s10analyze.NewGormStore(env.DB)
	err := store.SaveVerdict(context.Background(), dbtest.ProjectHOS, common.Verdict{RunID: "no-such-run", Overall: common.OverallPass})
	if !errors.Is(err, s10analyze.ErrRunNotFound) {
		t.Fatalf("err = %v, want ErrRunNotFound", err)
	}
}
