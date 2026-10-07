package reports

import (
	"context"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Source reads the rows the reports are built from. Every window is half open:
// from is included, to is not.
type Source interface {
	// LedgerRows returns the project's work ledger rows created in the window.
	LedgerRows(ctx context.Context, projectID string, from, to time.Time) ([]LedgerRow, error)
	// MonthlyInputs returns everything the monthly report counts besides the ledger.
	MonthlyInputs(ctx context.Context, projectID string, from, to time.Time) (MonthlyInputs, error)
	// MergedTickets returns the tickets that have a merge time in the window,
	// with the verdict state and release notes the changelog needs.
	MergedTickets(ctx context.Context, projectID string, from, to time.Time) ([]MergedTicket, error)
}

// Store persists what the engine produces.
type Store interface {
	// SaveChangelog upserts the entries of a week by project, ticket and week.
	SaveChangelog(ctx context.Context, projectID, week string, entries []ChangelogEntry) error
	// GetRender returns a cached render and whether it exists.
	GetRender(ctx context.Context, projectID, kind, key string) (body string, ok bool, err error)
	// PutRender stores a render under kind and key, replacing an earlier one. A
	// project that cannot hold renders yet returns ErrNoAnchor.
	PutRender(ctx context.Context, projectID, kind, key, body string) error
}

// Deps are the collaborators of an Engine. Source and Store are required; Rows
// is needed by CSV and PDF by Monthly's PDF output.
type Deps struct {
	Source Source
	Store  Store
	Rows   RowSource
	PDF    PDFRenderer
	Clock  clock.Clock
}

// Options tune an Engine.
type Options struct {
	// Location is the project time zone: months and ISO weeks start at its
	// midnight. Nil means UTC.
	Location *time.Location
}

// Engine builds the reports. It is safe for concurrent use.
type Engine struct {
	src   Source
	store Store
	rows  RowSource
	pdf   PDFRenderer
	clk   clock.Clock
	loc   *time.Location
	tpl   templates
}

// New builds an Engine and parses its templates.
func New(deps Deps, opts Options) (*Engine, error) {
	if deps.Source == nil || deps.Store == nil {
		return nil, fmt.Errorf("reports: Source and Store are required")
	}
	tpl, err := parseTemplates()
	if err != nil {
		return nil, err
	}
	clk := deps.Clock
	if clk == nil {
		clk = clock.Real{}
	}
	loc := opts.Location
	if loc == nil {
		loc = time.UTC
	}
	return &Engine{src: deps.Source, store: deps.Store, rows: deps.Rows, pdf: deps.PDF, clk: clk, loc: loc, tpl: tpl}, nil
}
