package q_test

import (
	"fmt"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
)

type row struct{ ID string }

func dry(t *testing.T) *gorm.DB {
	t.Helper()
	g, err := gorm.Open(postgres.New(postgres.Config{DSN: "host=127.0.0.1 port=1 user=x dbname=x"}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func sqlOf(tx *gorm.DB) string { return tx.Statement.SQL.String() }

func TestQ_NormalizeLimit(t *testing.T) {
	for in, want := range map[int]int{-1: q.DefaultLimit, 0: q.DefaultLimit, 1: 1, 75: 75, q.MaxLimit: q.MaxLimit, q.MaxLimit + 1: q.MaxLimit} {
		if got := q.NormalizeLimit(in); got != want {
			t.Errorf("NormalizeLimit(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestQ_PaginateBuildsAKeysetQuery(t *testing.T) {
	first := dry(t).Table("qa_runs").Scopes(q.Paginate("", 10)).Find(&[]row{})
	if s := sqlOf(first); !strings.Contains(s, "ORDER BY id ASC LIMIT $1") || strings.Contains(s, "WHERE") || first.Statement.Vars[0] != 11 {
		t.Errorf("first page SQL = %s, vars = %v", s, first.Statement.Vars)
	}
	next := dry(t).Table("qa_runs").Scopes(q.Paginate("run_5", 10)).Find(&[]row{})
	if s := sqlOf(next); !strings.Contains(s, "id > $1") || !strings.Contains(s, "LIMIT $2") || next.Statement.Vars[1] != 11 {
		t.Errorf("next page SQL = %s, vars = %v", s, next.Statement.Vars)
	}
}

func TestQ_ByProjectFiltersOnProjectID(t *testing.T) {
	tx := dry(t).Table("qa_runs").Scopes(q.ByProject("p-hos")).Find(&[]row{})
	if s := sqlOf(tx); !strings.Contains(s, "project_id = $1") {
		t.Errorf("SQL = %s", s)
	}
}

func ids(n int) []row {
	rows := make([]row, n)
	for i := range rows {
		rows[i] = row{ID: fmt.Sprintf("r%02d", i)}
	}
	return rows
}

func TestQ_TrimReturnsTheNextCursorOnlyWhenAnotherPageExists(t *testing.T) {
	idOf := func(r row) string { return r.ID }

	page, next := q.Trim(ids(4), 3, idOf)
	if len(page) != 3 || next != "r02" {
		t.Errorf("full page: len = %d, next = %q, want 3 and r02", len(page), next)
	}
	page, next = q.Trim(ids(3), 3, idOf)
	if len(page) != 3 || next != "" {
		t.Errorf("exact last page: len = %d, next = %q, want 3 and empty", len(page), next)
	}
	page, next = q.Trim(ids(0), 3, idOf)
	if len(page) != 0 || next != "" {
		t.Errorf("empty: len = %d, next = %q", len(page), next)
	}
	page, next = q.Trim(ids(q.DefaultLimit+1), 0, idOf)
	if len(page) != q.DefaultLimit || next == "" {
		t.Errorf("default limit: len = %d, next = %q", len(page), next)
	}
}
