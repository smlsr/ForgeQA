---
area: api
ticket: A-015
trigger: red test
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Check which roles a route's role set really contains

**Pattern.** `auth.RolesRun` is qa, project_admin, tenant_admin and platform_admin. It does not contain approver, although the comment says every set includes the roles above it. A route that should let approvers write (memory entries, import, scout) answered 403 for them until the rule named a wider list.

**Rule.** When a ticket's role sentence names approver for a write route, do not assume `RolesRun` covers it. Build the list from the ticket sentence and test the route with `tok-t1-approver`, `tok-t1-qa` and `tok-t1-viewer` through the real `auth.Require` chain.

**Check.** A handler test that mounts `auth.Bearer`, `auth.Project`, `auth.Require` with `auth.Routes` and calls the route with each fixture token.
