// Package db is the only way FORGE-QA code reaches Postgres. Open builds a
// pooled GORM handle on the pgx driver; WithTenant and WithSystem are the only
// ways to run queries: each opens a transaction and calls qa_set_tenant before
// anything else, so the row level security policies of db/migrations/005_rls.sql
// decide which rows exist for the caller.
//
// A handler never filters by tenant itself and never sees tenant_id on a child
// table. It reads its tenant from the verified common.Claims, calls
// WithTenant(ctx, claims, fn) and uses tx inside fn. Queries outside those two
// helpers see no rows, because an unset tenant matches nothing.
//
// The package never migrates the schema: tables come from db/migrations and
// scripts/install-schema.sh. The application must connect as the unprivileged
// forgeqa_app role; a superuser or BYPASSRLS role is not filtered.
//
// Models live in pkg/lib/db/models, small query helpers in pkg/lib/db/q and the
// test harness in pkg/lib/db/dbtest.
package db
