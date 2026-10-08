---
ticket: P-012
prompt: IMPLEMENT P-012
branch: warp/P-012-FQA-280
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:20
---
# P-012 — Object store adapter (S3/GCS/fs), evidence keys, artifact index, signed URLs

## Goal
One adapter (`pkg/lib/objstore`) for evidence bytes on MinIO, GCS or a folder; one write path (`pkg/lib/evidence`) with the fixed key scheme, streamed SHA-256, `qa_artifacts` index and a TTL sweeper; two authenticated routes (`GET /v1/artifacts/{id}`, `GET /v1/runs/{id}/artifacts`) and the public fs token route; a readiness canary and the MinIO bucket bootstrap.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestEvidence_AC1_saveWritesTheKeyedObjectAndTheIndexRow`, `TestEvidence_AC1_DBIndex_saveInsertsTheRowAndTenantsAreIsolated` (integration), `TestArtifacts_AC1_getRedirectsToASignedURLThatDownloadsIdenticalBytes`, `TestArtifacts_AC1_endToEndOnMinIOAndPostgres` (integration: compose MinIO + Postgres), plus keys, upsert, validation, fs streaming, list, token route | `go test ./pkg/lib/evidence/... ./cmd/qa-api/handlers/artifacts/... -run AC1` and `go test -tags integration ... -run AC1` | pass |
| AC-2 | `TestArtifacts_AC2_anotherProjectsArtifactIsNotFoundAndNothingIsSigned` (recording store: zero SignedURL calls), `_runArtifactsOfAnotherProjectAreNotFound`, `_authenticationIsRequired` | `go test ./cmd/qa-api/handlers/artifacts/... -run AC2` | pass |
| AC-3 | `TestEvidence_AC3_aSixtyMiBUploadStreamsInUnderSixteenMiB` (fs: 60 MiB, `TotalAlloc` delta < 16 MiB, digest equals an independent one); `TestObjstore_AC5_s3UploadsInPartsAndKeepsMemoryFlat` (s3: peak heap growth < 16 MiB, 12 parts) | `go test ./pkg/lib/evidence/... ./pkg/lib/objstore/... -run 'AC3\|KeepsMemoryFlat'` | pass |
| AC-4 | `TestEvidence_AC4_anApprovedAssetKeepsItsEvidenceAndAnUnreferencedOneIsDeleted`, `_DBIndex_sweeperKeepsReferencedEvidenceAndDeletesTheRest` (approved asset, accepted manual review kept; retired asset, rejected review, plain deleted), TTL boundary, project override, failed delete retried | `go test ./pkg/lib/evidence/... -run AC4` (+ `-tags integration`) | pass |
| AC-5 | `TestObjstore_AC5_conformanceSuiteRunsOnEveryStore` (fs, s3 fake server, gcs fake), `_S3AgainstMinIO_conformanceAndSignedURL` (integration), key scheme, streaming digest, signed URL, list pagination, canary, config; `TestEvidence_AC5_portsEvidenceConformance` | `go test ./pkg/lib/objstore/... ./pkg/lib/evidence/...` and `go test -tags integration ...` | pass |

## Files (all inside the lock units or the append-only list)
- `pkg/lib/objstore/` — `Store` (= `ports.ObjectStore`), `FS`, `S3`, `GCS`, `Config`/`New`, `Check`, `ContentType`, `ValidKey`, in-process S3 and GCS fakes for tests.
- `pkg/lib/evidence/` — `Key`, `ManualKey`, `Service` (`ports.Evidence`), `Index` (`DBIndex`, `MemoryIndex`), `Sweeper`.
- `cmd/qa-api/handlers/artifacts/` — `Mount`, `MountPublic`, tests.
- `deploy/compose/minio/` — `docker-compose.minio.yml`, `init.sh`; one line in `deploy/compose/docker-compose.yml` include list.
- Append-only: `cmd/qa-api/routes.go` (field + `Mount` line), `cmd/qa-api/wire.go` (`registerObjectStore`), `pkg/lib/auth/routes.go` (two rules), `api/openapi/forge-qa.yaml`, `db/migrations/010_artifacts.sql` (+ README row), `docs/technical/contracts/SCHEMA-ADDENDUM-2.md` (section), `go.mod`/`go.sum` (aws-sdk-go-v2 s3, config, credentials, feature/s3/manager; cloud.google.com/go/storage).
- `docs/technical/platform/object-store-adapter-s3-gcs.md`, `tasks/P-012/`.

## Steps
- [x] 1. Plan, read ticket, ports, auth chain, migrations.
- [x] 2. `objstore`: keys, fs, s3, gcs, config, canary; unit tests with in-process fakes; MinIO integration test.
- [x] 3. `evidence`: keys, Service, MemoryIndex, DBIndex, Sweeper; unit and integration tests.
- [x] 4. Migration 010 + schema addendum.
- [x] 5. Handlers, route table rules, `routes.go`, readiness registration, OpenAPI.
- [x] 6. Compose bucket bootstrap, run against the compose MinIO.
- [x] 7. Technical page.
- [x] Verify: every AC command, `go test ./...`, vet, golangci-lint, forbidden, gitleaks, docs-check.
- [x] RESULT.json.

## Decisions
- **Package layout.** The three stores live in one package (`objstore`) so `New` can pick one without an import cycle; `Store` and `Object` are aliases of `ports.ObjectStore` and `common.ObjectInfo`, so every ticket that already codes to the port gets the real store with no change. `SignedURL` keeps the port's `ctx` argument (the ticket text omits it).
- **Streaming.** S3 uses the SDK upload manager with 5 MiB parts and concurrency 1 (a non-seekable body cannot be signed over plain HTTP any other way); GCS uses a 4 MiB chunk; fs copies 32 KiB at a time. `Put` returns the digest it hashed on the way, so nobody re-reads an upload. `Get`/`Head` do not return a digest (S3 and GCS would need it known before the upload starts); the index holds it.
- **`ArtifactRef.contentType`.** The ticket lists it, `common.ArtifactRef` (P-003) has no such field and is outside the lock. The content type is derived from the extension where it is needed (`objstore.ContentType`, and `contentType` in the list response).
- **`created_at` and the unique index.** `qa_artifacts` has no timestamp, which the sweeper needs, and no uniqueness, so a retried save would add a second row. Migration 010 adds `created_at`, the requested `qa_artifacts_run_kind`, and a unique `(run_id, object_key)` that turns a repeated save into an update. Nothing wrote the table before this ticket, so the unique index cannot fail on existing data.
- **Index seam.** `evidence.Index` is project scoped. `DBIndex` runs `db.WithTenant` when claims are on the context (qa-api) and `db.WithSystem(project)` otherwise (worker, sweeper), so row level security decides in both. The sweeper takes a `Projects` func rather than listing projects itself, because no tenant may list every project; the poller job (C-007) supplies it.
- **What "referenced" means.** An approved, not retired `qa_test_assets.object_key`, or a `qa_manual_evidence.object_key` whose review's queue item is `accepted`. Manual evidence saved with `SaveManual` therefore survives acceptance.
- **Access to an artifact.** The two routes are not `Project: true`: a caller of the console may not know the project of an artifact id. The handler looks the artifact up (row level security already hides other tenants) and applies the same decision as `auth.Project` (tenant, then tenant/platform admin, token project or membership) to the artifact's project; a project named in `X-Forge-Project` must match. Any refusal is the same 404, and `SignedURL` is called only after it passes.
- **fs downloads** are streamed with `attachment`, `nosniff` and `CSP: sandbox`, never inline, so an uploaded html file cannot run in the API origin.
- **Public fs route.** `GET /v1/objects/{token}` must answer without a bearer token, and `registerRoutes` only sees the bearer group. `artifacts.MountPublic` is exported for the composition root, next to the `routeDeps.Artifacts` field the library and model routes use the same way. Neither is wired in `main.go` yet (no process builds a store or an index there until W-001 and the poller land).
- **Object store wiring.** `registerObjectStore` adds the readiness check; `loadRouterOptions` is not mine, so qa-api's process start still does not build a store. Recorded as a blocker below.
- **GCS verification.** There are no GCP credentials here: the `gcs` store is tested against an in-memory bucket behind an internal interface and the real client wrapper is compile-checked only.

## Blockers
- `cmd/qa-api/main.go` / `router.go` do not build an object store, an `evidence.DBIndex` or call `MountPublic` yet; the pieces and their tests are ready. Whoever owns the qa-api composition root adds three lines: `objstore.New(ctx, objstore.ConfigFromEnv(os.Getenv), secrets)`, `registerObjectStore(reg, store)`, and `Artifacts: artifactsapi.Config{...}` plus `artifactsapi.MountPublic(r, cfg)` in `routerOptions.Public`.
- C-007 schedules `Sweeper.Run` as `evidence_ttl` and adds that kind to `qa_schedules` (not in this lock).

## Verification
- `go test -race ./pkg/lib/objstore/... ./pkg/lib/evidence/... ./cmd/qa-api/...` ok; `go test ./...` ok.
- `go test -tags integration ./pkg/lib/objstore/... ./pkg/lib/evidence/... ./cmd/qa-api/handlers/artifacts/...` ok against compose MinIO (`localhost:9000`, bucket `forge-qa-evidence` created by `minio-init`) and a scratch database with migrations 001 to 010 applied (`scripts/install-schema.sh`, `--verify` ok).
- `make fmt-check vet forbidden`, `golangci-lint run` (with and without the `integration` tag), `gitleaks`, `go run ./cmd/docs-check`: clean.
- `docker compose run --rm --no-deps minio-init` twice: bucket created, second run exits 0.

## Review
Self-reviewed the full diff: inside lock units and append-only files; errors wrapped with `%w` and mapped to `ports` sentinels; no artifact bytes, tokens or secret values logged; no TODO without a ticket id; tests that fail when the code is wrong (forged token, cross-project id, wrong declared size, failing index insert, failed object delete).

## Re-plans
<!-- none -->
