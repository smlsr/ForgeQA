//go:build integration

package auth_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

func claimsFor(tenant, subject string) common.Claims {
	return common.Claims{TenantID: tenant, Subject: subject, Roles: []common.Role{common.RoleQa}}
}

func TestDBStore_IdempotencyRoundTripAndTenantIsolation(t *testing.T) {
	env := dbtest.New(t)
	store := auth.NewDBIdempotencyStore(env.DB)
	t1 := auth.WithClaims(context.Background(), claimsFor("t1", "u-qa"))
	t2 := auth.WithClaims(context.Background(), claimsFor("t2", "u-t2"))

	if _, found, err := store.Get(t1, "p-hos", "k"); err != nil || found {
		t.Fatalf("empty store: found=%v err=%v", found, err)
	}
	entry := auth.IdempotencyEntry{BodySHA: "sha-1", Status: 201, Header: map[string]string{"Content-Type": "application/json", "Location": "/v1/x/1"}, Body: []byte(`{"id":"1"}`)}
	if err := store.Put(t1, "p-hos", "k", entry); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.Get(t1, "p-hos", "k")
	if err != nil || !found {
		t.Fatalf("after Put: found=%v err=%v", found, err)
	}
	if got.BodySHA != "sha-1" || got.Status != 201 || string(got.Body) != `{"id":"1"}` || got.Header["Location"] != "/v1/x/1" {
		t.Errorf("round trip lost data: %+v", got)
	}

	// A second Put under the same live key keeps the first response.
	if err := store.Put(t1, "p-hos", "k", auth.IdempotencyEntry{BodySHA: "sha-2", Status: 200, Body: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := store.Get(t1, "p-hos", "k"); got.BodySHA != "sha-1" {
		t.Errorf("a live key was overwritten: %+v", got)
	}

	// Another tenant cannot see the row, and cannot write into a project it does not own.
	if _, found, _ := store.Get(t2, "p-hos", "k"); found {
		t.Error("tenant t2 read a key of tenant t1")
	}
	if err := store.Put(t2, "p-hos", "k2", entry); err == nil {
		t.Error("tenant t2 stored a key in a project of t1")
	}
}

func TestDBStore_IdempotencyKeysExpireAfter24HoursAndAreReplaced(t *testing.T) {
	env := dbtest.New(t)
	store := auth.NewDBIdempotencyStore(env.DB)
	ctx := auth.WithClaims(context.Background(), claimsFor("t1", "u-qa"))

	if err := store.Put(ctx, "p-hos", "old", auth.IdempotencyEntry{BodySHA: "sha-old", Status: 201, Body: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Exec("UPDATE qa_idempotency_keys SET created_at = now() - interval '25 hours' WHERE key = 'old'").Error; err != nil {
			t.Fatal(err)
		}
	})
	if _, found, _ := store.Get(ctx, "p-hos", "old"); found {
		t.Fatal("a 25 hour old key is still live")
	}
	if err := store.Put(ctx, "p-hos", "old", auth.IdempotencyEntry{BodySHA: "sha-new", Status: 202, Body: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	got, found, _ := store.Get(ctx, "p-hos", "old")
	if !found || got.BodySHA != "sha-new" || got.Status != 202 || time.Since(got.CreatedAt) > time.Minute {
		t.Errorf("expired key was not replaced: %+v found=%v", got, found)
	}
	if _, _, err := store.Get(context.Background(), "p-hos", "old"); err == nil {
		t.Error("a store call without claims must fail")
	}
}

func TestDBStore_DirectoryLooksUpAnyTenantAndChecksMembership(t *testing.T) {
	env := dbtest.New(t)
	dir := auth.NewDBDirectory(env.DB)
	ctx := context.Background()

	info, found, err := dir.LookupProject(ctx, "p-other")
	if err != nil || !found || info.TenantID != "t2" {
		t.Fatalf("p-other: %+v found=%v err=%v", info, found, err)
	}
	if _, found, err := dir.LookupProject(ctx, "p-missing"); err != nil || found {
		t.Fatalf("a missing project: found=%v err=%v", found, err)
	}

	claims := claimsFor("t1", "u-member")
	if ok, err := dir.IsMember(ctx, claims, "p-hos"); err != nil || ok {
		t.Fatalf("before the row: member=%v err=%v", ok, err)
	}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Create(&models.ProjectMember{ID: "pm-1", ProjectID: "p-hos", Subject: "u-member", Role: "qa"}).Error; err != nil {
			t.Fatal(err)
		}
	})
	if ok, err := dir.IsMember(ctx, claims, "p-hos"); err != nil || !ok {
		t.Fatalf("after the row: member=%v err=%v", ok, err)
	}
	if ok, _ := dir.IsMember(ctx, claimsFor("t2", "u-member"), "p-hos"); ok {
		t.Error("tenant t2 sees the membership of tenant t1")
	}
}

func TestDBStore_AuditorWritesTheDeniedAction(t *testing.T) {
	env := dbtest.New(t)
	aud := auth.NewDBAuditor(env.DB)
	err := aud.Record(context.Background(), auth.AuditEvent{
		TenantID: "t1", ProjectID: "p-hos", Actor: "u-view", Action: auth.ActionDenied,
		Payload: map[string]any{"action": "POST /v1/runs", "reason": "role_not_allowed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var rows []models.Audit
	if err := env.WithTenant(context.Background(), claimsFor("t1", "u-view"), func(tx *gorm.DB) error {
		return tx.Where("actor = ?", "u-view").Find(&rows).Error
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Action != "auth.denied" || rows[0].ProjectID == nil || *rows[0].ProjectID != "p-hos" || len(rows[0].Payload) == 0 {
		t.Fatalf("audit rows = %+v", rows)
	}
	var other []models.Audit
	_ = env.WithTenant(context.Background(), claimsFor("t2", "u"), func(tx *gorm.DB) error {
		return tx.Where("actor = ?", "u-view").Find(&other).Error
	})
	if len(other) != 0 {
		t.Error("tenant t2 reads the audit of tenant t1")
	}
}

func TestDBStore_ChainOverPostgres(t *testing.T) {
	env := dbtest.New(t)
	dir, store := auth.NewDBDirectory(env.DB), auth.NewDBIdempotencyStore(env.DB)
	g := newRig(t, func(c *rigConfig) { c.dir = dir; c.store = store })

	post := func(body string) *http.Response {
		rec := g.do("POST", "/v1/runs", body, bearer(authtest.TokenT1QA), header("X-Forge-Project", authtest.ProjectHOS), header("Idempotency-Key", "k-pg"))
		return rec.Result()
	}
	first, second := post(`{"a":1}`), post(`{"a":1}`)
	if first.StatusCode != 201 || second.StatusCode != 201 || second.Header.Get("Idempotent-Replayed") != "true" || g.creates.Load() != 1 {
		t.Fatalf("replay over postgres: %d %d replayed=%q runs=%d", first.StatusCode, second.StatusCode, second.Header.Get("Idempotent-Replayed"), g.creates.Load())
	}
	if rec := g.do("GET", "/v1/projects/p-other/runs", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusNotFound {
		t.Errorf("a foreign project over postgres: %d", rec.Code)
	}
	if rec := g.do("GET", "/v1/projects/p-loom/runs", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusForbidden {
		t.Errorf("a project outside the token over postgres: %d", rec.Code)
	}
}
