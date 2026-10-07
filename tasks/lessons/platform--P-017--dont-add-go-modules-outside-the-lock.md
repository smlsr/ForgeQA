---
area: platform
ticket: P-017
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Check whether a new Go module is allowed before `go get`

**Pattern.** The ticket names a vendor SDK (`github.com/docker/docker/client`), but `go.mod` and `go.sum` are not in the ticket's lock units and every parallel ticket that touches them creates a merge conflict.

**Rule.** If the dependency is not already in `go.mod` and `go.mod` is outside the lock units, talk to the vendor's wire protocol with the standard library (here the Docker Engine HTTP API over the unix socket) and record the decision in PLAN.md. Do not edit `go.mod` or stop the ticket.

**Check.** `git diff --stat origin/main -- go.mod go.sum` is empty at PR time.
