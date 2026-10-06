---
area: quality
ticket: P-002
trigger: red-ci
severity: low
status: new
seen-before: [general--P-002--no-atomic-coverage-with-timing-tests]
date: 2026-10-06
---
# A test that shells out to `make ci` must pick a package that starts no other suite

**Pattern.** `TestCI_AC1_MakeCIWritesReports` ran a nested `make ci` over `./pkg/util/ids/...`. That package's `TestIds_AC5_UtilPackagesCoverAtLeast90Percent` runs `go test ./pkg/util/... -cover`, so the nested run executed `TestRedact_NFR1_String4KiBp95` while the outer `go test ./...` loaded the same CPUs. p95 was 120 us against a 50 us budget and the ci package failed on GitHub Actions.

**Rule.** A test that runs a nested `go test` or `make` narrows it to a package that is deterministic, fast and spawns no further `go test`. The shared constant is `narrowPkgs` in `ci/ci_test.go` (`./pkg/util/retry/...`, fake clock).

**Check.** `grep -rn 'go", "test\|go test' <package>` finds nothing in the narrowed package, and `go test ./... -count=1` is green under load.
