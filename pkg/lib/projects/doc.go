// Package projects is the logic behind the projects, members, tenants and
// archive routes of qa-api.
//
// Every method runs inside db.WithTenant with the caller's claims, so row level
// security decides what is visible: a project of another tenant is simply not
// found. Every write records one audit row through pkg/lib/audit in the same
// transaction. Errors that map to an HTTP answer are *httpx.Error values, so a
// handler writes them with httpx.WriteErr and a caller in another package can
// test them with errors.As.
//
// AssertActive is the check a run start makes: an archived project answers 409
// with the code "archived".
package projects
