package audit_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

func ctxFor(tenant, subject, project string) context.Context {
	ctx := auth.WithClaims(context.Background(), common.Claims{TenantID: tenant, Subject: subject})
	if project != "" {
		ctx = auth.WithProject(ctx, project)
	}
	return ctx
}

func TestAudit_AC1_RecordTakesTenantActorAndProjectFromTheContext(t *testing.T) {
	log := &audit.MemoryLog{}
	ctx := audit.WithSink(ctxFor("t1", "u-admin", "p-hos"), log)
	if err := audit.Record(ctx, "project.created", map[string]any{"key": "DEMO"}); err != nil {
		t.Fatal(err)
	}
	got := log.All()
	if len(got) != 1 {
		t.Fatalf("entries = %d, want 1", len(got))
	}
	e := got[0]
	if e.TenantID != "t1" || e.Actor != "u-admin" || e.ProjectID != "p-hos" || e.Action != "project.created" || e.Payload["key"] != "DEMO" {
		t.Errorf("entry = %+v", e)
	}
	if e.ID == "" || e.CreatedAt.IsZero() || e.CreatedAt.Location() != time.UTC {
		t.Errorf("id/createdAt not set: %+v", e)
	}
}

func TestAudit_AC1_ForProjectOverridesTheRequestProject(t *testing.T) {
	log := &audit.MemoryLog{}
	ctx := audit.WithSink(ctxFor("t1", "u", ""), log)
	if err := audit.Record(ctx, "project.created", nil, audit.ForProject("p-new")); err != nil {
		t.Fatal(err)
	}
	if got := log.All(); len(got) != 1 || got[0].ProjectID != "p-new" {
		t.Errorf("entries = %+v", got)
	}
}

func TestAudit_AC6_PayloadIsRedactedAndNotAliased(t *testing.T) {
	log := &audit.MemoryLog{}
	ctx := audit.WithSink(ctxFor("t1", "u", ""), log)
	payload := map[string]any{
		"name":     "ok",
		"password": "hunter2",
		"nested":   map[string]any{"apiToken": "abc", "note": "Bearer abcdefghijklmnopqrstuvwxyz0123456789"},
	}
	if err := audit.Record(ctx, "x.changed", payload); err != nil {
		t.Fatal(err)
	}
	e := log.All()[0]
	if e.Payload["name"] != "ok" || e.Payload["password"] == "hunter2" {
		t.Errorf("password not masked: %v", e.Payload)
	}
	nested, _ := e.Payload["nested"].(map[string]any)
	if nested["apiToken"] == "abc" || strings.Contains(nested["note"].(string), "abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("nested secrets not masked: %v", nested)
	}
	payload["name"] = "changed after the call"
	if log.All()[0].Payload["name"] != "ok" {
		t.Error("the stored payload aliases the caller's map")
	}
}

func TestAudit_AC6_RecordFailsLoudlyWithoutASinkClaimsOrAction(t *testing.T) {
	previous := audit.SetDefault(nil)
	defer audit.SetDefault(previous)

	if err := audit.Record(ctxFor("t1", "u", ""), "a.b", nil); !errors.Is(err, audit.ErrNoSink) {
		t.Errorf("no sink: %v", err)
	}
	if err := audit.Record(audit.WithSink(context.Background(), &audit.MemoryLog{}), "a.b", nil); !errors.Is(err, audit.ErrNoClaims) {
		t.Errorf("no claims: %v", err)
	}
	if err := audit.Record(audit.WithSink(ctxFor("t1", "u", ""), &audit.MemoryLog{}), "", nil); !errors.Is(err, audit.ErrEmptyAction) {
		t.Errorf("empty action: %v", err)
	}
}

func TestAudit_AC6_ContextSinkBeatsTheDefault(t *testing.T) {
	def, ctxLog := &audit.MemoryLog{}, &audit.MemoryLog{}
	previous := audit.SetDefault(def)
	defer audit.SetDefault(previous)

	if err := audit.Record(ctxFor("t1", "u", ""), "a.b", nil); err != nil {
		t.Fatal(err)
	}
	if err := audit.Record(audit.WithSink(ctxFor("t1", "u", ""), ctxLog), "a.c", nil); err != nil {
		t.Fatal(err)
	}
	if len(def.All()) != 1 || def.All()[0].Action != "a.b" || len(ctxLog.All()) != 1 || ctxLog.All()[0].Action != "a.c" {
		t.Errorf("default=%+v ctx=%+v", def.All(), ctxLog.All())
	}
}

func TestAudit_AC5_MemoryLogFiltersByTenantProjectActorActionAndTime(t *testing.T) {
	log := &audit.MemoryLog{}
	base := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	rows := []audit.Entry{
		{ID: "01", TenantID: "t1", ProjectID: "p-hos", Actor: "a", Action: "x.one", CreatedAt: base},
		{ID: "02", TenantID: "t1", ProjectID: "p-loom", Actor: "b", Action: "x.two", CreatedAt: base.Add(time.Hour)},
		{ID: "03", TenantID: "t1", Actor: "a", Action: "x.one", CreatedAt: base.Add(2 * time.Hour)},
		{ID: "04", TenantID: "t2", ProjectID: "p-other", Actor: "c", Action: "x.one", CreatedAt: base},
	}
	for _, r := range rows {
		_ = log.Insert(context.Background(), r)
	}
	ids := func(f audit.Filter, tenant string) string {
		got, err := log.List(context.Background(), tenant, f)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, e := range got {
			b.WriteString(e.ID)
		}
		return b.String()
	}
	cases := []struct {
		name   string
		f      audit.Filter
		tenant string
		want   string
	}{
		{"tenant wide sees every row of the tenant", audit.Filter{TenantWide: true}, "t1", "010203"},
		{"another tenant sees only its own", audit.Filter{TenantWide: true}, "t2", "04"},
		{"project scope hides tenant level rows", audit.Filter{ProjectIDs: []string{"p-hos", "p-loom"}}, "t1", "0102"},
		{"no scope sees nothing", audit.Filter{}, "t1", ""},
		{"actor", audit.Filter{TenantWide: true, Actor: "a"}, "t1", "0103"},
		{"action", audit.Filter{TenantWide: true, Action: "x.two"}, "t1", "02"},
		{"from is inclusive", audit.Filter{TenantWide: true, From: base.Add(time.Hour)}, "t1", "0203"},
		{"to is exclusive", audit.Filter{TenantWide: true, To: base.Add(time.Hour)}, "t1", "01"},
		{"cursor", audit.Filter{TenantWide: true, Cursor: "01"}, "t1", "0203"},
		{"limit returns one extra row for the next page", audit.Filter{TenantWide: true, Limit: 1}, "t1", "0102"},
	}
	for _, tc := range cases {
		if got := ids(tc.f, tc.tenant); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
