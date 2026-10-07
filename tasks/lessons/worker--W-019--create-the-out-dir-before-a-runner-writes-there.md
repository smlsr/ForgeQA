---
area: worker
ticket: W-019
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# `go test -coverprofile` does not create the directory of its output file
**Pattern.** S09 told `go test` to write `.qa/out/coverage.out`. In the scripted-sandbox tests that worked; in the host sandbox the command failed and the suite was `evidence_missing`, because nothing had created `.qa/out`.
**Rule.** Before a runner command, write `<outDir>/.keep` with `Session.WriteFile` (it runs `mkdir -p`), for the main run and for every isolated retry directory. Do not rely on an image tool such as `mkdir` being present.
**Check.** The integration tests against `fixtures/qa/go-service` produce junit and coverage artifacts.
