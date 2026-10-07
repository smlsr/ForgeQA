---
area: general
ticket: P-014
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# `go mod tidy` on a new module can raise the go directive

**Pattern.** `go mod tidy` in a new nested module resolved the latest go-redis and pgx and rewrote `go 1.23.0` to `go 1.26.0`, which would make every runner download a newer toolchain.

**Rule.** For a new module that must stay on the repo's Go version, pin the dependencies to versions that support it (`go get <module>@<version>`, for example go-redis v9.7.0 and pgx v5.5.5) and read the `go` line of `go.mod` before committing.

**Check.** `head -3 go.mod` still shows `go 1.23.0` after `go mod tidy`.
