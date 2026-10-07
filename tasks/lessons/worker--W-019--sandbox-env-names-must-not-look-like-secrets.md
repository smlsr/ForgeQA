---
area: worker
ticket: W-019
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# The sandbox refuses environment names that look like secrets
**Pattern.** The first design passed secret file paths as `QA_SECRET_<NAME>_FILE`. `pkg/lib/sandbox` rejects any `ExecOptions.Env` or `SandboxSpec.Env` name that matches `TOKEN|SECRET|PASSWORD|CREDENTIAL|APIKEY|API_KEY|PRIVATE_KEY|ACCESS_KEY|_KEY$`, so every real run would have failed while the in-memory fake accepted it.
**Rule.** Put secrets in files under `.qa/secrets/<name>` and pass one neutral variable (`QA_CRED_DIR`). Never derive an environment variable name from a secret reference name.
**Check.** An integration test that runs the stage in the host sandbox (`go test -tags integration ./pkg/lib/stages/s09execute/...`) passes; the fake sandbox alone does not prove env names are valid.
