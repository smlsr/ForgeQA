---
area: quality
ticket: W-025
trigger: red-ci
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# `make forbidden` greps test sources too

**Pattern.** A test needed a realistic indirect `go.mod` line and used `github.com/gorilla/mux` in a string literal. `scripts/forbidden.sh` scans every `*.go` file under `cmd/` and `pkg/` (only `testdata/` is excluded), so the gate failed in this package and in `TestOtel_AC5_RepositoryPassesForbiddenGate` elsewhere.

**Rule.** Never write a forbidden library path, `fmt.Print`, `redis.NewClient`, `nats.Connect` or `AutoMigrate` in a `_test.go` file, even inside a string. Pick another module for the example (here `google.golang.org/grpc`), or keep the sample in `testdata/`.

**Check.** `make forbidden` exits 0 before the PR is opened; run it after adding any test that embeds sample manifests.
