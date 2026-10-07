package models_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm/schema"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

const repoRoot = "../../../.."

var (
	tableName = regexp.MustCompile(`\bqa_[a-z][a-z0-9_]*\b`)
	createSQL = regexp.MustCompile(`(?im)^\s*CREATE TABLE(?: IF NOT EXISTS)?\s+(qa_[a-z0-9_]+)`)
)

func read(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

// documentedTables is the union of the table names the three schema documents mention.
func documentedTables(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, doc := range []string{"SCHEMA.md", "SCHEMA-ADDENDUM.md", "SCHEMA-ADDENDUM-2.md"} {
		for _, name := range tableName.FindAllString(read(t, "docs/technical/contracts/"+doc), -1) {
			out[name] = true
		}
	}
	return out
}

func migratedTables(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repoRoot, "db/migrations/*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}
	out := map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range createSQL.FindAllStringSubmatch(string(raw), -1) {
			out[m[1]] = true
		}
	}
	return out
}

func parse(t *testing.T, model schema.Tabler) *schema.Schema {
	t.Helper()
	s, err := schema.Parse(model, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("parse %T: %v", model, err)
	}
	return s
}

func isMaster(table string) bool {
	for _, m := range models.MasterTables {
		if m == table {
			return true
		}
	}
	return false
}

func TestModels_AC3_NoTenantIDOutsideTheMasterAllowList(t *testing.T) {
	for _, m := range models.All() {
		s := parse(t, m)
		hasTenant := false
		for _, f := range s.Fields {
			if f.DBName == "tenant_id" || strings.EqualFold(f.Name, "TenantID") {
				hasTenant = true
			}
		}
		for i := 0; i < reflect.TypeOf(m).Elem().NumField(); i++ {
			if strings.EqualFold(reflect.TypeOf(m).Elem().Field(i).Name, "TenantID") {
				hasTenant = true
			}
		}
		switch {
		case hasTenant && !isMaster(m.TableName()):
			t.Errorf("%s (%T) has a tenant_id field but is not a master table %v", m.TableName(), m, models.MasterTables)
		case !hasTenant && isMaster(m.TableName()) && m.TableName() != "qa_tenants":
			t.Errorf("master table %s lost its tenant_id", m.TableName())
		}
	}
}

func TestModels_AC3_EveryTableNameIsDocumented(t *testing.T) {
	documented := documentedTables(t)
	for _, m := range models.All() {
		if !documented[m.TableName()] {
			t.Errorf("%T maps %s, which none of SCHEMA.md, SCHEMA-ADDENDUM.md, SCHEMA-ADDENDUM-2.md names", m, m.TableName())
		}
	}
}

func TestModels_AC3_EveryMigratedTableHasExactlyOneModel(t *testing.T) {
	migrated := migratedTables(t)
	seen := map[string]int{}
	for _, m := range models.All() {
		seen[m.TableName()]++
	}
	var missing, unknown, dup []string
	for table := range migrated {
		if seen[table] == 0 {
			missing = append(missing, table)
		}
	}
	for table, n := range seen {
		if !migrated[table] {
			unknown = append(unknown, table)
		}
		if n > 1 {
			dup = append(dup, table)
		}
	}
	sort.Strings(missing)
	sort.Strings(unknown)
	sort.Strings(dup)
	if len(missing)+len(unknown)+len(dup) > 0 {
		t.Errorf("models and db/migrations disagree: no model for %v, no table for %v, duplicated %v", missing, unknown, dup)
	}
	if len(migrated) != 60 {
		t.Errorf("migrations create %d tables, want 60 (57 from 001-004, qa_idempotency_keys of 006, qa_secret_values of 007, qa_skill_selftests of 009)", len(migrated))
	}
}

func TestModels_ColumnsAreExplicitAndUnique(t *testing.T) {
	for _, m := range models.All() {
		s := parse(t, m)
		if s.Table != m.TableName() {
			t.Errorf("%T: gorm table %q != TableName %q", m, s.Table, m.TableName())
		}
		if len(s.PrimaryFields) == 0 {
			t.Errorf("%s has no primary key", s.Table)
		}
		cols := map[string]bool{}
		for _, f := range s.Fields {
			if f.DBName == "" {
				continue
			}
			if !strings.Contains(string(f.StructField.Tag), "column:"+f.DBName) {
				t.Errorf("%s.%s: column %q is not named by an explicit column tag", s.Table, f.Name, f.DBName)
			}
			if cols[f.DBName] {
				t.Errorf("%s: column %s is mapped twice", s.Table, f.DBName)
			}
			cols[f.DBName] = true
		}
	}
}
