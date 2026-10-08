# Changelog

## 1.0.0

- Schema-driven generation from `tables[]`, `columns[]`, `relations[]` and `locales`.
- Deterministic output from a seed (PCG-XSH-RR), generator version 1.
- json, csv and Postgres INSERT output, parents first.
- Versions under `datasets/{name}/v{N}/` with a manifest; `qa_datasets` row per version.
- PII guard on column names (card, ssn, pan).
