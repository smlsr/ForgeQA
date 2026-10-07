// Package audit writes and reads the qa_audit log.
//
// Record is the one call every write handler makes: it takes the tenant, the
// subject and the project from the request context that the auth middleware
// filled, passes the payload through redact, and stores one row. When the
// context carries the transaction of the write (WithTx) the row joins it, so an
// action and its audit row commit or roll back together. Otherwise the event
// goes to the sink on the context (WithSink, Middleware).
//
// List reads the log back for GET /v1/audit under the caller's tenant.
package audit
