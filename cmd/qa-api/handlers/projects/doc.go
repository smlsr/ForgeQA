// Package projects holds the HTTP handlers of the projects, members, archive,
// tenants and audit routes of qa-api.
//
// A handler decodes the request, calls pkg/lib/projects or pkg/lib/audit with
// the claims the auth middleware put on the context, and writes the answer. The
// token, the tenant, the project membership and the role of the caller have been
// checked before a handler runs; the rule of each route is in pkg/lib/auth/routes.go.
package projects
