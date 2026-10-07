// Package projects is the logic behind the project, member, tenant and audit
// routes of qa-api (cmd/qa-api/handlers/projects).
//
// Service is the one entry point. It reads the caller from the claims on the
// context and runs each request in a single tenant scoped transaction through
// a Store: DBStore over Postgres (db.WithTenant, so row level security keeps
// every query inside the caller's tenant) or MemoryStore for tests and a dev
// run without a database. Creating a project writes the project row, the base
// skill pack, the local-compose environment, the first qa configuration
// revision, the creator's project_admin membership and the project.created
// audit row together.
//
// Every refusal is an *httpx.Error, so a handler hands it to httpx.WriteErr.
// AssertActive is the check run start (A-002) makes before it queues a run.
package projects
