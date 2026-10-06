//go:build integration

package db_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
)

var ctx = context.Background()

func projectIDs(t *testing.T, e *dbtest.Env, claims common.Claims) []string {
	t.Helper()
	var ids []string
	err := e.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Model(&models.Project{}).Order("id").Pluck("id", &ids).Error
	})
	if err != nil {
		t.Fatalf("WithTenant(%s): %v", claims.TenantID, err)
	}
	return ids
}

func addRun(t *testing.T, e *dbtest.Env, id, project string) {
	t.Helper()
	e.Admin(func(tx *gorm.DB) {
		run := models.Run{ID: id, ProjectID: project, TicketRef: "TOP-1", Pass: 1, Mode: "full", Status: "queued", Trigger: "manual"}
		if err := tx.Create(&run).Error; err != nil {
			t.Fatalf("seed run %s: %v", id, err)
		}
	})
}

func countRuns(t *testing.T, e *dbtest.Env, claims common.Claims) int64 {
	t.Helper()
	var n int64
	err := e.WithTenant(ctx, claims, func(tx *gorm.DB) error { return tx.Model(&models.Run{}).Count(&n).Error })
	if err != nil {
		t.Fatalf("count runs: %v", err)
	}
	return n
}

func TestIsolation_AC1_ATenantSeesOnlyItsOwnProjects(t *testing.T) {
	e := dbtest.New(t)

	one := projectIDs(t, e, dbtest.Claims(dbtest.TenantOne, ""))
	if want := []string{dbtest.ProjectHOS, dbtest.ProjectLoom}; !reflect.DeepEqual(one, want) {
		t.Errorf("tenant t1 sees %v, want %v (p-hos visible, p-other not)", one, want)
	}
	two := projectIDs(t, e, dbtest.Claims(dbtest.TenantTwo, ""))
	if want := []string{dbtest.ProjectOther}; !reflect.DeepEqual(two, want) {
		t.Errorf("tenant t2 sees %v, want only %v", two, want)
	}
}

func TestIsolation_AC2_SubTenantFiltersByTheProjectsSubTenant(t *testing.T) {
	e := dbtest.New(t)
	addRun(t, e, "run-sub", dbtest.ProjectHOS)
	sub := dbtest.Claims(dbtest.TenantOne, "sub-x")

	if n := countRuns(t, e, sub); n != 1 {
		t.Errorf("project with subtenant_id NULL: sub-x sees %d runs, want 1", n)
	}

	setSubTenant := func(v *string) {
		e.Admin(func(tx *gorm.DB) {
			if err := tx.Model(&models.Project{}).Where("id = ?", dbtest.ProjectHOS).Update("subtenant_id", v).Error; err != nil {
				t.Fatal(err)
			}
		})
	}
	other := "sub-y"
	setSubTenant(&other)
	if n := countRuns(t, e, sub); n != 0 {
		t.Errorf("project with subtenant_id sub-y: sub-x sees %d runs, want 0", n)
	}
	if n := countRuns(t, e, dbtest.Claims(dbtest.TenantOne, "sub-y")); n != 1 {
		t.Errorf("sub-y sees %d runs of its own project, want 1", n)
	}
	if n := countRuns(t, e, dbtest.Claims(dbtest.TenantOne, "")); n != 1 {
		t.Errorf("the whole tenant (no sub-tenant) sees %d runs, want 1", n)
	}
	if got := projectIDs(t, e, sub); !reflect.DeepEqual(got, []string{dbtest.ProjectLoom}) {
		t.Errorf("sub-x sees projects %v, want only p-loom", got)
	}
}

func TestRLS_AC5_ChildRowsFollowTheirParentsProject(t *testing.T) {
	e := dbtest.New(t)
	addRun(t, e, "run-hos", dbtest.ProjectHOS)
	e.Admin(func(tx *gorm.DB) {
		for _, row := range []any{
			&models.StageResult{ID: "sr-1", RunID: "run-hos", Stage: "S01", Status: "ok", Output: datatypes.JSON(`{"passed":true,"score":1}`)},
			&models.RunCase{ID: "rc-1", RunID: "run-hos", ACID: "AC-1"},
			&models.Artifact{ID: "art-1", RunID: "run-hos", Kind: "log", ObjectKey: "k"},
		} {
			if err := tx.Create(row).Error; err != nil {
				t.Fatalf("seed %T: %v", row, err)
			}
		}
	})

	count := func(claims common.Claims, model any) int64 {
		var n int64
		if err := e.WithTenant(ctx, claims, func(tx *gorm.DB) error { return tx.Model(model).Count(&n).Error }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, model := range []any{&models.StageResult{}, &models.RunCase{}, &models.Artifact{}} {
		if n := count(dbtest.Claims(dbtest.TenantOne, ""), model); n != 1 {
			t.Errorf("%T: owner tenant sees %d rows, want 1", model, n)
		}
		if n := count(dbtest.Claims(dbtest.TenantTwo, ""), model); n != 0 {
			t.Errorf("%T: other tenant sees %d rows, want 0", model, n)
		}
	}
}

func TestRLS_AC5_AWriteIntoAnotherTenantIsRejected(t *testing.T) {
	e := dbtest.New(t)
	foreign := models.Run{ID: "run-x", ProjectID: dbtest.ProjectOther, TicketRef: "TOP-9", Pass: 1, Mode: "full", Status: "queued", Trigger: "manual"}
	err := e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error { return tx.Create(&foreign).Error })
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("t1 inserted a run into t2's project: err = %v", err)
	}

	addRun(t, e, "run-hos", dbtest.ProjectHOS)
	err = e.WithTenant(ctx, dbtest.Claims(dbtest.TenantTwo, ""), func(tx *gorm.DB) error {
		return tx.Create(&models.StageResult{ID: "sr-x", RunID: "run-hos", Stage: "S01", Status: "ok",
			Output: datatypes.JSON(`{"passed":true,"score":1}`)}).Error
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("t2 attached a stage result to t1's run: err = %v", err)
	}

	var updated int64
	_ = e.WithTenant(ctx, dbtest.Claims(dbtest.TenantTwo, ""), func(tx *gorm.DB) error {
		res := tx.Model(&models.Run{}).Where("id = ?", "run-hos").Update("status", "failed")
		updated = res.RowsAffected
		return res.Error
	})
	if updated != 0 {
		t.Errorf("t2 updated %d of t1's runs", updated)
	}
}

func TestRLS_AC5_NoTenantMeansNoRowsNotAnError(t *testing.T) {
	e := dbtest.New(t)
	addRun(t, e, "run-hos", dbtest.ProjectHOS)
	var projects, runs int64
	if err := e.Gorm().Model(&models.Project{}).Count(&projects).Error; err != nil {
		t.Fatalf("query without a tenant failed: %v", err)
	}
	if err := e.Gorm().Model(&models.Run{}).Count(&runs).Error; err != nil {
		t.Fatalf("query without a tenant failed: %v", err)
	}
	if projects != 0 || runs != 0 {
		t.Errorf("without a tenant: %d projects and %d runs visible, want none", projects, runs)
	}
}

func TestRLS_AC5_TenantSettingsDoNotOutliveTheCall(t *testing.T) {
	e := dbtest.New(t)
	if got := projectIDs(t, e, dbtest.Claims(dbtest.TenantOne, "")); len(got) != 2 {
		t.Fatalf("t1 sees %v", got)
	}
	var n int64
	if err := e.Gorm().Model(&models.Project{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("after WithTenant a bare query sees %d projects (err %v), want 0", n, err)
	}
}

func TestRLS_AC5_FnErrorRollsBackAndTheErrorIsReturned(t *testing.T) {
	e := dbtest.New(t)
	boom := errors.New("boom")
	err := e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		if err := tx.Create(&models.Area{ID: "a-1", ProjectID: dbtest.ProjectHOS, Slug: "checkout", Title: "Checkout", Rules: datatypes.JSON(`[]`)}).Error; err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	var n int64
	_ = e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error { return tx.Model(&models.Area{}).Count(&n).Error })
	if n != 0 {
		t.Errorf("the failed call left %d areas behind", n)
	}
}

func TestRLS_AC5_WithTenantRejectsClaimsWithoutATenant(t *testing.T) {
	e := dbtest.New(t)
	err := e.WithTenant(ctx, common.Claims{Subject: "u"}, func(*gorm.DB) error { t.Fatal("fn ran"); return nil })
	if !errors.Is(err, db.ErrNoTenant) {
		t.Errorf("err = %v, want ErrNoTenant", err)
	}
}

func TestRLS_AC5_WithSystemActsOnBehalfOfOneProject(t *testing.T) {
	e := dbtest.New(t)
	addRun(t, e, "run-hos", dbtest.ProjectHOS)
	addRun(t, e, "run-other", dbtest.ProjectOther)

	var runs []string
	var projects []string
	err := e.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		if err := tx.Model(&models.Run{}).Order("id").Pluck("id", &runs).Error; err != nil {
			return err
		}
		return tx.Model(&models.Project{}).Order("id").Pluck("id", &projects).Error
	})
	if err != nil {
		t.Fatalf("WithSystem: %v", err)
	}
	if !reflect.DeepEqual(runs, []string{"run-hos"}) {
		t.Errorf("system sees runs %v, want only the project's tenant: [run-hos]", runs)
	}
	if !reflect.DeepEqual(projects, []string{dbtest.ProjectHOS, dbtest.ProjectLoom}) {
		t.Errorf("system sees projects %v, want the tenant's projects", projects)
	}

	err = e.WithSystem(ctx, "p-missing", func(*gorm.DB) error { t.Fatal("fn ran"); return nil })
	if !errors.Is(err, db.ErrProjectNotFound) {
		t.Errorf("unknown project: err = %v, want ErrProjectNotFound", err)
	}
}

func TestRLS_AC5_WithSystemDoesNotLeaveTheProjectDoorOpen(t *testing.T) {
	e := dbtest.New(t)
	if err := e.WithSystem(ctx, dbtest.ProjectHOS, func(*gorm.DB) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := e.Gorm().Model(&models.Project{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("after WithSystem a bare query sees %d projects (err %v), want 0", n, err)
	}
	var setting string
	if err := e.Gorm().Raw("SELECT COALESCE(current_setting('app.project_id', true), '')").Scan(&setting).Error; err != nil || setting != "" {
		t.Errorf("app.project_id = %q (err %v), want empty", setting, err)
	}
}

func TestRLS_AC5_WithSystemHonoursTheProjectsSubTenant(t *testing.T) {
	e := dbtest.New(t)
	e.Admin(func(tx *gorm.DB) {
		if err := tx.Model(&models.Project{}).Where("id = ?", dbtest.ProjectHOS).Update("subtenant_id", "sub-y").Error; err != nil {
			t.Fatal(err)
		}
	})
	var projects []string
	if err := e.WithSystem(ctx, dbtest.ProjectHOS, func(tx *gorm.DB) error {
		return tx.Model(&models.Project{}).Order("id").Pluck("id", &projects).Error
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(projects, []string{dbtest.ProjectHOS, dbtest.ProjectLoom}) {
		t.Errorf("system for a sub-y project sees %v, want p-hos and p-loom", projects)
	}
}

func TestRLS_AC5_PlatformCatalogRowsAreReadableButNotWritableByTenants(t *testing.T) {
	e := dbtest.New(t)
	manifest := datatypes.JSON(`{"key":"x"}`)
	e.Admin(func(tx *gorm.DB) {
		if err := tx.Exec("INSERT INTO qa_skills (id, skill_key, version, maturity, manifest) VALUES ('sk-platform', 'platform.skill', '1', 'stable', ?)", manifest).Error; err != nil {
			t.Fatal(err)
		}
	})
	for _, tenant := range []string{dbtest.TenantOne, dbtest.TenantTwo} {
		var n int64
		_ = e.WithTenant(ctx, dbtest.Claims(tenant, ""), func(tx *gorm.DB) error {
			return tx.Model(&models.Skill{}).Where("id = ?", "sk-platform").Count(&n).Error
		})
		if n != 1 {
			t.Errorf("%s sees %d platform skills, want 1", tenant, n)
		}
	}
	err := e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Exec("INSERT INTO qa_skills (id, skill_key, version, maturity, manifest) VALUES ('sk-forged', 'forged', '1', 'stable', '{}')").Error
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Errorf("a tenant wrote a platform catalog row: err = %v", err)
	}
	err = e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		res := tx.Exec("UPDATE qa_skills SET maturity = 'broken' WHERE id = 'sk-platform'")
		if res.Error == nil && res.RowsAffected != 0 {
			t.Errorf("a tenant updated %d platform rows", res.RowsAffected)
		}
		return res.Error
	})
	if err != nil {
		t.Errorf("update of an invisible-for-write row should be a no-op, got %v", err)
	}
}

func TestRLS_AC5_MasterTablesFollowTheirOwnTenantID(t *testing.T) {
	e := dbtest.New(t)
	e.Admin(func(tx *gorm.DB) {
		for _, row := range []any{
			&models.Audit{ID: "au-1", TenantID: dbtest.TenantOne, Actor: "u", Action: "x"},
			&models.Audit{ID: "au-2", TenantID: dbtest.TenantTwo, Actor: "u", Action: "x"},
			&models.APIKey{ID: "k-1", TenantID: dbtest.TenantOne, Name: "ci", Hash: "h1"},
			&models.APIKey{ID: "k-2", TenantID: dbtest.TenantTwo, Name: "ci", Hash: "h2"},
		} {
			if err := tx.Create(row).Error; err != nil {
				t.Fatalf("seed %T: %v", row, err)
			}
		}
	})
	var audits, keys, tenants []string
	_ = e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		tx.Model(&models.Audit{}).Pluck("id", &audits)
		tx.Model(&models.APIKey{}).Pluck("id", &keys)
		return tx.Model(&models.Tenant{}).Pluck("id", &tenants).Error
	})
	if !reflect.DeepEqual(audits, []string{"au-1"}) || !reflect.DeepEqual(keys, []string{"k-1"}) || !reflect.DeepEqual(tenants, []string{dbtest.TenantOne}) {
		t.Errorf("t1 sees audits %v, keys %v, tenants %v", audits, keys, tenants)
	}
	var roles string
	e.Admin(func(tx *gorm.DB) { tx.Raw("SELECT roles::text FROM qa_api_keys WHERE id = 'k-1'").Scan(&roles) })
	if roles != `["qa"]` {
		t.Errorf("api key roles = %s, want the default [\"qa\"]", roles)
	}
}

func TestRLS_AC5_EveryTenantTableHasAForcedPolicy(t *testing.T) {
	e := dbtest.New(t)
	exempt := map[string]bool{"qa_bus_dedupe": true, "qa_schema_migrations": true}

	type tableRLS struct {
		Name     string
		Enabled  bool
		Forced   bool
		Policies int
	}
	var tables []tableRLS
	err := e.Gorm().Raw(`SELECT c.relname AS name, c.relrowsecurity AS enabled, c.relforcerowsecurity AS forced,
		(SELECT count(*) FROM pg_policies p WHERE p.schemaname = n.nspname AND p.tablename = c.relname) AS policies
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relkind = 'r' AND c.relname LIKE 'qa\_%' ORDER BY 1`).Scan(&tables).Error
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) < 57 {
		t.Fatalf("found %d qa_ tables, want at least 57", len(tables))
	}
	for _, tb := range tables {
		if exempt[tb.Name] {
			continue
		}
		if !tb.Enabled || !tb.Forced || tb.Policies == 0 {
			t.Errorf("%s: rls enabled=%v forced=%v policies=%d", tb.Name, tb.Enabled, tb.Forced, tb.Policies)
		}
	}
}

func TestRLS_AC5_TheApplicationRoleIsNotPrivileged(t *testing.T) {
	e := dbtest.New(t)
	var r struct {
		User       string
		Super      bool
		BypassRLS  bool
		CreateRole bool
	}
	err := e.Gorm().Raw(`SELECT current_user AS "user", rolsuper AS super, rolbypassrls AS bypass_rls, rolcreaterole AS create_role
		FROM pg_roles WHERE rolname = current_user`).Scan(&r).Error
	if err != nil {
		t.Fatal(err)
	}
	if r.User != dbtest.AppRole || r.Super || r.BypassRLS || r.CreateRole {
		t.Errorf("session role = %+v, want unprivileged %s", r, dbtest.AppRole)
	}
}

func TestModels_AC5_EveryModelMatchesItsTableColumns(t *testing.T) {
	e := dbtest.New(t)
	type col struct {
		Table, Name string
		Nullable    bool
	}
	var cols []col
	err := e.Gorm().Raw(`SELECT table_name AS "table", column_name AS name, is_nullable = 'YES' AS nullable
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name LIKE 'qa\_%'`).Scan(&cols).Error
	if err != nil {
		t.Fatal(err)
	}
	db := map[string]map[string]bool{}
	for _, c := range cols {
		if db[c.Table] == nil {
			db[c.Table] = map[string]bool{}
		}
		db[c.Table][c.Name] = c.Nullable
	}
	for _, m := range models.All() {
		s, err := schema.Parse(m, &syncMap, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		want, ok := db[m.TableName()]
		if !ok {
			t.Errorf("%s: table does not exist", m.TableName())
			continue
		}
		have := map[string]bool{}
		for _, f := range s.Fields {
			if f.DBName == "" {
				continue
			}
			nullable, exists := want[f.DBName]
			if !exists {
				t.Errorf("%s.%s: no such column", s.Table, f.DBName)
				continue
			}
			have[f.DBName] = true
			kind := f.FieldType.Kind()
			optional := kind == reflect.Ptr || f.FieldType == reflect.TypeOf(datatypes.JSON(nil))
			if nullable && !optional {
				t.Errorf("%s.%s is nullable in SQL but %s in Go cannot hold NULL", s.Table, f.DBName, f.FieldType)
			}
			if !nullable && kind == reflect.Ptr {
				t.Errorf("%s.%s is NOT NULL in SQL but a pointer in Go", s.Table, f.DBName)
			}
		}
		var missing []string
		for name := range want {
			if !have[name] {
				missing = append(missing, name)
			}
		}
		sort.Strings(missing)
		if len(missing) > 0 {
			t.Errorf("%s: columns without a model field: %v", s.Table, missing)
		}
	}
}

func TestModels_AC5_DatabaseDefaultsApplyToOmittedColumns(t *testing.T) {
	e := dbtest.New(t)
	e.Admin(func(tx *gorm.DB) {
		err := tx.Create(&models.Connector{ID: "c-1", ProjectID: dbtest.ProjectHOS, Kind: "jira", Name: "jira", SecretRef: "s", Enabled: true}).Error
		if err != nil {
			t.Fatal(err)
		}
		var got models.Connector
		if err := tx.First(&got, "id = ?", "c-1").Error; err != nil {
			t.Fatal(err)
		}
		if got.Mode != "webhook" || len(got.Config) == 0 || got.LastProbeOK != nil || got.LastProbeAt != nil {
			t.Errorf("connector = %+v, want database defaults and NULL probes", got)
		}
	})
}

func TestJSON_AC4_InvalidStageOutputWritesNothing(t *testing.T) {
	e := dbtest.New(t)
	addRun(t, e, "run-hos", dbtest.ProjectHOS)

	err := e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Save(&models.StageResult{ID: "sr-bad", RunID: "run-hos", Stage: "S01", Status: "ok",
			Output: datatypes.JSON(`{"passed":"nope","score":"high"}`)}).Error
	})
	if err == nil || !strings.Contains(err.Error(), "/passed") || !strings.Contains(err.Error(), "stage-S01.json") {
		t.Fatalf("err = %v, want a validation error naming /passed and stage-S01.json", err)
	}
	var n int64
	e.Admin(func(tx *gorm.DB) { tx.Model(&models.StageResult{}).Where("id = ?", "sr-bad").Count(&n) })
	if n != 0 {
		t.Errorf("the invalid stage result was written (%d rows)", n)
	}

	err = e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
		return tx.Save(&models.StageResult{ID: "sr-ok", RunID: "run-hos", Stage: "S01", Status: "ok",
			Output: datatypes.JSON(`{"passed":true,"score":0.9}`)}).Error
	})
	if err != nil {
		t.Errorf("a valid stage result was rejected: %v", err)
	}
}

func TestPagination_AC5_KeysetPagesCoverEveryRowOnce(t *testing.T) {
	e := dbtest.New(t)
	for i := 1; i <= 5; i++ {
		addRun(t, e, fmt.Sprintf("run-%02d", i), dbtest.ProjectHOS)
	}
	addRun(t, e, "run-zz-other", dbtest.ProjectOther)

	var seen []string
	cursor := ""
	pages := 0
	for {
		var rows []models.Run
		err := e.WithTenant(ctx, dbtest.Claims(dbtest.TenantOne, ""), func(tx *gorm.DB) error {
			return tx.Scopes(q.ByProject(dbtest.ProjectHOS), q.Paginate(cursor, 2)).Find(&rows).Error
		})
		if err != nil {
			t.Fatal(err)
		}
		page, next := q.Trim(rows, 2, func(r models.Run) string { return r.ID })
		for _, r := range page {
			seen = append(seen, r.ID)
		}
		pages++
		if next == "" {
			break
		}
		cursor = next
		if pages > 10 {
			t.Fatal("pagination does not terminate")
		}
	}
	want := []string{"run-01", "run-02", "run-03", "run-04", "run-05"}
	if !reflect.DeepEqual(seen, want) || pages != 3 {
		t.Errorf("pages = %d, rows = %v, want 3 pages over %v", pages, seen, want)
	}
}

func TestOpen_AC5_RealTransactionsScopeTheTenantAndReleaseIt(t *testing.T) {
	appURL := withRole(t, scratchURL, dbtest.AppRole)
	if _, stderr, err := psql(scratchURL, `INSERT INTO qa_tenants (id, name) VALUES ('t-real', 'Real'), ('t-real-2', 'Real 2');
INSERT INTO qa_projects (id, tenant_id, key, name) VALUES ('p-real', 't-real', 'REAL', 'Real'), ('p-real-2', 't-real-2', 'REAL2', 'Real 2');`); err != nil {
		t.Fatalf("seed: %v\n%s", err, stderr)
	}

	d, err := db.Open(ctx, appURL, db.WithGetenv(func(k string) string {
		if k == db.EnvMaxConns {
			return "1"
		}
		return ""
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	sqlDB, _ := d.Gorm().DB()
	if got := sqlDB.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("pool size = %d, want QA_DB_MAX_CONNS=1", got)
	}
	if err := d.Ping(ctx); err != nil {
		t.Errorf("Ping: %v", err)
	}

	var ids []string
	err = d.WithTenant(ctx, common.Claims{TenantID: "t-real"}, func(tx *gorm.DB) error {
		return tx.Model(&models.Project{}).Pluck("id", &ids).Error
	})
	if err != nil || !reflect.DeepEqual(ids, []string{"p-real"}) {
		t.Fatalf("t-real sees %v (err %v), want [p-real]", ids, err)
	}

	// The pool has one connection, so this query reuses the one WithTenant just committed on.
	var n int64
	if err := d.Gorm().Model(&models.Project{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("after commit the pooled connection still sees %d projects (err %v)", n, err)
	}

	err = d.WithSystem(ctx, "p-real-2", func(tx *gorm.DB) error {
		ids = nil
		return tx.Model(&models.Project{}).Pluck("id", &ids).Error
	})
	if err != nil || !reflect.DeepEqual(ids, []string{"p-real-2"}) {
		t.Errorf("WithSystem(p-real-2) sees %v (err %v), want [p-real-2]", ids, err)
	}
}

// withRole returns dbURL with every connection switched to role through the startup options.
func withRole(t *testing.T, dbURL, role string) string {
	t.Helper()
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("options", q.Get("options")+" -c role="+role)
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return u.String()
}

var syncMap sync.Map
