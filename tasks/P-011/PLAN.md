---
ticket: P-011
status: review
branch: warp/P-011-FQA-295
---
# P-011 Secret vault: AES-GCM store, secret_ref resolver, write-only API

## Goal
`pkg/lib/vault` stores secret values AES-256-GCM encrypted, resolves `store:`, `env:`, `gcpsm:` and `vault:` references, registers every value with the redactor, caches for 5 minutes, rotates the master key, and `/v1/secrets` is a write-only API over it.

## AC to test
| AC | Test |
|---|---|
| AC-1 | `TestSecrets_AC1_PostStoresAnEncryptedValueAndNeverEchoesIt`, `TestVault_AC1_StoreSealsTheValueAndResolveReturnsIt`, `TestDBStore_AC1_RowHoldsCiphertextAndResolveReturnsThePlaintext` (integration) |
| AC-2 | `TestSecrets_AC2_NoResponseOrLogHoldsTheValue`, `TestVault_AC2_NoLogLineHoldsTheValue`, `TestSecrets_AC2_ListShowsNamesAndTimesOnly` |
| AC-3 | `TestSecrets_AC3_DeleteIs409WhileAConnectorUsesTheSecret`, `TestVault_AC3_DeleteIsRefusedWhileAConnectorUsesTheSecret`, `TestDBStore_AC3_DeleteIsRefusedWhileAConnectorOrNotificationUsesTheSecret` (integration) |
| AC-4 | `TestVault_AC4_RotateReEncryptsEverySecretUnderTheNewKey`, `TestVault_AC4_RotateIsAllOrNothing`, `TestDBStore_AC4_RotateRewritesEveryRowInOneTransaction` (integration) |
| AC-5 | `go test ./pkg/lib/vault/...`: `TestVault_AC5_*` (env, cache TTL, invalidate on write/delete, gcpsm and vault against `FakeGCPSM`/`FakeKV` and httptest, rotate, delete guard) |

## Files
- `pkg/lib/vault/` (library, `DBStore`, `MemoryStore`, fakes, tests)
- `cmd/qa-api/handlers/secrets/` (handlers, tests)
- `db/migrations/007_secrets.sql`
- `docs/technical/platform/secret-vault.md`, `tasks/P-011/`
- append-only: `cmd/qa-api/routes.go` (one field, one line), `pkg/lib/auth/routes.go` (three rule lines), `docs/technical/contracts/CONFIG-KEYS.md` (`QA_VAULT_KEY_VERSION`), `docs/technical/contracts/SCHEMA-ADDENDUM-2.md` (`qa_secret_values`)

## Steps
- [x] read ticket, specs, lessons, P-008 precedent for a migration
- [x] migration 007 with RLS and grants; applied twice on a scratch database; `--verify` ok
- [x] crypto, `Vault` (resolve, cache, store, delete, list, rotate, check), `MemoryStore`, `DBStore`
- [x] gcpsm and KV v2 clients over the standard library, fakes
- [x] handlers, routes, auth rules
- [x] tests per AC, integration tests against Postgres
- [x] docs page, contracts, RESULT.json

## Decisions
- No Secret Manager SDK: `go.mod` is outside the lock (lesson P-017), so `GCPSMHTTP` speaks the REST `:access` endpoint with a `TokenSource` (`MetadataToken` for workloads on Google Cloud).
- `store:` needs a project and `Resolve(ctx, ref)` has none: `vault.WithProject(ctx, id)` or `Config.Project`.
- Key rotation returns the new version and `QA_VAULT_KEY_VERSION` (new config key, appended to CONFIG-KEYS) carries it across restarts. Decrypt never depends on the version; GCM authentication decides.
- Readiness canary is sealed in memory at startup, plus the store's `Ping`. A database canary row would need a project and a tenant (FK and RLS of 005).
- `Rewrap` runs on the connection it was given (owner connection of the I-001 CLI), because RLS hides every row from a service connection with no tenant.
- A repeated `POST` of one name overwrites the row and refreshes `created_at`; `DELETE` is 204 or 404.
- `AC-2` names `/v1/connectors`, which another ticket owns. Covered here: every `/v1/secrets` response, error bodies, audit events, request and vault logs. Connectors keep only `secret_ref` names.
- The ticket names `api/openapi/forge-qa-ext.yaml`; the live `api/openapi` has no such file and the frozen baseline already holds the `/v1/secrets` entries, so no OpenAPI change.

## Blockers
- Lock escapes forced by the new migration, all minimal and mirroring P-008 (006): `pkg/lib/db/models/secrets.go` and one line in `all.go` (the models test needs one model per table), `pkg/lib/db/models/models_test.go` (table count 58 to 59), `pkg/lib/db/schema_test.go` (version list), `db/migrations/README.md` (table row). Without them `go test ./pkg/lib/db/models` is red.
- `cmd/qa-api/router.go` (not in the lock) still builds `routeDeps` without `Secrets`, as for Library and ModelRoutes, so the routes are unmounted until the composition root sets `routeDeps.Secrets` and registers `reg.Register("vault", v.Check)`.

## Verification
- `go test -race -cover ./pkg/lib/vault/ ./cmd/qa-api/handlers/secrets/`: ok, 78.6% and 88.5%
- `DATABASE_URL=<scratch> go test -tags integration -race -cover ./pkg/lib/vault/`: ok, 90.7%
- `go test -tags integration ./pkg/lib/db/`: ok with 007 (applied twice, no-op second run, `--verify`)
- `go test ./cmd/... ./pkg/...`, `make fmt-check vet forbidden`, `golangci-lint run`, `go run ./cmd/docs-check`, gitleaks: ok

## Review
Self-review: values never leave `Vault.Store`/`Resolve`; errors from backends drop URL and body; ciphertext is bound to project and name; rotate is atomic; cache is invalidated on write, delete and rotate; handler errors for non-`ErrInvalid` failures are a generic 500.
