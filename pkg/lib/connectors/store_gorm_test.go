//go:build integration

package connectors_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestConnectors_AC5_GormStoreReadsRowsAndStoresProbeUnderRLS(t *testing.T) {
	e := dbtest.New(t)
	e.Admin(func(tx *gorm.DB) {
		rows := []models.Connector{
			{ID: "c-gorm-1", ProjectID: dbtest.ProjectHOS, Kind: connectors.KindMockTracker, Name: "mock", SecretRef: "store:t", Config: []byte(`{}`), Enabled: true},
			{ID: "c-gorm-2", ProjectID: dbtest.ProjectHOS, Kind: "jira_cloud", Name: "jira", SecretRef: "store:j", Config: []byte(`{}`), Enabled: false},
			{ID: "c-gorm-3", ProjectID: dbtest.ProjectLoom, Kind: connectors.KindMockScm, Name: "other", SecretRef: "", Config: []byte(`{}`), Enabled: true},
		}
		for _, r := range rows {
			if err := tx.Create(&r).Error; err != nil {
				t.Fatal(err)
			}
		}
	})
	ctx := context.Background()
	store := connectors.NewGormStore(e.DB)

	got, err := store.Connectors(ctx, dbtest.ProjectHOS)
	if err != nil {
		t.Fatalf("Connectors: %v", err)
	}
	if len(got) != 2 || got[0].ID != "c-gorm-1" || !got[0].Enabled || got[1].ID != "c-gorm-2" || got[1].Enabled {
		t.Fatalf("rows = %+v, want c-gorm-1 (enabled) and c-gorm-2 (disabled) of p-hos only", got)
	}

	vault := fakes.NewSecretResolver().Set("store:t", "value-1234")
	reg := connectors.NewRegistry(store, vault)
	mt := connectors.NewMockTracker()
	connectors.RegisterMocks(reg, mt, nil)
	res, err := reg.ForProject(ctx, dbtest.ProjectHOS)
	if err != nil || res.Tracker != ports.Tracker(mt) || len(res.Skipped) != 0 {
		t.Fatalf("ForProject over GORM = %+v, %v", res, err)
	}

	p, err := reg.Probe(ctx, dbtest.ProjectHOS, "c-gorm-1")
	if err != nil || !p.OK {
		t.Fatalf("Probe = %+v, %v", p, err)
	}
	one, err := store.Connector(ctx, dbtest.ProjectHOS, "c-gorm-1")
	if err != nil {
		t.Fatal(err)
	}
	if one.LastProbeOK == nil || !*one.LastProbeOK || one.LastProbeAt == nil || time.Since(*one.LastProbeAt) > time.Minute {
		t.Errorf("stored probe = %v at %v", one.LastProbeOK, one.LastProbeAt)
	}

	if _, err := store.Connector(ctx, dbtest.ProjectHOS, "c-gorm-3"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a row of another project: err = %v, want ErrNotFound", err)
	}
	if err := store.SaveProbe(ctx, dbtest.ProjectHOS, "c-gorm-3", true, time.Now()); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("SaveProbe on another project's row: err = %v, want ErrNotFound", err)
	}
	if _, err := store.Connectors(ctx, "p-unknown"); err == nil {
		t.Error("an unknown project must fail")
	}
}
