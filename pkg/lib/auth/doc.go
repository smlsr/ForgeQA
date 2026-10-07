// Package auth is the authentication and authorization layer of qa-api: Chi
// middleware that turns a Bearer token into claims, proves the caller belongs
// to the project of the request, applies the role allow-list of the route,
// and makes creating POSTs idempotent.
//
// The chain for a /v1 route is
//
//	Bearer(unpacker) -> RateLimit -> Project(directory) -> Require -> Idempotency(store) -> handler
//
// Bearer is the only place a token is read, and the only call that decodes
// one is Unpacker.UnpackToken. No handler and no other middleware parses a
// JWT. Tenant comes from the claims; a tenant_id or project_id in a request
// body is ignored (httpx.DecodeJSON). Project comes from the {projectId} path
// parameter or the X-Forge-Project header and is checked for membership.
// Roles of each route live in one table, routes.go.
//
// Every refusal is written as {"code","message"} and logged as auth.denied
// with req_id, reason, route and subject. A token, or any claim other than
// subject, tenant and roles, is never logged.
package auth
