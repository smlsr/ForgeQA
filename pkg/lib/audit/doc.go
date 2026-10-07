// Package audit writes and reads the qa_audit log.
//
// Every write handler in qa-api calls Record(ctx, action, payload) once the
// change is made. Record takes the tenant and the actor from the verified
// claims on ctx and the project from the path or X-Forge-Project header the
// auth middleware stored, so a handler never passes either by hand. The payload
// is copied and redacted before it leaves the process: a value under a key such
// as password, token or secret is masked, and a Bearer token, a card number or
// a registered secret inside any string is replaced.
//
// Where the audit row has to commit with the change itself, a store inserts it
// in the same transaction with InsertTx (Postgres) or MemoryLog.Insert, using an
// Entry built by NewEntry. List and ListTx read the log under a Filter that the
// caller scopes: Filter.TenantWide for administrators, Filter.ProjectIDs for
// everybody else.
package audit
