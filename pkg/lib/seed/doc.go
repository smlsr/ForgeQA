// Package seed upserts the synthetic development data of fixtures/data into the
// schema: tenants, projects, one member per fixture token, the platform default
// model routes (provider mock), the base skill pack of every project, a
// local-compose environment, one reusable gotest-unit test asset and the two
// seeded runs run-1 (pass) and run-fail-1 (fail) with their stage results,
// cases and verdicts.
//
// Every row has a deterministic id and is written with INSERT ... ON CONFLICT
// (id) DO UPDATE, so running Run any number of times leaves the same rows and
// never raises a unique-key error. Run needs a database role that row level
// security does not filter (the table owner or a superuser, the same role
// scripts/install-schema.sh uses); the application role forgeqa_app cannot write
// the master tables or the platform routes.
//
// scripts/seed-dev.sh and `make seed` call cmd/seed-dev, which is a thin
// wrapper over Run. Options.Minimal seeds only what an installer needs to log
// in: the first tenant, its first project and the tenant admins as members.
package seed
