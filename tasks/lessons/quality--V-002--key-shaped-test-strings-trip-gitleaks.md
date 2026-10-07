---
area: quality
ticket: V-002
trigger: red-ci
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Use placeholder secrets that do not look like keys, from the first commit

**Pattern.** A leak test used `sk-live-...` strings as fake API keys. `gitleaks git origin/main..HEAD` (the `ci-gitleaks` step) flagged them as `generic-api-key`. Replacing them in a later commit does not help: the step scans every commit in the range, and rewriting pushed history is not allowed.

**Rule.** In tests, name fake credentials like prose (`fake-key-one-for-leak-test`), never with a vendor prefix (`sk-`, `AKIA`, `ghp_`, `xoxb-`) or random-looking hex. Run `gitleaks git --log-opts="origin/main..HEAD" .` before the first push of a test that handles secrets.

**Check.** `gitleaks git --no-banner --redact --log-opts="origin/main..HEAD" .` prints `no leaks found`.
