package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

func caller(tenant, subject string) common.Claims {
	return common.Claims{TenantID: tenant, Subject: subject, Roles: []common.Role{common.RoleQa}}
}

func ctxFor(c common.Claims, projectID string) context.Context {
	ctx := auth.WithClaims(context.Background(), c)
	if projectID != "" {
		ctx = auth.WithProject(ctx, projectID)
	}
	return ctx
}

func record(t *testing.T, env *dbtest.Env, c common.Claims, projectID, action string, payload map[string]any) {
	t.Helper()
	err := env.WithTenant(context.Background(), c, func(tx *gorm.DB) error {
		return audit.Record(audit.WithTx(ctxFor(c, projectID), tx), action, payload)
	})
	if err != nil {
		t.Fatalf("Record %s: %v", action, err)
	}
}

func TestAudit_AC1_RecordInsideTransactionStoresTenantActorProjectAndAction(t *testing.T) {
	env := dbtest.New(t)
	c := caller("t1", "u-admin")
	record(t, env, c, "p-hos", "project.created", map[string]any{"key": "DEMO"})

	rows, next, err := audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, Limit: 10})
	if err != nil || next != "" {
		t.Fatalf("List: next=%q err=%v", next, err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	got := rows[0]
	if got.TenantID != "t1" || got.Actor != "u-admin" || got.Action != "project.created" || got.ProjectID == nil || *got.ProjectID != "p-hos" {
		t.Fatalf("row = %+v", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(got.Payload, &payload); err != nil || payload["key"] != "DEMO" || len(payload) != 1 {
		t.Fatalf("payload = %s (%v)", got.Payload, err)
	}
}

func TestAudit_AC1_RecordRollsBackWithItsTransaction(t *testing.T) {
	env := dbtest.New(t)
	c := caller("t1", "u-admin")
	boom := errors.New("boom")
	err := env.WithTenant(context.Background(), c, func(tx *gorm.DB) error {
		if err := audit.Record(audit.WithTx(ctxFor(c, "p-hos"), tx), "project.created", nil); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	rows, _, err := audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, Limit: 10})
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows=%d err=%v, want none after rollback", len(rows), err)
	}
}

func TestAudit_AC1_RecordRedactsThePayload(t *testing.T) {
	env := dbtest.New(t)
	c := caller("t1", "u-admin")
	record(t, env, c, "", "connector.saved", map[string]any{
		"token":  "super-secret-token-value",
		"header": "Authorization: Bearer abcdefghijklmnop.qrstuvwx.yz0123456789",
		"nested": map[string]any{"password": "hunter2hunter2"},
	})
	rows, _, err := audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	for _, leak := range []string{"super-secret-token-value", "abcdefghijklmnop", "hunter2hunter2"} {
		if strings.Contains(string(rows[0].Payload), leak) {
			t.Fatalf("payload leaks %q: %s", leak, rows[0].Payload)
		}
	}
}

func TestAudit_AC1_RecordWithoutTransactionUsesTheSink(t *testing.T) {
	sink := &auth.MemoryAuditor{}
	c := caller("t1", "u-qa")
	ctx := audit.WithSink(ctxFor(c, "p-hos"), sink)
	if err := audit.Record(ctx, "run.started", map[string]any{"ticket": "HOS-1", "api_key": "k-123456789"}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	evs := sink.Events()
	if len(evs) != 1 {
		t.Fatalf("events = %d", len(evs))
	}
	ev := evs[0]
	if ev.TenantID != "t1" || ev.Actor != "u-qa" || ev.ProjectID != "p-hos" || ev.Action != "run.started" {
		t.Fatalf("event = %+v", ev)
	}
	if ev.Payload["api_key"] == "k-123456789" {
		t.Fatalf("payload not redacted: %v", ev.Payload)
	}
}

func TestAudit_AC1_MiddlewareCarriesTheSinkToTheHandler(t *testing.T) {
	sink := &auth.MemoryAuditor{}
	var recordErr error
	h := audit.Middleware(sink)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recordErr = audit.Record(r.Context(), "thing.done", nil)
	}))
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req = req.WithContext(auth.WithClaims(req.Context(), caller("t1", "u-qa")))
	h.ServeHTTP(httptest.NewRecorder(), req)
	if recordErr != nil || len(sink.Events()) != 1 {
		t.Fatalf("err=%v events=%d", recordErr, len(sink.Events()))
	}
}

func TestAudit_AC1_RecordRefusesIncompleteContexts(t *testing.T) {
	if err := audit.Record(context.Background(), "x.y", nil); !errors.Is(err, audit.ErrNoClaims) {
		t.Fatalf("no claims: %v", err)
	}
	if err := audit.Record(ctxFor(caller("t1", "u"), ""), "x.y", nil); !errors.Is(err, audit.ErrNoSink) {
		t.Fatalf("no sink: %v", err)
	}
	if err := audit.Record(ctxFor(caller("t1", "u"), ""), "", nil); !errors.Is(err, audit.ErrNoAction) {
		t.Fatalf("no action: %v", err)
	}
}

func TestAudit_AC5_ListLimitsRowsToTheGivenProjects(t *testing.T) {
	env := dbtest.New(t)
	c := caller("t1", "u-admin")
	record(t, env, c, "p-hos", "a.one", nil)
	record(t, env, c, "p-loom", "a.two", nil)
	record(t, env, c, "", "a.tenant", nil)

	list := func(f audit.Filter) []string {
		t.Helper()
		f.Limit = 50
		rows, _, err := audit.List(context.Background(), env.DB, c, f)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		var actions []string
		for _, r := range rows {
			actions = append(actions, r.Action)
		}
		return actions
	}
	eq := func(name string, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
	}
	eq("member of p-hos", list(audit.Filter{ProjectIDs: []string{"p-hos"}}), "a.one")
	eq("tenant wide", list(audit.Filter{TenantWide: true}), "a.tenant", "a.two", "a.one")
	eq("one project", list(audit.Filter{ProjectID: "p-loom", TenantWide: true}), "a.two")
	eq("no projects", list(audit.Filter{}))
	eq("action", list(audit.Filter{TenantWide: true, Action: "a.two"}), "a.two")
	eq("actor", list(audit.Filter{TenantWide: true, Actor: "someone-else"}))
}

func TestAudit_AC6_ListFiltersByTimeAndPages(t *testing.T) {
	env := dbtest.New(t)
	c := caller("t1", "u-admin")
	before := time.Now().Add(-time.Minute)
	for _, a := range []string{"a.1", "a.2", "a.3"} {
		record(t, env, c, "p-hos", a, nil)
	}
	after := time.Now().Add(time.Minute)

	rows, _, err := audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, From: before, To: after, Limit: 50})
	if err != nil || len(rows) != 3 {
		t.Fatalf("window: rows=%d err=%v", len(rows), err)
	}
	rows, _, err = audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, From: after, Limit: 50})
	if err != nil || len(rows) != 0 {
		t.Fatalf("from in the future: rows=%d err=%v", len(rows), err)
	}
	rows, _, err = audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, To: before, Limit: 50})
	if err != nil || len(rows) != 0 {
		t.Fatalf("to in the past: rows=%d err=%v", len(rows), err)
	}

	var seen []string
	cursor := ""
	for pages := 0; pages < 5; pages++ {
		page, next, err := audit.List(context.Background(), env.DB, c, audit.Filter{TenantWide: true, Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatalf("page %d: %v", pages, err)
		}
		for _, r := range page {
			seen = append(seen, r.Action)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != 3 || seen[0] != "a.3" || seen[2] != "a.1" {
		t.Fatalf("paged order = %v, want newest first across pages", seen)
	}
}

func TestAudit_AC6_ListRejectsAForeignCursor(t *testing.T) {
	env := dbtest.New(t)
	_, _, err := audit.List(context.Background(), env.DB, caller("t1", "u"), audit.Filter{TenantWide: true, Limit: 5, Cursor: "!!"})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusBadRequest {
		t.Fatalf("err = %v, want 400", err)
	}
}

func TestAudit_AC3_ListNeverCrossesTenants(t *testing.T) {
	env := dbtest.New(t)
	t1, t2 := caller("t1", "u-admin"), caller("t2", "u-t2")
	record(t, env, t1, "p-hos", "t1.action", nil)
	record(t, env, t2, "p-other", "t2.action", nil)

	rows, _, err := audit.List(context.Background(), env.DB, t2, audit.Filter{TenantWide: true, Limit: 50})
	if err != nil || len(rows) != 1 || rows[0].Action != "t2.action" {
		t.Fatalf("t2 sees %+v err=%v", rows, err)
	}
}
