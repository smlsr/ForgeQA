//go:build integration

package vault_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/vault"
)

type dbRig struct {
	env *dbtest.Env
	v   *vault.Vault
	ctx context.Context
	key []byte
}

func newDBRig(t *testing.T) *dbRig {
	t.Helper()
	env := dbtest.New(t)
	key := newKey(t)
	v, err := vault.New(vault.Config{Store: vault.NewDBStore(env.DB), Key: key})
	if err != nil {
		t.Fatal(err)
	}
	return &dbRig{env: env, v: v, ctx: vault.WithProject(context.Background(), dbtest.ProjectHOS), key: key}
}

func TestDBStore_AC1_RowHoldsCiphertextAndResolveReturnsThePlaintext(t *testing.T) {
	r := newDBRig(t)
	entry, err := r.v.Store(r.ctx, dbtest.ProjectHOS, "jira", "s3cr3t")
	if err != nil || entry.Name != "jira" || entry.CreatedAt.IsZero() {
		t.Fatalf("Store = %+v, %v", entry, err)
	}
	r.env.Admin(func(tx *gorm.DB) {
		var row struct {
			Ciphertext []byte
			Nonce      []byte
			KeyVersion int
		}
		if err := tx.Raw(`SELECT ciphertext, nonce, key_version FROM qa_secret_values WHERE project_id = ? AND name = ?`, dbtest.ProjectHOS, "jira").Scan(&row).Error; err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(row.Ciphertext, []byte("s3cr3t")) || len(row.Nonce) != 12 || row.KeyVersion != 1 {
			t.Fatalf("row = %x / %x / v%d", row.Ciphertext, row.Nonce, row.KeyVersion)
		}
		var ref string
		if err := tx.Raw(`SELECT vault_key FROM qa_secret_refs WHERE project_id = ? AND name = ?`, dbtest.ProjectHOS, "jira").Scan(&ref).Error; err != nil || ref != "store:jira" {
			t.Fatalf("qa_secret_refs vault_key = %q, %v", ref, err)
		}
	})
	if got, err := r.v.Resolve(r.ctx, "store:jira"); err != nil || got != "s3cr3t" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if _, err := r.v.Store(r.ctx, dbtest.ProjectHOS, "jira", "replaced"); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	items, err := r.v.List(r.ctx, dbtest.ProjectHOS)
	if err != nil || len(items) != 1 {
		t.Fatalf("List = %+v, %v", items, err)
	}
}

func TestDBStore_AC1_AnotherTenantNeverSeesTheSecret(t *testing.T) {
	r := newDBRig(t)
	if _, err := r.v.Store(r.ctx, dbtest.ProjectHOS, "jira", "tenant-one-secret"); err != nil {
		t.Fatal(err)
	}
	other := vault.WithProject(context.Background(), dbtest.ProjectOther)
	if _, err := r.v.Resolve(other, "store:jira"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Resolve in a project of tenant two = %v, want ErrNotFound", err)
	}
	var n int64
	err := r.env.WithTenant(context.Background(), dbtest.Claims(dbtest.TenantTwo, ""), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM qa_secret_values`).Scan(&n).Error
	})
	if err != nil || n != 0 {
		t.Fatalf("tenant two sees %d rows, %v", n, err)
	}
}

func TestDBStore_AC3_DeleteIsRefusedWhileAConnectorOrNotificationUsesTheSecret(t *testing.T) {
	r := newDBRig(t)
	if _, err := r.v.Store(r.ctx, dbtest.ProjectHOS, "jira", "guarded-by-db"); err != nil {
		t.Fatal(err)
	}
	r.env.Admin(func(tx *gorm.DB) {
		if err := tx.Exec(`INSERT INTO qa_connectors (id, project_id, kind, name, secret_ref) VALUES ('c-1', ?, 'tracker', 'jira-prod', 'store:jira')`, dbtest.ProjectHOS).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Exec(`INSERT INTO qa_notifications (id, project_id, channel, event, target_ref) VALUES ('n-1', ?, 'slack', 'run.failed', 'jira')`, dbtest.ProjectHOS).Error; err != nil {
			t.Fatal(err)
		}
	})
	err := r.v.Delete(r.ctx, dbtest.ProjectHOS, "jira")
	var inUse *vault.InUseError
	if !errors.As(err, &inUse) || !strings.Contains(err.Error(), "connector jira-prod") || !strings.Contains(err.Error(), "notification slack/run.failed") {
		t.Fatalf("Delete = %v, want an InUseError naming the connector and the notification", err)
	}
	if got, err := r.v.Resolve(r.ctx, "store:jira"); err != nil || got != "guarded-by-db" {
		t.Fatalf("secret did not survive a refused delete: %q, %v", got, err)
	}
	r.env.Admin(func(tx *gorm.DB) {
		if err := tx.Exec(`DELETE FROM qa_connectors WHERE id = 'c-1'`).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Exec(`DELETE FROM qa_notifications WHERE id = 'n-1'`).Error; err != nil {
			t.Fatal(err)
		}
	})
	if err := r.v.Delete(r.ctx, dbtest.ProjectHOS, "jira"); err != nil {
		t.Fatalf("Delete after the references are gone = %v", err)
	}
	if err := r.v.Delete(r.ctx, dbtest.ProjectHOS, "jira"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("second Delete = %v, want ErrNotFound", err)
	}
	r.env.Admin(func(tx *gorm.DB) {
		var n int64
		if err := tx.Raw(`SELECT count(*) FROM qa_secret_refs WHERE project_id = ? AND name = 'jira'`, dbtest.ProjectHOS).Scan(&n).Error; err != nil || n != 0 {
			t.Fatalf("qa_secret_refs row left behind: %d, %v", n, err)
		}
	})
}

func TestDBStore_AC4_RotateRewritesEveryRowInOneTransaction(t *testing.T) {
	r := newDBRig(t)
	for project, names := range map[string][]string{dbtest.ProjectHOS: {"jira", "github"}, dbtest.ProjectOther: {"slack"}} {
		for _, n := range names {
			if _, err := r.v.Store(vault.WithProject(context.Background(), project), project, n, "value-of-"+n); err != nil {
				t.Fatal(err)
			}
		}
	}
	newK := newKey(t)
	r.env.Admin(func(tx *gorm.DB) {
		owner, err := vault.New(vault.Config{Store: vault.NewDBStore(db.FromGorm(tx)), Key: r.key})
		if err != nil {
			t.Fatal(err)
		}
		rows, version, err := owner.Rotate(context.Background(), newK)
		if err != nil || rows != 3 || version != 2 {
			t.Fatalf("Rotate = %d, %d, %v; want 3, 2, nil", rows, version, err)
		}
	})
	fresh, err := vault.New(vault.Config{Store: vault.NewDBStore(r.env.DB), Key: newK, KeyVersion: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"jira", "github"} {
		if got, err := fresh.Resolve(r.ctx, "store:"+n); err != nil || got != "value-of-"+n {
			t.Fatalf("Resolve(%s) = %q, %v", n, got, err)
		}
	}
	if _, err := r.v.Resolve(r.ctx, "store:jira"); !errors.Is(err, vault.ErrDecrypt) {
		t.Fatalf("old key after rotate = %v, want ErrDecrypt", err)
	}
	if err := fresh.Check(r.ctx); err != nil {
		t.Fatalf("Check = %v", err)
	}
}
