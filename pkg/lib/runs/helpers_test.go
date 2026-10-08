//go:build integration

package runs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs/runstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	project = dbtest.ProjectHOS
	ticket  = "HOS-1"
)

type rig struct {
	t     *testing.T
	env   *dbtest.Env
	bus   *bus.FakeBus
	clock *clock.Fake
	svc   *runs.Service
	qa    common.Claims
}

type rigOption func(*runs.Config)

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	env := dbtest.New(t)
	fb := bus.NewFakeBus("qa-api")
	clk := clock.NewFake(runstest.Epoch.Add(time.Hour))
	cfg := runs.Config{DB: env.DB, Bus: fb, Clock: clk}
	for _, o := range opts {
		o(&cfg)
	}
	svc, err := runs.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	runstest.Ticket(t, env, project, ticket)
	return &rig{
		t: t, env: env, bus: fb, clock: clk, svc: svc,
		qa: common.Claims{TenantID: dbtest.TenantOne, Subject: "u-qa", Roles: []common.Role{common.RoleQa}, ProjectIDs: []string{project}},
	}
}

func (r *rig) scope() runs.Scope { return runs.Scope{Claims: r.qa, ProjectID: project} }

func (r *rig) start(req common.RunRequest) (common.Run, error) {
	r.t.Helper()
	if req.TicketRef == "" {
		req.TicketRef = ticket
	}
	return r.svc.Start(context.Background(), r.qa, project, req)
}

func (r *rig) mustStart(req common.RunRequest) common.Run {
	r.t.Helper()
	run, err := r.start(req)
	if err != nil {
		r.t.Fatalf("start: %v", err)
	}
	return run
}

func (r *rig) row(id string) models.Run {
	r.t.Helper()
	var m models.Run
	r.env.Admin(func(tx *gorm.DB) {
		if err := tx.Where("id = ?", id).Take(&m).Error; err != nil {
			r.t.Fatalf("run %s: %v", id, err)
		}
	})
	return m
}

func (r *rig) lock(ticketRef string) (models.Lock, bool) {
	r.t.Helper()
	var l models.Lock
	var n int64
	r.env.Admin(func(tx *gorm.DB) {
		q := tx.Where("project_id = ? AND ticket_ref = ?", project, ticketRef)
		if err := q.Model(&models.Lock{}).Count(&n).Error; err != nil {
			r.t.Fatal(err)
		}
		if n > 0 {
			if err := q.Take(&l).Error; err != nil {
				r.t.Fatal(err)
			}
		}
	})
	return l, n > 0
}

func (r *rig) queue(runID string) models.WorkQueueItem {
	r.t.Helper()
	var q models.WorkQueueItem
	r.env.Admin(func(tx *gorm.DB) {
		if err := tx.Where("run_id = ?", runID).Take(&q).Error; err != nil {
			r.t.Fatalf("queue row of %s: %v", runID, err)
		}
	})
	return q
}

func (r *rig) setStatus(id, status string) {
	r.t.Helper()
	r.env.Admin(func(tx *gorm.DB) {
		if err := tx.Model(&models.Run{}).Where("id = ?", id).Update("status", status).Error; err != nil {
			r.t.Fatal(err)
		}
	})
}

var errBusDown = errors.New("bus is down")

// failingBus refuses every publish.
type failingBus struct{}

func (failingBus) Publish(context.Context, bus.Event) error { return errBusDown }

// failingTypeBus refuses publishes of one event type and records the rest.
type failingTypeBus struct {
	*bus.FakeBus
	typ string
}

func (f failingTypeBus) Publish(ctx context.Context, e bus.Event) error {
	if e.Type == f.typ {
		return errBusDown
	}
	return f.FakeBus.Publish(ctx, e)
}
