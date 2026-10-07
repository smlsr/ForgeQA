package reports

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// pageSize is how many rows one database round trip fetches; it bounds the
// memory of a CSV export.
const pageSize = 500

// page holds one fetched page: the id of its last row and its cells.
type page struct {
	last  string
	cells [][]string
}

type pageFunc func(tx *gorm.DB, cursor string, limit int) (page, error)

type pageIterator struct {
	p     *Postgres
	proj  string
	fetch pageFunc
	buf   [][]string
	last  string
	done  bool
}

// Rows implements RowSource: keyset pages of 500 rows by id, each in its own short transaction.
func (p *Postgres) Rows(ctx context.Context, projectID string, t Table, f Filters) (RowIterator, error) {
	if err := ValidateFilters(t, f); err != nil {
		return nil, err
	}
	from, err := parseTime(f["from"])
	if err != nil {
		return nil, fmt.Errorf("%w: from: %v", ports.ErrInvalid, err)
	}
	to, err := parseTime(f["to"])
	if err != nil {
		return nil, fmt.Errorf("%w: to: %v", ports.ErrInvalid, err)
	}
	win := func(tx *gorm.DB, col string) *gorm.DB {
		if !from.IsZero() {
			tx = tx.Where(col+" >= ?", from)
		}
		if !to.IsZero() {
			tx = tx.Where(col+" < ?", to)
		}
		return tx
	}
	eq := func(tx *gorm.DB, col, key string) *gorm.DB {
		if v := f[key]; v != "" {
			tx = tx.Where(col+" = ?", v)
		}
		return tx
	}
	keyset := func(tx *gorm.DB, cursor string, limit int) *gorm.DB {
		if cursor != "" {
			tx = tx.Where("id > ?", cursor)
		}
		return tx.Order("id").Limit(limit)
	}

	var fetch pageFunc
	switch t {
	case TableRuns:
		fetch = func(tx *gorm.DB, cursor string, limit int) (page, error) {
			q := win(eq(eq(eq(tx.Model(&models.Run{}).Where("project_id = ?", projectID), "ticket_ref", "ticketRef"), "status", "status"), "mode", "mode"), "started_at")
			var rows []models.Run
			if err := keyset(q, cursor, limit).Find(&rows).Error; err != nil {
				return page{}, err
			}
			return toPage(rows, func(r models.Run) (string, []string) {
				return r.ID, []string{r.ID, r.ProjectID, r.TicketRef, strconv.Itoa(r.Pass), r.Status, r.Mode}
			}), nil
		}
	case TableLedger:
		fetch = func(tx *gorm.DB, cursor string, limit int) (page, error) {
			q := win(eq(eq(eq(eq(eq(tx.Model(&models.WorkLedger{}).Where("project_id = ?", projectID), "stage", "stage"), "model", "model"), "skill_key", "skill"), "ticket_ref", "ticketRef"), "pr_ref", "prRef"), "created_at")
			var rows []models.WorkLedger
			if err := keyset(q, cursor, limit).Find(&rows).Error; err != nil {
				return page{}, err
			}
			return toPage(rows, func(r models.WorkLedger) (string, []string) {
				return r.ID, []string{r.ID, deref(r.RunID), r.Kind, deref(r.Stage), deref(r.Model), deref(r.SkillKey), deref(r.TicketRef), deref(r.PRRef),
					strconv.Itoa(derefInt(r.TokensIn)), strconv.Itoa(derefInt(r.TokensOut)), strconv.FormatInt(derefInt64(r.CostUSDMicros), 10),
					strconv.Itoa(derefInt(r.WallMs)), r.CreatedAt.UTC().Format(time.RFC3339)}
			}), nil
		}
	case TableQueue:
		fetch = func(tx *gorm.DB, cursor string, limit int) (page, error) {
			q := eq(tx.Model(&models.ManualQueueItem{}).Where("project_id = ?", projectID), "state", "state")
			var rows []models.ManualQueueItem
			if err := keyset(q, cursor, limit).Find(&rows).Error; err != nil {
				return page{}, err
			}
			return toPage(rows, func(r models.ManualQueueItem) (string, []string) {
				return r.ID, []string{r.ID, r.RunID, r.State, formatTime(r.SLADueAt)}
			}), nil
		}
	case TableLibrary:
		fetch = func(tx *gorm.DB, cursor string, limit int) (page, error) {
			q := eq(tx.Model(&models.TestAsset{}).Where("project_id = ? AND retired = false", projectID), "skill_key", "skill")
			var rows []models.TestAsset
			if err := keyset(q, cursor, limit).Find(&rows).Error; err != nil {
				return page{}, err
			}
			return toPage(rows, func(r models.TestAsset) (string, []string) {
				return r.ID, []string{r.ID, r.SkillKey, r.Path, r.Name, strconv.FormatBool(r.Reusable)}
			}), nil
		}
	case TableInventory:
		fetch = func(tx *gorm.DB, cursor string, limit int) (page, error) {
			q := eq(tx.Model(&models.InventoryFile{}).Where("project_id = ?", projectID), "kind", "kind")
			var rows []models.InventoryFile
			if err := keyset(q, cursor, limit).Find(&rows).Error; err != nil {
				return page{}, err
			}
			return toPage(rows, func(r models.InventoryFile) (string, []string) {
				score := ""
				if r.FlakeScore != nil {
					score = strconv.FormatFloat(float64(*r.FlakeScore), 'f', -1, 32)
				}
				return r.ID, []string{r.ID, r.Path, deref(r.Kind), score, formatTime(r.LastSeenAt)}
			}), nil
		}
	case TableAudit:
		fetch = func(tx *gorm.DB, cursor string, limit int) (page, error) {
			q := win(eq(eq(tx.Model(&models.Audit{}).Where("project_id = ?", projectID), "actor", "actor"), "action", "action"), "created_at")
			var rows []models.Audit
			if err := keyset(q, cursor, limit).Find(&rows).Error; err != nil {
				return page{}, err
			}
			return toPage(rows, func(r models.Audit) (string, []string) {
				return r.ID, []string{r.ID, r.Actor, r.Action, r.CreatedAt.UTC().Format(time.RFC3339)}
			}), nil
		}
	default:
		return nil, fmt.Errorf("%w: table %q", ports.ErrInvalid, t)
	}
	return &pageIterator{p: p, proj: projectID, fetch: fetch}, nil
}

func toPage[T any](rows []T, cells func(T) (string, []string)) page {
	pg := page{cells: make([][]string, 0, len(rows))}
	for _, r := range rows {
		id, c := cells(r)
		pg.last = id
		pg.cells = append(pg.cells, c)
	}
	return pg
}

// Next implements RowIterator.
func (it *pageIterator) Next(ctx context.Context) ([]string, bool, error) {
	if len(it.buf) == 0 && !it.done {
		var pg page
		err := it.p.db.WithSystem(ctx, it.proj, func(tx *gorm.DB) error {
			var err error
			pg, err = it.fetch(tx, it.last, pageSize)
			return err
		})
		if err != nil {
			return nil, false, err
		}
		it.buf, it.last = pg.cells, pg.last
		it.done = len(pg.cells) < pageSize
	}
	if len(it.buf) == 0 {
		return nil, false, nil
	}
	row := it.buf[0]
	it.buf = it.buf[1:]
	return row, true, nil
}

// Close implements RowIterator.
func (it *pageIterator) Close() error {
	it.buf, it.done = nil, true
	return nil
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", s)
}

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
