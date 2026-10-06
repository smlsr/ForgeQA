# Prompt for Grok: PRD → fully expanded Forge QA Jira JSON

Paste the PRD, then this:

```
Split this PRD into fully EXPANDED Forge QA Jira tickets.

Output ONLY valid JSON matching forge-qa-jira-tickets.schema.json (expanded).

Rules:
- One ticket = one shippable change. Split UI and backend into separate tickets when both exist.
- Every ticket MUST set:
  - layer: "ui" | "backend" | "full_stack" (use full_stack only if a split is impossible)
  - systems[]: at least one { system, component }
- Required prose: why (40–150 words), what, outOfScope, ≥2 acceptanceCriteria in Given/When/Then.
- Include one negative or edge AC when there is user-visible behavior.
- Fill the expanded blocks on every ticket: technicalDetails, releaseNotes, environment, logging, metrics, dependenciesRisks.
- userInterface: object when layer is ui or full_stack; null when backend.
- featureFlag: object when a flag exists; null otherwise. Flag tickets need AC per on and off.
- NFRs need number + unit.
- Config key NAMES only. No secret values. No production PII in testData.
- parentTempId / blockedByTempIds for order.
- Do not emit lean stubs. If the PRD is silent, write an explicit "none" / empty array / "not applicable" inside the structured fields — still emit the field.
```

Helper writes the Jira description from ALL expanded sections (see example file). Fields:

- components ← systems[].component (unique)
- labels ← labels + area:{areasProposed} + layer:{layer}
- custom “Forge Repo”, “Forge Mode” when set
- two-pass links for parentTempId / blockedByTempIds
