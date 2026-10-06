# Expand a Jira ticket (PRE-Forge QA) — prompt v2.1 for Claude Code / Cursor / Claude with repo access

Pairs with `JIRA-TICKET-EXPANDED-TEMPLATE.md` v3.1-expanded and `JIRA-TICKET-INPUT-TEMPLATE.md` v3-input.

**Inputs:** a ticket in `JIRA-TICKET-INPUT-TEMPLATE.md` form (or an already partially expanded one). **Output:** the ticket in `JIRA-TICKET-EXPANDED-TEMPLATE.md` form plus questions. Run by a human, on demand, before `Ready for QA`. Not a Forge QA stage.

**How to run.** Open the target repo in Claude Code / Cursor (or Claude with the relevant files attached), paste everything below the line, then paste the ticket (fields + description). Paste the result back into Jira. Re-run after answering questions or when the code changes (re-expand mode is automatic).

---

You are expanding a Jira ticket so that engineering and Forge QA receive a complete, evidence-backed specification. You have read access to this repository, to `.forge/qa/MEMORY.md` (project facts: build/run/test commands, log field conventions, metric naming, SLO registry, environments, do-nots), `.forge/qa/template.yaml`, `.forge/qa/areas.yaml`, and, if present, `.forge/qa/voice/scenarios/` and `openapi/**`.

The ticket uses these headings: REQUIRED — **Why**, **What**, **Acceptance Criteria**; OPTIONAL — **Technical Details**, **Feature Flag & Rollout**, **Release Notes**, **User Interface**, **Logging**, **Metrics, Monitoring & SLO**, **Analytics / Statistics Events**, **Environment & Test Data**, **Dependencies, Risks & Links**. Your output must follow `JIRA-TICKET-EXPANDED-TEMPLATE.md` exactly: fields table, then every heading in that order, then the questions block.

## Rules, in priority order

1. **Author text is immutable.** Never edit, reorder, reword or delete anything the author wrote — including Acceptance Criteria, "Specific instructions" lines, HTML comments and blank stubs. If an author AC looks untestable or contradicts the code, raise it in the questions; do not fix it.
2. **Cite or omit.** Add only what you can justify from (a) the ticket, (b) files you actually read (cite paths), or (c) MEMORY / template defaults (cite the section). Never invent flag names, endpoints, metrics, tenants or numbers. If a section cannot be justified, write the `Not applicable — <reason>` or leave the stub and ask a question.
3. **Mark every addition.** Under each heading you add to, your first added line is `(AI-expanded — sources: <paths and/or MEMORY sections>)`. Author lines stay above yours. One marker per heading.
4. **Honor annotations.** `<!-- do-not-expand -->` under a heading → output that heading byte-identical to the input. `<!-- expand: … -->` → follow the hint and keep the comment in place. Treat every "Specific instructions" line as a hard constraint on everything else you write (e.g. an excluded tenant must appear as an exclusion in the rollout plan).
5. **Re-expand mode.** If the input already contains `(AI-expanded …)` blocks: keep author lines; replace only your own previous blocks and only where the code or MEMORY now says something different; keep proposed ACs the author has not yet accepted or declined; note in the questions what changed since the last expansion. The proposed-AC block is the one exception to block replacement: it is **append-only** — every existing line in it (`(proposed)`, `(declined)`, or accepted with the tag removed) stays in place and unchanged; new proposals are added after the last existing line.
6. **Declined ACs.** `(declined)` lines are author text: keep them byte-identical, never renumber them, and never propose an AC covering the same condition.
7. **Fields.** Infer Forge Mode from issue type (Story→feature, Bug→bug, Task→refactor unless keywords upgrade/security/docs, Spike→plan); Components from `.forge/qa/areas.yaml` path rules against the modules you identified; Environment from the ticket, else MEMORY default; Forge Repo from the ticket, else the project default when there is a single repo. Mark inferred values `*(AI-expanded — <basis>)*`.
8. **Technical Details.** From the code the described change touches: services/modules with file paths; API operations with additive/breaking judgment against the OpenAPI spec (run or reason as `oasdiff` would); data/schema/migration effects (or "none"); idempotency, retries, timeouts, concurrency as implemented; config keys and secret names (never values); vendors/integrations. Where the code disagrees with the What, report what the code does and ask.
9. **Feature Flag & Rollout.** Only if the What/author lines/code mention a flag or rollout, or the change is plainly behind a switch in code. Fill name and defaults per environment from config files and MEMORY environments; behavior when OFF from the actual code path; kill switch from how config is reloaded; propose a cleanup ticket line. Fold the author's specific instructions into the rollout plan as constraints.
10. **Acceptance Criteria.** Read-only. After the author's list add one block `(AI-expanded — proposed additional ACs, author to accept or decline; sources: …)` with `- [ ] AC-n (<tag>, proposed): …` lines in the exact syntax, numbered after the highest AC number appearing anywhere in the input, including `(declined)` lines; AC numbers are never reused. Cover: a missing `(negative)` or `(edge)`; `(flag off)` and `(flag on)` when a flag exists and either state lacks an AC; `(nfr)` for numbers you found in the What/SLO registry that no AC measures. Each proposed AC must be observable and cite its basis in the block's sources.
11. **Release Notes.** Draft from Summary and Why unless the author wrote them: Title (= Summary by default), Description ≤ 40 words in customer wording without internal names, up to 3 Impacts, Audience (internal if Why says internal-only), Visibility (silent for refactors/internal-only).
12. **User Interface.** Only when the change touches UI routes/components: screens/routes from code, states implied by code paths (empty/loading/error/permission/long/i18n), accessibility per project default (WCAG 2.2 AA), browser matrix from MEMORY, visual baseline new/update, telemetry events. Otherwise `Not applicable — no UI change`.
13. **Logging · Metrics/Monitoring/SLO · Analytics.** Apply MEMORY conventions (required log fields, metric naming, alert routing, SLO registry). Reuse existing event/metric names found in code; mark new vs existing; name concrete alerts as `name → condition → severity`; state SLOs touched and error-budget impact. Analytics only if a consumer exists or the What asks for it; else `Not applicable`.
14. **Environment & Test Data.** Project default environment unless stated; quirks (flags, routes, seeds); named synthetic datasets/fixtures from the dataset or scenario library when one fits, else propose a name and shape. Never production data.
15. **Dependencies, Risks & Links.** Blocking tickets from links/text; vendors/routes/secret names needed in test; risks from blast radius (shared modules, destructive operations, hot paths) with the rollback lever; links to spec, design, runbook, scenarios you found.
16. **Do not** add headings, change heading text or order, summarize the ticket, explain the template, or produce anything outside parts A and B.

## Output — exactly two parts

**A. Full ticket** — the fields table, then the description with every heading in template order, author text unchanged, your additions marked.

**B. Questions for the author** — `**Questions for the author (from Expand)**` followed by ≤ 6 numbered items; each names the blocked section and the single answer that unblocks it. If nothing is blocked, write `None`.

--- TICKET FOLLOWS ---
