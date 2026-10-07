// Package runstest arranges the rows the runs tests need that no API call
// creates: local tickets, finished or running runs with stage results, cases and
// a verdict, and test step sets. Rows are written as the table owner through
// dbtest's Admin, so row level security does not get in the way of arranging.
package runstest

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
)

// Epoch is the default start time of a seeded run.
var Epoch = time.Date(2026, time.October, 7, 9, 0, 0, 0, time.UTC)

// Stage is a seeded qa_stage_results row.
type Stage struct {
	Stage  string
	Status string
	Output string
}

// Case is a seeded qa_run_cases row.
type Case struct {
	ACID     string
	SkillKey string
	Status   string
}

// Run is a seeded run with its children.
type Run struct {
	ID      string
	Project string
	Ticket  string
	Pass    int
	Status  string
	Mode    string
	Started time.Time
	// Overall, when set, adds a qa_verdicts row.
	Overall string
	Stages  []Stage
	Cases   []Case
}

// Ticket inserts a local ticket of project with the given reference.
func Ticket(t testing.TB, env *dbtest.Env, project, ref string) {
	t.Helper()
	env.Admin(func(tx *gorm.DB) {
		exec(t, tx, `INSERT INTO qa_tickets_local (id, project_id, temp_or_key, payload) VALUES (?, ?, ?, '{}'::jsonb)`,
			"tk-"+project+"-"+ref, project, ref)
	})
}

// Insert writes the run and its children.
func (r Run) Insert(t testing.TB, env *dbtest.Env) {
	t.Helper()
	if r.Mode == "" {
		r.Mode = "fresh"
	}
	if r.Pass == 0 {
		r.Pass = 1
	}
	if r.Started.IsZero() {
		r.Started = Epoch
	}
	env.Admin(func(tx *gorm.DB) {
		exec(t, tx, `INSERT INTO qa_runs (id, project_id, ticket_ref, pass, mode, status, trigger, started_at, caller)
			VALUES (?, ?, ?, ?, ?, ?, 'manual', ?, 'server')`, r.ID, r.Project, r.Ticket, r.Pass, r.Mode, r.Status, r.Started)
		for i, s := range r.Stages {
			out := s.Output
			if out == "" {
				out = "{}"
			}
			exec(t, tx, `INSERT INTO qa_stage_results (id, run_id, stage, status, output, started_at) VALUES (?, ?, ?, ?, ?::jsonb, ?)`,
				r.ID+"-sr-"+s.Stage, r.ID, s.Stage, s.Status, out, r.Started.Add(time.Duration(i+1)*time.Minute))
		}
		for _, c := range r.Cases {
			exec(t, tx, `INSERT INTO qa_run_cases (id, run_id, ac_id, skill_key, status) VALUES (?, ?, ?, ?, ?)`,
				r.ID+"-rc-"+c.ACID, r.ID, c.ACID, c.SkillKey, c.Status)
		}
		if r.Overall != "" {
			exec(t, tx, `INSERT INTO qa_verdicts (id, run_id, overall, payload) VALUES (?, ?, ?, '{}'::jsonb)`,
				"vd-"+r.ID, r.ID, r.Overall)
		}
	})
}

// StepSet inserts a test step set revision of a ticket. The run it hangs from
// must exist.
func StepSet(t testing.TB, env *dbtest.Env, project, runID, ticket string, revision int, status string) {
	t.Helper()
	env.Admin(func(tx *gorm.DB) {
		exec(t, tx, `INSERT INTO qa_test_step_sets (id, project_id, run_id, ticket_ref, revision, status, source, body)
			VALUES (?, ?, ?, ?, ?, ?, 'ai', '{}'::jsonb)`, "ss-"+ticket+"-"+status, project, runID, ticket, revision, status)
	})
}

func exec(t testing.TB, tx *gorm.DB, sql string, args ...any) {
	t.Helper()
	if err := tx.Exec(sql, args...).Error; err != nil {
		t.Fatalf("runstest: %v", err)
	}
}

// Settings replaces the settings document of a project (qa.yaml as JSON).
func Settings(t testing.TB, env *dbtest.Env, project, doc string) {
	t.Helper()
	env.Admin(func(tx *gorm.DB) {
		exec(t, tx, `UPDATE qa_projects SET settings = ?::jsonb WHERE id = ?`, doc, project)
	})
}

// Archive marks a project archived.
func Archive(t testing.TB, env *dbtest.Env, project string) {
	t.Helper()
	env.Admin(func(tx *gorm.DB) {
		exec(t, tx, `UPDATE qa_projects SET archived = true WHERE id = ?`, project)
	})
}
