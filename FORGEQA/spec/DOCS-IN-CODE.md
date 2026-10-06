# Docs-in-code

Every Go package: one paragraph purpose at file top.

Handlers: godoc with method, path, success status.

Pipeline stages: comment `// Stage S0n — … writes qa_stage_results.status=`.

Do not paste OpenAPI YAML into comments; keep yaml living in api/openapi.

Skills: every `skills/<key>/SKILL.md` has sections When to use · Setup · Pattern · What to assert ·
Anti-patterns · Example. Console: every page component has a header comment naming its route,
the API calls it binds, and its states. Schemas: every `schemas/*.json` has `description` on every property.
