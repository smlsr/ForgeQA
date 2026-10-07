package auth

import (
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Role sets of the route table. A route names the narrowest set that fits, and
// every set includes the roles above it: platform_admin and tenant_admin pass
// wherever project_admin passes.
var (
	// RolesRead may call read-only routes: viewer and every role above it.
	RolesRead = []common.Role{common.RoleViewer, common.RoleQa, common.RoleApprover, common.RoleProjectAdmin, common.RoleTenantAdmin, common.RolePlatformAdmin}
	// RolesRun may start and change runs and steps.
	RolesRun = []common.Role{common.RoleQa, common.RoleProjectAdmin, common.RoleTenantAdmin, common.RolePlatformAdmin}
	// RolesApprove may decide approvals and manual queue items.
	RolesApprove = []common.Role{common.RoleApprover, common.RoleProjectAdmin, common.RoleTenantAdmin, common.RolePlatformAdmin}
	// RolesProjectAdmin may change project configuration.
	RolesProjectAdmin = []common.Role{common.RoleProjectAdmin, common.RoleTenantAdmin, common.RolePlatformAdmin}
	// RolesTenantAdmin may manage projects and members.
	RolesTenantAdmin = []common.Role{common.RoleTenantAdmin, common.RolePlatformAdmin}
	// RolesPlatformAdmin may manage tenants and use the debug routes.
	RolesPlatformAdmin = []common.Role{common.RolePlatformAdmin}
)

// RouteRule says who may call one route.
type RouteRule struct {
	// Method is the HTTP method, upper case.
	Method string
	// Pattern is the Chi route pattern exactly as registered, for example
	// "/v1/projects/{projectId}/runs".
	Pattern string
	// Roles are the roles that may call the route; the caller needs one.
	Roles []common.Role
	// Project is true when the route acts inside one project: a request
	// without {projectId} or X-Forge-Project is a 400.
	Project bool
}

// Rules is a route table.
type Rules []RouteRule

// Lookup returns the rule of method and pattern.
func (rs Rules) Lookup(method, pattern string) (RouteRule, bool) {
	for _, r := range rs {
		if r.Method == method && r.Pattern == pattern {
			return r, true
		}
	}
	return RouteRule{}, false
}

// Allows reports whether holding any of roles satisfies the rule.
func (r RouteRule) Allows(roles []common.Role) bool {
	for _, have := range roles {
		if slices.Contains(r.Roles, have) {
			return true
		}
	}
	return false
}

// rolesRunOrApprove is RolesRun plus approver: the callers that may write memory
// and ask for a scout. The route handler narrows what a plain qa caller may write.
var rolesRunOrApprove = append([]common.Role{common.RoleApprover}, RolesRun...)

// Routes is the one table of /v1 routes and the roles that may call them.
// A ticket that adds a route adds one line here, in the same change that
// registers the route in cmd/qa-api/routes.go, and never edits another
// ticket's line. A /v1 route without a line is refused with 403, and the
// router test fails for it.
//
// Roles by area: viewer reads; qa runs and steps; approver decides approvals
// and queue items; project_admin changes project configuration; tenant_admin
// manages projects and members; platform_admin manages tenants.
var Routes = Rules{
	{Method: "POST", Pattern: "/v1/_debug/publish", Roles: RolesPlatformAdmin},
	{Method: "GET", Pattern: "/v1/memory/entries", Roles: RolesRead, Project: true},
	{Method: "POST", Pattern: "/v1/memory/entries", Roles: rolesRunOrApprove, Project: true},
	{Method: "PUT", Pattern: "/v1/memory/entries/{id}", Roles: rolesRunOrApprove, Project: true},
	{Method: "DELETE", Pattern: "/v1/memory/entries/{id}", Roles: rolesRunOrApprove, Project: true},
	{Method: "POST", Pattern: "/v1/memory/entries/{id}/confirm", Roles: RolesApprove, Project: true},
	{Method: "GET", Pattern: "/v1/memory/render", Roles: RolesRead, Project: true},
	{Method: "POST", Pattern: "/v1/memory/import", Roles: rolesRunOrApprove, Project: true},
	{Method: "POST", Pattern: "/v1/memory/sync", Roles: RolesProjectAdmin, Project: true},
	{Method: "POST", Pattern: "/v1/scout", Roles: rolesRunOrApprove, Project: true},
	{Method: "GET", Pattern: "/v1/scout", Roles: RolesRead, Project: true},
	{Method: "GET", Pattern: "/v1/scout/{id}", Roles: RolesRead, Project: true},
	{Method: "POST", Pattern: "/v1/scout/{id}/apply", Roles: RolesApprove, Project: true},
}
