package db_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestDB_OpenRejectsABadPoolSize(t *testing.T) {
	for _, v := range []string{"0", "-3", "many", "1.5"} {
		_, err := db.Open(context.Background(), "postgres://u:p@127.0.0.1:1/x", db.WithGetenv(env(db.EnvMaxConns, v)))
		if !errors.Is(err, db.ErrInvalidMaxConns) {
			t.Errorf("QA_DB_MAX_CONNS=%q: err = %v, want ErrInvalidMaxConns", v, err)
		}
	}
}

func TestDB_OpenFailureNeverShowsThePassword(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.Open(ctx, "postgres://forgeqa:hunter2-secret@127.0.0.1:1/forgeqa?sslmode=disable", db.WithMaxConns(1))
	if err == nil {
		t.Fatal("Open succeeded against a closed port")
	}
	if strings.Contains(err.Error(), "hunter2-secret") {
		t.Errorf("error leaks the password: %v", err)
	}
}

func TestDB_WithTenantNeedsATenant(t *testing.T) {
	d := db.FromGorm(nil)
	called := false
	err := d.WithTenant(context.Background(), common.Claims{Subject: "u"}, func(*gorm.DB) error { called = true; return nil })
	if !errors.Is(err, db.ErrNoTenant) || called {
		t.Errorf("err = %v, called = %v, want ErrNoTenant and no call", err, called)
	}
}

func TestDB_WithSystemNeedsAProject(t *testing.T) {
	err := db.FromGorm(nil).WithSystem(context.Background(), "", func(*gorm.DB) error { return nil })
	if !errors.Is(err, db.ErrProjectNotFound) {
		t.Errorf("err = %v, want ErrProjectNotFound", err)
	}
}

func TestDB_CloseOfAWrappedHandleIsANoop(t *testing.T) {
	if err := db.FromGorm(nil).Close(); err != nil {
		t.Errorf("Close = %v", err)
	}
}

func TestDB_PingMatchesTheReadinessCheckSignature(t *testing.T) {
	var check func(context.Context) error = db.FromGorm(nil).Ping
	_ = check
}

func TestDB_GormLoggerWritesDebugSQLWithoutValues(t *testing.T) {
	var buf bytes.Buffer
	logger := log.New("qa-api", "db", log.WithOutput(&buf), log.WithLevel(zerolog.DebugLevel))
	ctx := log.WithReq(log.WithCtx(context.Background(), logger), "req-1", "t1", "p-hos", "", "")

	g, err := gorm.Open(dryRunDialector(), &gorm.Config{Logger: db.NewGormLogger(), DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	var out []struct{ ID string }
	g.WithContext(ctx).Table("qa_runs").Where("ticket_ref = ?", "TOP-SECRET-VALUE").Find(&out)

	line := buf.String()
	for _, want := range []string{`"level":"debug"`, `"component":"gorm"`, `"service":"qa-api"`, `"req_id":"req-1"`, `"tenant_id":"t1"`, `"project_id":"p-hos"`, "qa_runs"} {
		if !strings.Contains(line, want) {
			t.Errorf("log line lacks %s:\n%s", want, line)
		}
	}
	if strings.Contains(line, "TOP-SECRET-VALUE") {
		t.Errorf("bound value reached the log:\n%s", line)
	}
}
