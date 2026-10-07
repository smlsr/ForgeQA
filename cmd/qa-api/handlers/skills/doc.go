// Package skills holds the /v1/skills routes of qa-api: the platform catalog,
// the per-project pins, import of new skill folders, self-tests with an SSE
// result stream, manifest reads and the delete guard.
//
// Skills are data. The routes only validate input, read and write the catalog
// and pin rows through a Store, publish com.forgeqa.skill.changed, and hand
// execution to ports.Skills. A handler never names a skill key except in the
// gating helper that a caller passes the key to (Service.RequireSkill).
//
// Routes (every one needs a token; the role rules live in pkg/lib/auth.Routes):
//
//	GET    /v1/skills/catalog                    platform catalog, paginated
//	GET    /v1/skills                            catalog intersect pins of the project, paginated
//	PATCH  /v1/skills/{skillKey}                 enable, disable, pin a version, deprecate (platform_admin)
//	POST   /v1/skills/import                     zip (multipart) or {gitUrl, ref}; 201 | 409 | 422
//	POST   /v1/skills/{skillKey}/selftest        202, runs ports.Skills.SelfTest in the background
//	GET    /v1/skills/{skillKey}/selftest        latest self-test row of the project
//	GET    /v1/skills/{skillKey}/selftest/events SSE stream that ends with selftest.completed
//	GET    /v1/skills/{skillKey}/manifest        skill.yaml and SKILL.md text
//	DELETE /v1/skills/{skillKey}                 204 | 409 bundled | 409 referenced
package skills
