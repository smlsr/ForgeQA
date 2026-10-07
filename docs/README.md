# docs/ — the two documentation sources

- `technical/` — how FORGE-QA works (architecture, components, contracts, operations, ADRs).
- `user/` — how to use FORGE-QA (console, CLI, install, integrations, skills, guides), also served at `/qa/help`.

Each ticket owns the pages named in its `docs` field in `FORGEQA/tickets/forge-qa-tickets.json` and writes them in the
same PR as its code. Templates: `_templates/`. Rules: `FORGEQA/spec/DOCS.md` and
`.cursor/rules/forge-qa/45-forge-qa-docs.mdc`. Build and check: `make docs`, `make docs-check` (after P-019).
