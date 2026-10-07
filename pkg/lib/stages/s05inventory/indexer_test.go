package s05inventory_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s05inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	goTests   = "package svc\n\n// @ac AC-1\nfunc TestOne(t *testing.T) {}\n"
	goTestsV2 = goTests + "\n// @ac AC-2\nfunc TestTwo(t *testing.T) {}\n"
	vitest    = "import { it } from 'vitest';\nit('home [AC-3]', () => {});\n"
)

type rig struct {
	scm   *fakes.Scm
	store *inventory.MemStore
	cache *fakes.ObjectStore
	ix    *s05inventory.Indexer
}

func newRig(t *testing.T, mut func(*s05inventory.Options)) *rig {
	t.Helper()
	r := &rig{scm: fakes.NewScm(), store: inventory.NewMemStore(), cache: fakes.NewObjectStore()}
	r.scm.SetFile("c1", "svc/a_test.go", []byte(goTests)).SetFile("c1", "web/home.test.ts", []byte(vitest)).
		SetFile("c1", "web/package.json", []byte(`{"devDependencies":{"vitest":"2"}}`)).SetFile("c1", "README.md", []byte("hi"))
	quiet := zerolog.Nop()
	opts := s05inventory.Options{
		Store:  r.store,
		Tenant: func(context.Context, string) (string, error) { return "t-ttec", nil },
		Clock:  clock.NewFake(clock.Real{}.Now()),
		Logger: &quiet,
	}
	if mut != nil {
		mut(&opts)
	}
	ix, err := s05inventory.New(ports.Deps{Scm: r.scm, ObjectStore: r.cache}, opts)
	if err != nil {
		t.Fatal(err)
	}
	r.ix = ix
	return r
}

func TestS05Inventory_AC3_BuildReadsTheScmAndRebuildsFromTheScmDiff(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	first, err := r.ix.Build(ctx, "p-hos", "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Stats.Parsed != 2 || len(first.Index.Entries) != 2 {
		t.Fatalf("first build: stats %+v entries %d, want the 2 test files of the repository", first.Stats, len(first.Index.Entries))
	}
	if _, _, err := r.cache.Get(ctx, inventory.CacheKey("t-ttec", "p-hos", "c1")); err != nil {
		t.Errorf("cache of c1: %v", err)
	}

	for p, body := range map[string]string{"svc/a_test.go": goTestsV2, "web/home.test.ts": vitest, "web/package.json": `{"devDependencies":{"vitest":"2"}}`, "README.md": "hi"} {
		r.scm.SetFile("c2", p, []byte(body))
	}
	second, err := r.ix.Build(ctx, "p-hos", "c2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Stats.Incremental || second.Stats.Parsed != 1 || len(second.Index.Entries) != 3 || second.Index.BaseCommit != "c1" {
		t.Errorf("second build: stats %+v entries %d base %s, want incremental over the 1 changed file", second.Stats, len(second.Index.Entries), second.Index.BaseCommit)
	}
	if rows := r.store.Rows("p-hos"); len(rows) != 2 {
		t.Errorf("rows = %d, want 2", len(rows))
	}
}

func TestS05Inventory_AC1_IndexRunUsesTheRunsCommitAndTicket(t *testing.T) {
	r := newRig(t, func(o *s05inventory.Options) {
		o.ChangedFiles = func(context.Context, *pipeline.RunContext) ([]string, error) { return []string{"svc/a_test.go"}, nil }
	})
	rc := &pipeline.RunContext{Run: &common.Run{ID: "r1", ProjectID: "p-hos", TicketRef: "FQA-5", Ref: &common.RunRef{Commit: "c1", Branch: "main"}}}
	res, err := r.ix.IndexRun(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Index.Commit != "c1" {
		t.Errorf("indexed %s, want the run's commit c1", res.Index.Commit)
	}
	var got []inventory.ACLink
	for _, row := range r.store.Rows("p-hos") {
		if row.Path == "svc/a_test.go" {
			got = row.ACs
		}
		if row.Path == "web/home.test.ts" && len(row.ACs) != 0 {
			t.Errorf("an unchanged file got links %v", row.ACs)
		}
	}
	if len(got) != 1 || got[0] != (inventory.ACLink{ACID: "AC-1", TicketRef: "FQA-5"}) {
		t.Errorf("links of the changed file = %v, want AC-1 of FQA-5", got)
	}

	rc.Run.Ref = &common.RunRef{Branch: "c1"}
	if res, err = r.ix.IndexRun(context.Background(), rc); err != nil || res.Index.Commit != "c1" {
		t.Errorf("a run with only a branch: %v %v", res.Index.Commit, err)
	}
	rc.Run.Ref = nil
	if _, err := r.ix.IndexRun(context.Background(), rc); err == nil {
		t.Error("a run with no ref was indexed")
	}
}

func TestS05Inventory_AC1_ResolveRefKeysTheCacheByCommit(t *testing.T) {
	r := newRig(t, func(o *s05inventory.Options) {
		o.ResolveRef = func(_ context.Context, _, ref string) (string, error) {
			if ref == "" {
				return "c1", nil
			}
			return ref, nil
		}
	})
	res, err := r.ix.Build(context.Background(), "p-hos", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Index.Commit != "c1" {
		t.Errorf("commit = %s, want the resolved c1", res.Index.Commit)
	}
}

func TestS05Inventory_AC1_NewValidatesItsInputs(t *testing.T) {
	scm := fakes.NewScm()
	tenant := func(context.Context, string) (string, error) { return "t", nil }
	for name, tc := range map[string]struct {
		deps ports.Deps
		opts s05inventory.Options
	}{
		"no store":  {ports.Deps{Scm: scm}, s05inventory.Options{Tenant: tenant}},
		"no tenant": {ports.Deps{Scm: scm}, s05inventory.Options{Store: inventory.NewMemStore()}},
		"no scm":    {ports.Deps{}, s05inventory.Options{Store: inventory.NewMemStore(), Tenant: tenant}},
	} {
		if _, err := s05inventory.New(tc.deps, tc.opts); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
	r := newRig(t, func(o *s05inventory.Options) {
		o.Tenant = func(context.Context, string) (string, error) { return "", errors.New("no such project") }
	})
	if _, err := r.ix.Build(context.Background(), "p-hos", "c1", nil); err == nil || !strings.Contains(err.Error(), "no such project") {
		t.Errorf("tenant failure = %v, want it reported", err)
	}
	if _, err := r.ix.Build(context.Background(), "", "c1", nil); err == nil {
		t.Error("a build without a project id succeeded")
	}
}

func event(data map[string]any) bus.CloudEvent {
	return bus.CloudEvent{SpecVersion: "1.0", ID: "e1", Type: s05inventory.TypeInventoryRequested, Data: data}
}

func TestS05Inventory_AC1_InventoryRequestedRebuildsTheProject(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	if err := r.ix.HandleRequested(ctx, event(map[string]any{"projectId": "p-hos", "ref": "c1"})); err != nil {
		t.Fatalf("HandleRequested: %v", err)
	}
	if rows := r.store.Rows("p-hos"); len(rows) != 2 {
		t.Fatalf("rows after the request = %d, want 2", len(rows))
	}
	if err := r.ix.HandleRequested(ctx, event(map[string]any{"projectId": "p-hos", "ref": "c1", "full": true})); err != nil {
		t.Fatalf("full rebuild: %v", err)
	}
	if err := r.ix.HandleRequested(ctx, event(map[string]any{"ref": "c1"})); !errors.Is(err, s05inventory.ErrBadRequest) {
		t.Errorf("event without a project = %v, want ErrBadRequest", err)
	}
	if err := r.ix.HandleRequested(ctx, event(map[string]any{"projectId": "p-hos"})); err == nil {
		t.Error("a request with no ref and no resolver succeeded")
	}
	if err := r.ix.HandleRequested(ctx, event(map[string]any{"projectId": 12})); err == nil {
		t.Error("an event with a malformed payload succeeded")
	}
}

func TestS05Inventory_AC1_RegisterNeedsTheTypeInTheCatalogThenDeliversTheEvent(t *testing.T) {
	r := newRig(t, nil)
	sub := bus.NewSubscriber("qa-worker", bus.NewMemoryDedupe(clock.Real{}))
	if _, listed := bus.Catalog[s05inventory.TypeInventoryRequested]; !listed {
		if err := r.ix.Register(sub); !errors.Is(err, bus.ErrUnknownType) {
			t.Fatalf("Register before the catalog lists the type = %v, want ErrUnknownType", err)
		}
		bus.Catalog[s05inventory.TypeInventoryRequested] = bus.TypeSpec{
			Publishers: []string{"qa-api", "qa-poller"}, Subscribers: []string{"qa-worker"}, Required: []string{"projectId"},
		}
		t.Cleanup(func() { delete(bus.Catalog, s05inventory.TypeInventoryRequested) })
	}
	if err := r.ix.Register(sub); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if ack := sub.Deliver(context.Background(), event(map[string]any{"projectId": "p-hos", "ref": "c1"})); ack != bus.AckSuccess {
		t.Fatalf("Deliver ack = %s, want SUCCESS", ack)
	}
	if rows := r.store.Rows("p-hos"); len(rows) != 2 {
		t.Errorf("rows after the delivery = %d, want 2", len(rows))
	}
}
