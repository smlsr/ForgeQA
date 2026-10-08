---
area: worker
ticket: W-017
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Agent CLIs cannot get an API-key placeholder through the sandbox environment

**Pattern.** The first harness adapters set `ANTHROPIC_API_KEY=<placeholder>` in `ExecOptions.Env` so the CLIs would talk to the model proxy. `pkg/lib/sandbox` rejects any environment name that looks like a secret (`*_KEY`, `TOKEN`, `SECRET`...) with `ErrInvalid`, so every real run would have failed at the first `Exec`, while tests on an in-memory session passed.

**Rule.** Pass the model proxy URL in the environment (`ANTHROPIC_BASE_URL`, `OPENAI_BASE_URL`) and put the placeholder credential in the CLI's own config file (`apiKeyHelper`, provider `apiKey`). Test adapter environments against the sandbox's own name check, not only a fake session.

**Check.** `TestHarness_AC6_cliAdaptersRunTheirCLIAndReportUsage` asserts no environment name matches the credential pattern the sandbox refuses.
