//go:build integration

package inventory_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const fixtureRoot = "../../../fixtures/qa"

var fixtureSystems = []string{"web-app", "api-service", "go-service", "logger-service", "voice-mock", "python-service"}

func TestInventoryIntegration_AC5_FullIndexOfTheSixFixturesUnder30Seconds(t *testing.T) {
	for _, s := range fixtureSystems {
		if _, err := os.Stat(fixtureRoot + "/" + s); err != nil {
			t.Fatalf("fixture %s missing: %v", s, err)
		}
	}
	r := newRig(t, inventory.Config{Source: inventory.FromFS(os.DirFS(fixtureRoot))})
	start := time.Now()
	res, err := r.b.Build(context.Background(), project, "fixtures", nil)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Fatalf("full index took %v, want < 30 s", took)
	}
	t.Logf("indexed %d tests in %d files in %v", len(res.Index.Entries), len(filesOf(res.Index)), time.Since(start))

	perSystem := map[string]int{}
	for _, e := range res.Index.Entries {
		perSystem[strings.SplitN(e.File, "/", 2)[0]]++
	}
	for _, s := range []string{"web-app", "api-service", "go-service", "logger-service", "voice-mock", "python-service"} {
		if perSystem[s] == 0 {
			t.Errorf("fixture %s produced no entries: %v", s, perSystem)
		}
	}

	svc := byName(t, res.Index, "go-service/service_test.go", "TestService_AC1_OrderIsStored")
	if svc.Framework != inventory.FrameworkGoTest || len(svc.ACRefs) != 1 || svc.ACRefs[0] != "AC-1" {
		t.Errorf("go-service AC-1 entry = %+v", svc)
	}
	py := byName(t, res.Index, "python-service/tests/test_pricing.py", "test_ac1_gold_tier_gets_ten_percent_off")
	if py.Framework != inventory.FrameworkPytest || len(py.ACRefs) != 1 || py.ACRefs[0] != "AC-1" {
		t.Errorf("python AC-1 entry = %+v", py)
	}
	web := byName(t, res.Index, "web-app/src/app.test.jsx", "web-app routes > @ac AC-2 /settings renders the retry field with default 30")
	if web.Framework != inventory.FrameworkVitest || web.Kind != inventory.KindUnit || len(web.ACRefs) != 1 || web.ACRefs[0] != "AC-2" {
		t.Errorf("web-app AC-2 entry = %+v", web)
	}
	api := byName(t, res.Index, "api-service/test/app.test.js", "@ac AC-1 GET /orders/:id returns the order with a numeric total")
	if api.Framework != inventory.FrameworkNodeTest || len(api.ACRefs) != 1 {
		t.Errorf("api-service AC-1 entry = %+v", api)
	}
	if rows := r.store.Rows(project.ID); len(rows) != len(filesOf(res.Index)) {
		t.Errorf("rows = %d, files = %d", len(rows), len(filesOf(res.Index)))
	}

	started := time.Now()
	again, err := r.b.Build(context.Background(), project, "fixtures-2", []string{"go-service/service_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took > 5*time.Second || again.Stats.Parsed != 1 {
		t.Errorf("incremental rebuild took %v and parsed %d files, want < 5 s and 1", took, again.Stats.Parsed)
	}
}

func TestInventoryIntegration_AC1_GormStoreUpsertsByPathAndKeepsLinks(t *testing.T) {
	env := dbtest.New(t)
	st := inventory.NewGormStore(env.DB)
	ctx := context.Background()
	seen := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)

	rows := []inventory.FileRow{
		{Path: "svc/a_test.go", Kind: inventory.KindUnit, FlakeScore: 0.1, LastSeenAt: seen, ACs: []inventory.ACLink{{ACID: "AC-1", TicketRef: "FQA-1"}}},
		{Path: "svc/test/redis/b_test.go", Kind: inventory.KindIntegration, LastSeenAt: seen},
	}
	if err := st.Upsert(ctx, dbtest.ProjectHOS, rows); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	var firstIDs map[string]string
	env.Admin(func(tx *gorm.DB) {
		firstIDs = fileIDs(t, tx)
	})
	if len(firstIDs) != 2 {
		t.Fatalf("rows after the first upsert: %v", firstIDs)
	}

	rows[0].Kind, rows[0].FlakeScore = inventory.KindAPI, 0.4
	rows[0].ACs = []inventory.ACLink{{ACID: "AC-1", TicketRef: "FQA-1"}, {ACID: "AC-2", TicketRef: "FQA-1"}}
	if err := st.Upsert(ctx, dbtest.ProjectHOS, rows); err != nil {
		t.Fatalf("second Upsert: %v", err)
	}
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Exec("INSERT INTO qa_inventory_ac_map (file_id, ac_id, ticket_ref) VALUES (?, 'AC-9', 'FQA-MANUAL')", firstIDs["svc/a_test.go"]).Error; err != nil {
			t.Fatal(err)
		}
		second := fileIDs(t, tx)
		for p, id := range firstIDs {
			if second[p] != id {
				t.Errorf("%s changed id from %s to %s: an upsert must keep the row", p, id, second[p])
			}
		}
		var f models.InventoryFile
		if err := tx.Where("project_id = ? AND path = ?", dbtest.ProjectHOS, "svc/a_test.go").Take(&f).Error; err != nil {
			t.Fatal(err)
		}
		if *f.Kind != "api" || *f.FlakeScore != float32(0.4) || !f.LastSeenAt.Equal(seen) {
			t.Errorf("row after update = kind %s flake %v seen %v", *f.Kind, *f.FlakeScore, f.LastSeenAt)
		}
		var n int64
		tx.Model(&models.InventoryACMap{}).Where("file_id = ?", firstIDs["svc/a_test.go"]).Count(&n)
		if n != 3 {
			t.Errorf("ac map rows = %d, want AC-1, AC-2 and the manual AC-9", n)
		}
	})

	if err := st.Upsert(ctx, dbtest.ProjectHOS, rows); err != nil {
		t.Fatalf("third Upsert (idempotent): %v", err)
	}
	if err := st.Remove(ctx, dbtest.ProjectHOS, []string{"svc/a_test.go"}); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	env.Admin(func(tx *gorm.DB) {
		if left := fileIDs(t, tx); len(left) != 1 || left["svc/test/redis/b_test.go"] == "" {
			t.Errorf("rows after Remove = %v", left)
		}
		var n int64
		tx.Model(&models.InventoryACMap{}).Where("file_id = ?", firstIDs["svc/a_test.go"]).Count(&n)
		if n != 0 {
			t.Errorf("ac map rows of the removed file = %d", n)
		}
	})
}

func fileIDs(t *testing.T, tx *gorm.DB) map[string]string {
	t.Helper()
	var rows []models.InventoryFile
	if err := tx.Where("project_id = ? AND path LIKE 'svc/%'", dbtest.ProjectHOS).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Path] = r.ID
	}
	return out
}

func TestInventoryIntegration_AC4_GormArtifactListerReadsTheLatestJUnitRuns(t *testing.T) {
	env := dbtest.New(t)
	ctx := context.Background()
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	store := fakes.NewObjectStore()
	env.Admin(func(tx *gorm.DB) {
		for i := 0; i < 4; i++ {
			run := models.Run{ID: fmt.Sprintf("r-inv-%d", i), ProjectID: dbtest.ProjectHOS, TicketRef: "FQA-INV", Pass: i + 1, Mode: "fresh", Status: "pass", Trigger: "manual", StartedAt: start.Add(time.Duration(i) * time.Hour)}
			if err := tx.Create(&run).Error; err != nil {
				t.Fatal(err)
			}
			key := fmt.Sprintf("qa/t/p/%s/junit.xml", run.ID)
			kind := "junit"
			if i == 1 {
				kind = "log"
			}
			if err := tx.Create(&models.Artifact{ID: fmt.Sprintf("a-inv-%d", i), RunID: run.ID, Kind: kind, ObjectKey: key}).Error; err != nil {
				t.Fatal(err)
			}
			doc := junitRun(i%2 == 0)
			if _, err := store.Put(ctx, key, strings.NewReader(doc), int64(len(doc)), "application/xml"); err != nil {
				t.Fatal(err)
			}
		}
	})
	h := inventory.ArtifactHistory{Lister: inventory.GormArtifactLister{DB: env.DB}, Store: store}
	runs, err := h.Recent(ctx, dbtest.ProjectHOS, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].RunID != "r-inv-3" || runs[1].RunID != "r-inv-2" {
		t.Fatalf("recent junit runs = %+v, want the two newest runs that stored a junit artifact, newest first", runs)
	}
}
