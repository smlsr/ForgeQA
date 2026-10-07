package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// mergeLookback is how long before a window a ticket's last pass may lie and
// still be asked about its merge. A pull request merged later than this after
// its last pass is not in the changelog.
const mergeLookback = 56 * 24 * time.Hour

// MergeLookup tells when a pull request merged. The tracker or source-control
// port behind it is wired by the API ticket; the database holds no merge time.
type MergeLookup interface {
	// MergedAt returns the merge time of the ticket's pull request, or ok=false
	// when it has not merged.
	MergedAt(ctx context.Context, ticketRef, prRef string) (at time.Time, ok bool, err error)
}

// Postgres implements Source, Store and RowSource over pkg/lib/db. Every call
// runs through WithSystem, so row level security limits it to the project.
type Postgres struct {
	db     *db.DB
	merges MergeLookup
}

var (
	_ Source    = (*Postgres)(nil)
	_ Store     = (*Postgres)(nil)
	_ RowSource = (*Postgres)(nil)
)

// NewPostgres builds the Postgres implementation. merges may be nil; the
// changelog is then always empty.
func NewPostgres(d *db.DB, merges MergeLookup) *Postgres { return &Postgres{db: d, merges: merges} }

// LedgerRows implements Source.
func (p *Postgres) LedgerRows(ctx context.Context, projectID string, from, to time.Time) ([]LedgerRow, error) {
	var rows []models.WorkLedger
	err := p.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND created_at >= ? AND created_at < ?", projectID, from, to).Order("id").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return ledgerRows(rows), nil
}

func ledgerRows(in []models.WorkLedger) []LedgerRow {
	out := make([]LedgerRow, 0, len(in))
	for _, r := range in {
		out = append(out, LedgerRow{
			RunID: deref(r.RunID), Kind: r.Kind, Stage: deref(r.Stage), Model: deref(r.Model),
			SkillKey: deref(r.SkillKey), TicketRef: deref(r.TicketRef), PRRef: deref(r.PRRef),
			TokensIn: int64(derefInt(r.TokensIn)), TokensOut: int64(derefInt(r.TokensOut)),
			CostUSDMicros: derefInt64(r.CostUSDMicros), WallMs: int64(derefInt(r.WallMs)), CreatedAt: r.CreatedAt,
		})
	}
	return out
}

type runJoin struct {
	ID             string
	TicketRef      string
	Status         string
	StartedAt      time.Time
	EndedAt        *time.Time
	Ref            []byte
	VerdictOverall *string
	VerdictPayload []byte
}

const runJoinSQL = "SELECT r.id, r.ticket_ref, r.status, r.started_at, r.ended_at, r.ref, v.overall AS verdict_overall, v.payload AS verdict_payload " +
	"FROM qa_runs r LEFT JOIN qa_verdicts v ON v.run_id = r.id " +
	"WHERE r.project_id = ? AND r.started_at >= ? AND r.started_at < ? ORDER BY r.started_at, r.id"

func (j runJoin) overall() common.Overall {
	if j.VerdictOverall != nil {
		return common.Overall(*j.VerdictOverall)
	}
	if o := common.Overall(j.Status); o.Valid() {
		return o
	}
	return common.OverallRunning
}

// verdictFacts is the part of a verdict payload the monthly report reads.
type verdictFacts struct {
	Integrity []struct {
		Passed bool `json:"passed"`
	} `json:"integrity"`
	Deltas *struct {
		CoverageDeltaPct *float64 `json:"coverageDeltaPct"`
	} `json:"deltas"`
}

// MonthlyInputs implements Source.
func (p *Postgres) MonthlyInputs(ctx context.Context, projectID string, from, to time.Time) (MonthlyInputs, error) {
	var in MonthlyInputs
	err := p.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var joins []runJoin
		if err := tx.Raw(runJoinSQL, projectID, from, to).Scan(&joins).Error; err != nil {
			return err
		}
		refs := make([]string, 0, len(joins))
		for _, j := range joins {
			refs = append(refs, j.TicketRef)
		}
		areas, err := ticketInfo(tx, projectID, refs)
		if err != nil {
			return err
		}
		seen := map[string]int{}
		overall := map[string]common.Overall{}
		for _, j := range joins {
			rec := RunRecord{ID: j.ID, TicketRef: j.TicketRef, Overall: j.overall(), StartedAt: j.StartedAt, EndedAt: j.EndedAt, Areas: areas[j.TicketRef].areas}
			var f verdictFacts
			if len(j.VerdictPayload) > 0 && json.Unmarshal(j.VerdictPayload, &f) == nil {
				for _, c := range f.Integrity {
					if !c.Passed {
						rec.IntegrityFailures++
					}
				}
				if f.Deltas != nil {
					rec.CoverageDeltaPct = f.Deltas.CoverageDeltaPct
				}
			}
			if i, dup := seen[j.ID]; dup {
				in.Runs[i] = rec
			} else {
				seen[j.ID] = len(in.Runs)
				in.Runs = append(in.Runs, rec)
			}
			overall[j.ID] = rec.Overall
		}

		var ledger []models.WorkLedger
		if err := tx.Where("project_id = ? AND created_at >= ? AND created_at < ?", projectID, from, to).Order("id").Find(&ledger).Error; err != nil {
			return err
		}
		in.Ledger = ledgerRows(ledger)

		var inv []models.InventoryFile
		if err := tx.Where("project_id = ? AND flake_score > 0", projectID).Order("flake_score DESC, path").Limit(topN * 5).Find(&inv).Error; err != nil {
			return err
		}
		for _, f := range inv {
			in.Flaky = append(in.Flaky, FlakyTest{Path: f.Path, Score: float64(*f.FlakeScore)})
		}

		if in.Queue, err = queueRecords(tx, projectID, from, to); err != nil {
			return err
		}

		var sels []models.StrategySelection
		if err := tx.Where("run_id IN (SELECT id FROM qa_runs WHERE project_id = ? AND started_at >= ? AND started_at < ?)", projectID, from, to).Order("id").Find(&sels).Error; err != nil {
			return err
		}
		for _, s := range sels {
			in.Strategies = append(in.Strategies, StrategyRecord{Strategy: deref(s.StrategyKey), Overall: overall[s.RunID]})
		}
		return nil
	})
	return in, err
}

func queueRecords(tx *gorm.DB, projectID string, from, to time.Time) ([]QueueRecord, error) {
	var rows []struct {
		CreatedAt time.Time
		SLADueAt  *time.Time
		DecidedAt *time.Time
	}
	err := tx.Raw("SELECT q.created_at, q.sla_due_at, "+
		"(SELECT max(r.submitted_at) FROM qa_manual_reviews r WHERE r.queue_id = q.id) AS decided_at "+
		"FROM qa_manual_queue q WHERE q.project_id = ? AND q.created_at >= ? AND q.created_at < ?",
		projectID, from, to).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]QueueRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, QueueRecord{CreatedAt: r.CreatedAt, SLADueAt: r.SLADueAt, DecidedAt: r.DecidedAt})
	}
	return out, nil
}

type ticketFacts struct {
	key   string
	areas []string
	notes *common.ReleaseNotes
}

// ticketInfo reads the area slugs, tracker key and release notes of tickets
// known by temp id, key or tracker key. A release-notes block that does not
// parse counts as absent, so the changelog lists the ticket for its author to fix.
func ticketInfo(tx *gorm.DB, projectID string, refs []string) (map[string]ticketFacts, error) {
	out := map[string]ticketFacts{}
	if len(refs) == 0 {
		return out, nil
	}
	var rows []models.TicketLocal
	if err := tx.Where("project_id = ? AND (temp_or_key IN ? OR jira_key IN ?)", projectID, refs, refs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		var doc struct {
			AreasProposed []string        `json:"areasProposed"`
			ReleaseNotes  json.RawMessage `json:"releaseNotes"`
		}
		_ = json.Unmarshal(r.Payload, &doc)
		f := ticketFacts{key: r.TempOrKey, areas: doc.AreasProposed}
		if r.JiraKey != nil && *r.JiraKey != "" {
			f.key = *r.JiraKey
		}
		if len(doc.ReleaseNotes) > 0 && string(doc.ReleaseNotes) != "null" {
			var n common.ReleaseNotes
			if json.Unmarshal(doc.ReleaseNotes, &n) == nil {
				f.notes = &n
			}
		}
		out[r.TempOrKey] = f
		if r.JiraKey != nil {
			out[*r.JiraKey] = f
		}
	}
	return out, nil
}

// MergedTickets implements Source. A ticket qualifies when its latest run in the
// look-back passed or a reviewer accepted it from the manual queue; its merge
// time comes from the MergeLookup.
func (p *Postgres) MergedTickets(ctx context.Context, projectID string, from, to time.Time) ([]MergedTicket, error) {
	if p.merges == nil {
		return nil, nil
	}
	type cand struct {
		ref, prRef string
		passed     bool
	}
	var cands []cand
	var facts map[string]ticketFacts
	err := p.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var joins []runJoin
		if err := tx.Raw(runJoinSQL, projectID, from.Add(-mergeLookback), to).Scan(&joins).Error; err != nil {
			return err
		}
		var accepted []string
		if err := tx.Raw("SELECT DISTINCT ticket_ref FROM qa_manual_queue WHERE project_id = ? AND state = 'accepted' AND ticket_ref IS NOT NULL", projectID).Scan(&accepted).Error; err != nil {
			return err
		}
		ok := map[string]bool{}
		for _, a := range accepted {
			ok[a] = true
		}
		latest := map[string]runJoin{}
		var order []string
		for _, j := range joins {
			if _, seen := latest[j.TicketRef]; !seen {
				order = append(order, j.TicketRef)
			}
			latest[j.TicketRef] = j
		}
		for _, ref := range order {
			j := latest[ref]
			passed := j.overall() == common.OverallPass || ok[ref]
			if !passed {
				continue
			}
			var r struct {
				PRID  string `json:"prId"`
				PRURL string `json:"prUrl"`
			}
			_ = json.Unmarshal(j.Ref, &r)
			pr := r.PRID
			if pr == "" {
				pr = r.PRURL
			}
			cands = append(cands, cand{ref: ref, prRef: pr, passed: true})
		}
		refs := make([]string, 0, len(cands))
		for _, c := range cands {
			refs = append(refs, c.ref)
		}
		var err error
		facts, err = ticketInfo(tx, projectID, refs)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []MergedTicket
	for _, c := range cands {
		at, merged, err := p.merges.MergedAt(ctx, c.ref, c.prRef)
		if err != nil {
			return nil, fmt.Errorf("merge time of %s: %w", c.ref, err)
		}
		if !merged {
			continue
		}
		f := facts[c.ref]
		mt := MergedTicket{TicketRef: c.ref, Key: f.key, PRRef: c.prRef, MergedAt: at, Passed: c.passed, Notes: f.notes}
		if len(f.areas) > 0 {
			mt.Area = f.areas[0]
		}
		out = append(out, mt)
	}
	return out, nil
}

// SaveChangelog implements Store.
func (p *Postgres) SaveChangelog(ctx context.Context, projectID, week string, entries []ChangelogEntry) error {
	return p.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		for _, en := range entries {
			impacts, err := json.Marshal(en.Impacts)
			if err != nil {
				return err
			}
			merged := en.MergedAt
			row := models.ChangelogEntry{
				ID: ids.NewPrefixed("cl"), ProjectID: projectID, TicketRef: en.TicketRef, Week: week,
				Title: en.Title, Description: en.Description, Impacts: impacts,
				Audience: string(en.Audience), Visibility: string(en.Visibility), MergedAt: &merged,
			}
			err = tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "project_id"}, {Name: "ticket_ref"}, {Name: "week"}},
				DoUpdates: clause.AssignmentColumns([]string{"title", "description", "impacts", "audience", "visibility", "merged_at"}),
			}).Create(&row).Error
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// renderID names a cache row by kind, project and key, so two projects never share a row.
func renderID(kind, projectID, key string) string { return kind + ":" + projectID + ":" + key }

// GetRender implements Store.
func (p *Postgres) GetRender(ctx context.Context, projectID, kind, key string) (string, bool, error) {
	var body string
	var found bool
	err := p.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var row models.OutputRender
		err := tx.Where("id = ? AND run_id IN (SELECT id FROM qa_runs WHERE project_id = ?)", renderID(kind, projectID, key), projectID).Take(&row).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return nil
		case err != nil:
			return err
		}
		body, found = row.Body, true
		return nil
	})
	return body, found, err
}

// PutRender implements Store. qa_output_renders hangs from a run and has no
// project column, so the row is anchored on the project's latest run.
func (p *Postgres) PutRender(ctx context.Context, projectID, kind, key, body string) error {
	return p.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var anchor []string
		if err := tx.Raw("SELECT id FROM qa_runs WHERE project_id = ? ORDER BY started_at DESC, id DESC LIMIT 1", projectID).Scan(&anchor).Error; err != nil {
			return err
		}
		if len(anchor) == 0 {
			return ErrNoAnchor
		}
		row := models.OutputRender{ID: renderID(kind, projectID, key), RunID: anchor[0], Kind: kind, Body: body}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{"body"}),
		}).Create(&row).Error
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func derefInt64(n *int64) int64 {
	if n == nil {
		return 0
	}
	return *n
}
