// Package s05inventory is stage S05. This file is its indexing half: the
// Indexer turns a run, or a bus request, into a call to pkg/lib/inventory and
// answers com.forgeqa.inventory.requested in the worker. The decision half
// (reuse, regression selection) reads the index this half builds.
package s05inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Options wire an Indexer to the process that hosts it. Store and Tenant are required.
type Options struct {
	// Store persists qa_inventory_files and qa_inventory_ac_map.
	Store inventory.Store
	// Tenant returns the tenant of a project; the cache key carries it.
	Tenant func(ctx context.Context, projectID string) (string, error)
	// History returns the junit documents of earlier runs. Nil means no flake history.
	History inventory.History
	// Areas returns the project's area path rules. Nil means none.
	Areas func(ctx context.Context, projectID string) ([]inventory.AreaRule, error)
	// FlakeScoreRisk returns thresholds.flakeScoreRisk of a project. Nil uses the default.
	FlakeScoreRisk func(ctx context.Context, projectID string) (float64, error)
	// ResolveRef turns a branch or "" into the commit to index, so the cache is
	// keyed by an immutable id. Nil uses the ref as given; a request without a
	// ref then fails.
	ResolveRef func(ctx context.Context, projectID, ref string) (string, error)
	// ChangedFiles returns the paths a run changed, for the ticket of the
	// acceptance criterion links. Nil leaves it to the SCM diff against the last indexed commit.
	ChangedFiles func(ctx context.Context, rc *pipeline.RunContext) ([]string, error)
	// Clock and Logger are optional.
	Clock  clock.Clock
	Logger *zerolog.Logger
}

// Indexer builds the inventory of a project.
type Indexer struct {
	b    *inventory.Builder
	opts Options
}

// New returns an Indexer over the SCM, object store and code index of deps.
func New(deps ports.Deps, opts Options) (*Indexer, error) {
	if opts.Store == nil || opts.Tenant == nil {
		return nil, errors.New("s05inventory: a store and a tenant lookup are required")
	}
	if deps.Scm == nil {
		return nil, errors.New("s05inventory: the Scm port is required")
	}
	cfg := inventory.Config{
		Source:         inventory.FromScm(deps.Scm),
		Store:          opts.Store,
		History:        opts.History,
		CodeIndex:      deps.CodeIndex,
		Areas:          opts.Areas,
		FlakeScoreRisk: opts.FlakeScoreRisk,
		Diff:           deps.Scm.Diff,
		Clock:          opts.Clock,
		Logger:         opts.Logger,
	}
	if deps.ObjectStore != nil {
		cfg.Cache = deps.ObjectStore
	}
	b, err := inventory.New(cfg)
	if err != nil {
		return nil, err
	}
	return &Indexer{b: b, opts: opts}, nil
}

// Build indexes project at ref. changedFiles are the paths that changed since
// the last indexed commit; nil asks the SCM.
func (i *Indexer) Build(ctx context.Context, projectID, ref string, changedFiles []string) (inventory.Result, error) {
	return i.build(ctx, inventory.Request{Project: inventory.Project{ID: projectID}, Ref: ref, ChangedFiles: changedFiles})
}

// IndexRun indexes the repository a run verifies, at the commit of the run, and
// labels the acceptance criteria of the files the run changed with its ticket.
func (i *Indexer) IndexRun(ctx context.Context, rc *pipeline.RunContext) (inventory.Result, error) {
	run := rc.Run
	req := inventory.Request{Project: inventory.Project{ID: run.ProjectID}, TicketRef: run.TicketRef}
	if run.Ref != nil {
		req.Ref = run.Ref.Commit
		if req.Ref == "" {
			req.Ref = run.Ref.Branch
		}
	}
	if i.opts.ChangedFiles != nil {
		changed, err := i.opts.ChangedFiles(ctx, rc)
		if err != nil {
			return inventory.Result{}, fmt.Errorf("s05inventory: changed files of run %s: %w", run.ID, err)
		}
		req.ChangedFiles = changed
	}
	return i.build(ctx, req)
}

func (i *Indexer) build(ctx context.Context, req inventory.Request) (inventory.Result, error) {
	if req.Project.ID == "" {
		return inventory.Result{}, errors.New("s05inventory: a project id is required")
	}
	if i.opts.ResolveRef != nil {
		ref, err := i.opts.ResolveRef(ctx, req.Project.ID, req.Ref)
		if err != nil {
			return inventory.Result{}, fmt.Errorf("s05inventory: resolve ref %q of %s: %w", req.Ref, req.Project.ID, err)
		}
		req.Ref = ref
	}
	if req.Ref == "" {
		return inventory.Result{}, fmt.Errorf("s05inventory: no ref to index for project %s", req.Project.ID)
	}
	tenant, err := i.opts.Tenant(ctx, req.Project.ID)
	if err != nil {
		return inventory.Result{}, fmt.Errorf("s05inventory: tenant of %s: %w", req.Project.ID, err)
	}
	req.Project.TenantID = tenant
	return i.b.BuildRequest(ctx, req)
}

// TenantFromDB returns a Tenant lookup that reads qa_projects.
func TenantFromDB(d *db.DB) func(ctx context.Context, projectID string) (string, error) {
	return func(ctx context.Context, projectID string) (string, error) {
		var tenant string
		err := d.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
			var p models.Project
			if err := tx.Where("id = ?", projectID).Take(&p).Error; err != nil {
				return err
			}
			tenant = p.TenantID
			return nil
		})
		return tenant, err
	}
}
