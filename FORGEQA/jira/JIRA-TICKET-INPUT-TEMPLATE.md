# Jira ticket — INPUT template (v3-input) · what the author fills in before Expand

Paste the block below as the Jira **description default** for Story/Task/Bug (Project settings → Issue types → description template, or a Jira Automation "on create" rule). Fill the three REQUIRED sections. Fill any OPTIONAL stub only when you have something specific to say; otherwise leave the stub — the Expand step completes it. Delete nothing; Expand relies on the headings being present. After Expand, accept a proposed AC by removing its `proposed` tag, or decline it by changing the tag to `declined` on the same line — never delete it, so re-runs do not re-propose it.

## Fields you set
- **Summary** — imperative, customer-readable, ≤ 80 chars (it becomes the release-note title unless you write one).
- **Issue type** — Story · Bug · Task · Spike.
- **Forge Repo** — only if the project has more than one repo.
Everything else (Forge Mode, Components, Environment, Budget, Labels) is optional; Expand proposes it.

## Description default (Markdown editor)

```markdown
## Why
<!-- REQUIRED · 40–150 words: who benefits, what changes for them, why now, any number you have. Say if customer-visible. -->


## What
<!-- REQUIRED · what changes and where (services, endpoints, screens, data, config, vendors) and what is NOT in scope. Prose or bullets. -->


## Acceptance Criteria
<!-- REQUIRED · "- [ ] AC-n: Given …, when …, then <observable result with concrete data>". Tags: (negative) (edge) (flag off) (flag on) (nfr). -->
- [ ] AC-1: 
- [ ] AC-2 (negative): 

## Technical Details
<!-- OPTIONAL · fill only lines you want honored verbatim; Expand adds the rest from the code. Add "<!-- expand: hint -->" to steer it, or "<!-- do-not-expand -->" to keep it manual. -->
- Specific instructions for implementers or QA: 

## Feature Flag & Rollout
<!-- OPTIONAL · REQUIRED if flagged. Give the parts only you know (rollout order, tenants to exclude, dry-run policy). Expand fills name/defaults/kill switch/behavior-off from the code. -->
- Specific instructions: 

## Release Notes
<!-- OPTIONAL · write only if you want exact customer wording; otherwise Expand drafts from Summary + Why. -->

## User Interface
<!-- OPTIONAL · REQUIRED for UI changes: design link, anything non-default (browsers, a11y specifics). -->

## Logging
<!-- OPTIONAL · list events you insist on; Expand applies project conventions otherwise. -->

## Metrics, Monitoring & SLO
<!-- OPTIONAL -->

## Analytics / Statistics Events
<!-- OPTIONAL -->

## Environment & Test Data
<!-- OPTIONAL · only if not the project default, or you already have named test data. -->

## Dependencies, Risks & Links
<!-- OPTIONAL · design, spec, runbook, blocking tickets, rollback thoughts. -->
```

## Same default in Jira wiki markup (for projects still on the legacy text renderer)

```
h2. Why
{color:#5b6470}_REQUIRED · 40–150 words: who benefits, what changes for them, why now, any number you have. Say if customer-visible._{color}

h2. What
{color:#5b6470}_REQUIRED · what changes and where; what is NOT in scope._{color}

h2. Acceptance Criteria
{color:#5b6470}_REQUIRED · one per line: "- [ ] AC-n: Given …, when …, then <observable result>". Tags: (negative) (edge) (flag off) (flag on) (nfr)._{color}
- [ ] AC-1: 
- [ ] AC-2 (negative): 

h2. Technical Details
{color:#5b6470}_OPTIONAL · only lines you want honored verbatim._{color}
- Specific instructions for implementers or QA: 

h2. Feature Flag & Rollout
{color:#5b6470}_OPTIONAL · REQUIRED if flagged._{color}
- Specific instructions: 

h2. Release Notes
h2. User Interface
h2. Logging
h2. Metrics, Monitoring & SLO
h2. Analytics / Statistics Events
h2. Environment & Test Data
h2. Dependencies, Risks & Links
```

## Ready for Expand when
- Why has ≥ 40 words and says whether it is customer-visible.
- What names the services/screens and what is out of scope.
- Every AC has a concrete observable result; there is at least one `(negative)` or `(edge)`.
- Anything that must be honored verbatim is on a "Specific instructions" line.
