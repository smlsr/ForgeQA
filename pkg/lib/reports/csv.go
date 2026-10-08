package reports

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Table names a console table that can be exported.
type Table string

// Declared Table values.
const (
	TableRuns      Table = "runs"
	TableLedger    Table = "ledger"
	TableQueue     Table = "queue"
	TableLibrary   Table = "library"
	TableInventory Table = "inventory"
	TableAudit     Table = "audit"
)

// Filters are the query parameters of a list endpoint, by name.
type Filters map[string]string

type tableSpec struct {
	columns []string
	filters []string
}

// The column names are the field names of the list endpoint's item schema
// (api/openapi/forge-qa.yaml): Run, ManualItem and TestAsset. The ledger,
// inventory and audit lists have no endpoint yet; their names follow the same
// camelCase rule.
var specs = map[Table]tableSpec{
	TableRuns:      {columns: []string{"id", "projectId", "ticketRef", "pass", "status", "mode"}, filters: []string{"ticketRef", "status", "mode", "from", "to"}},
	TableLedger:    {columns: []string{"id", "runId", "kind", "stage", "model", "skillKey", "ticketRef", "prRef", "tokensIn", "tokensOut", "costUsdMicros", "wallMs", "createdAt"}, filters: []string{"stage", "model", "skill", "ticketRef", "prRef", "from", "to"}},
	TableQueue:     {columns: []string{"id", "runId", "state", "slaDueAt"}, filters: []string{"state"}},
	TableLibrary:   {columns: []string{"id", "skillKey", "path", "name", "reusable"}, filters: []string{"skill"}},
	TableInventory: {columns: []string{"id", "path", "kind", "flakeScore", "lastSeenAt"}, filters: []string{"kind"}},
	TableAudit:     {columns: []string{"id", "actor", "action", "createdAt"}, filters: []string{"actor", "action", "from", "to"}},
}

// Columns returns the header of a table's CSV, in order.
func Columns(t Table) ([]string, error) {
	s, ok := specs[t]
	if !ok {
		return nil, fmt.Errorf("%w: table %q, want one of %v", ports.ErrInvalid, t, Tables())
	}
	return append([]string(nil), s.columns...), nil
}

// Tables lists the exportable tables.
func Tables() []Table {
	out := make([]Table, 0, len(specs))
	for t := range specs {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ValidateFilters rejects a filter the table's list endpoint does not take.
func ValidateFilters(t Table, f Filters) error {
	s, ok := specs[t]
	if !ok {
		return fmt.Errorf("%w: table %q", ports.ErrInvalid, t)
	}
	for k := range f {
		found := false
		for _, name := range s.filters {
			found = found || name == k
		}
		if !found {
			return fmt.Errorf("%w: table %s has no filter %q, want one of %v", ports.ErrInvalid, t, k, s.filters)
		}
	}
	return nil
}

// RowIterator walks the rows of a table one at a time. A row holds one cell per
// column of Columns(table).
type RowIterator interface {
	// Next returns the next row; ok is false after the last one.
	Next(ctx context.Context) (row []string, ok bool, err error)
	// Close releases the iterator.
	Close() error
}

// RowSource opens a table for streaming. The iterator holds at most one page of
// rows in memory.
type RowSource interface {
	Rows(ctx context.Context, projectID string, t Table, f Filters) (RowIterator, error)
}

const flushEvery = 500

// CSV streams the table to w and returns the number of data rows written. It
// writes the header first, flushes every 500 rows and never holds more than the
// source's page in memory. Cells that a spreadsheet would run as a formula are
// prefixed with an apostrophe.
func (e *Engine) CSV(ctx context.Context, w io.Writer, projectID string, t Table, f Filters) (int, error) {
	cols, err := Columns(t)
	if err != nil {
		return 0, err
	}
	if err := ValidateFilters(t, f); err != nil {
		return 0, err
	}
	if projectID == "" {
		return 0, fmt.Errorf("%w: csv needs a project", ports.ErrInvalid)
	}
	if e.rows == nil {
		return 0, fmt.Errorf("reports: no RowSource configured")
	}
	it, err := e.rows.Rows(ctx, projectID, t, f)
	if err != nil {
		return 0, fmt.Errorf("reports: open %s: %w", t, err)
	}
	defer it.Close()

	bw := bufio.NewWriterSize(w, 32<<10)
	cw := csv.NewWriter(bw)
	if err := cw.Write(cols); err != nil {
		return 0, err
	}
	n := 0
	for {
		row, ok, err := it.Next(ctx)
		if err != nil {
			return n, fmt.Errorf("reports: read %s: %w", t, err)
		}
		if !ok {
			break
		}
		if len(row) != len(cols) {
			return n, fmt.Errorf("reports: %s row has %d cells, header has %d", t, len(row), len(cols))
		}
		out := make([]string, len(row))
		for i, c := range row {
			out[i] = safeCell(c)
		}
		if err := cw.Write(out); err != nil {
			return n, err
		}
		n++
		if n%flushEvery == 0 {
			cw.Flush()
			if err := cw.Error(); err != nil {
				return n, err
			}
			if err := ctx.Err(); err != nil {
				return n, err
			}
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return n, err
	}
	return n, bw.Flush()
}

func safeCell(c string) string {
	if c == "" || !strings.ContainsRune("=+-@\t\r", rune(c[0])) {
		return c
	}
	if _, err := strconv.ParseFloat(c, 64); err == nil {
		return c
	}
	return "'" + c
}
