---
title: Secret vault
ticket: P-011
audience: technical
related: [P-007, P-008, P-013, C-001, C-008]
updated: 2026-10-07
---
# Secret vault

`pkg/lib/vault` is the one mechanism every later ticket uses for a credential. The repo, logs, bus, renders and exports never hold a value: a connector, notification or model route stores a **reference** (`secret_ref`), and the vault turns it into a value at the moment of use, registers that value with the log redactor, and keeps it in memory for five minutes. `*vault.Vault` implements `ports.SecretResolver`.

## How it works

```mermaid
flowchart TD
  caller[connector, notifier, model router] -->|"Resolve(ctx, ref)"| vault[vault.Vault]
  vault --> cache{cache hit under 5 min?}
  cache -->|yes| value[value]
  cache -->|no| scheme{scheme}
  scheme -->|store:name| store[(qa_secret_values<br/>AES-256-GCM)]
  scheme -->|env:VAR| env[process environment]
  scheme -->|gcpsm:projects/x/secrets/y/versions/z| gcp[Secret Manager REST]
  scheme -->|vault:path#key| kv[HashiCorp KV v2]
  store --> open[open with master key<br/>AAD = project_id/name]
  open --> redact[redact.RegisterSecret]
  env --> redact
  gcp --> redact
  kv --> redact
  redact --> value
  api[POST /v1/secrets] -->|"Store: seal, write, invalidate"| store
  api2[DELETE /v1/secrets/name] -->|"guard: connectors, notifications"| store
```

### References

| Reference | Source | Notes |
|---|---|---|
| `store:<name>` | `qa_secret_values` of the request's project | Needs a project: `vault.WithProject(ctx, id)`, or `Config.Project` (qa-api passes `auth.ProjectFrom`). |
| `env:<VAR>` | `Config.Getenv` | An unset or empty variable is `ErrNotFound`. |
| `gcpsm:projects/<p>/secrets/<s>/versions/<v>` | Secret Manager `:access` REST call (`GCPSMHTTP`) | Standard library only, no SDK in `go.mod`. The token comes from `MetadataToken` (the workload's service account) or any `TokenSource`. |
| `vault:<path#key>` | HashiCorp Vault KV v2 (`KVHTTP`) | The first path segment is the mount: `secret/forge-qa/jira#token` reads `GET /v1/secret/data/forge-qa/jira` with `X-Vault-Token`. |

An empty reference or an unknown scheme is `ErrInvalid` (`ports.ErrInvalid`); a missing secret is `ErrNotFound` (`ports.ErrNotFound`). A backend failure returns a short error that holds neither the URL nor the response body.

### Encryption

Each value is sealed with AES-256-GCM: a fresh 12 byte random nonce per write, the additional authenticated data is `project_id|name`, and the row stores `ciphertext` (value plus tag), `nonce` and `key_version`. A row copied to another name or project fails to open (`ErrDecrypt`). Values are limited to 64 KiB; names are 1 to 128 letters, digits, `.`, `-` or `_`, starting with a letter or digit.

The master key is 32 random bytes as standard base64. `QA_VAULT_KEY_REF` (default `env:QA_VAULT_MASTER_KEY`) is itself a reference, so it may be `env:`, `gcpsm:` or `vault:`; `store:` is refused. `vault.NewFromEnv` loads it, `vault.GenerateKey()` makes one (`forge-qa vault keygen` in I-001 calls it).

### Cache

A resolved value is cached for `DefaultCacheTTL` (5 minutes, key `project|ref` for `store:` and `ref` otherwise). `Store`, `Delete`, `Rotate` and `Invalidate` drop the entry, so an overwrite or a delete is visible at once in the same process. Another process sees it after its own TTL. `Config.CacheTTL < 0` turns the cache off.

### Rotation

`Vault.Rotate(ctx, newKey)` opens every row with the current key and seals it again under `newKey` with `key_version + 1`, in one transaction (`SELECT ... FOR UPDATE`, then `UPDATE`). One unreadable row aborts the whole rotation and nothing changes. Afterwards the old key cannot decrypt anything. Rotation runs on the owner connection (the I-001 CLI), because row level security would show a service connection no rows. The operator then points `QA_VAULT_KEY_REF` at the new key and sets `QA_VAULT_KEY_VERSION` to the version `Rotate` returned, so new rows carry the right version after a restart. Decryption does not depend on the version number: GCM authentication decides.

### Delete guard

`Delete` refuses with `*InUseError` (HTTP 409) while a row of `qa_connectors.secret_ref` or `qa_notifications.target_ref` equals `store:<name>` or `<name>`. The message names them, for example `secret jira is used by connector jira-prod, notification slack/run.failed`. The check and the delete share one transaction. A name that does not exist is `ErrNotFound` (HTTP 404), so a repeated DELETE is safe.

### Redaction

Every value `Resolve` returns, every value `Store` accepts, and the master key itself are passed to `redact.RegisterSecret`, so `redact.String` and the redacting log writer mask them from then on. The vault logs `vault_resolve`, `vault_store`, `vault_delete`, `vault_rotate` at debug level with the scheme or the secret *name*, never a reference body or a value. `vault.Fake` (map backed `SecretResolver`), `FakeGCPSM` and `FakeKV` are the test doubles; the in-memory `MemoryStore` replaces the database.

## Interfaces

| Interface | Where | Roles |
|---|---|---|
| `GET /v1/secrets` | `cmd/qa-api/handlers/secrets` | project_admin and above; `{"items":[{"name","createdAt"}]}` |
| `POST /v1/secrets` `{name, value}` | same | project_admin and above; `201 {name, createdAt}`; the value is never echoed; same name overwrites |
| `DELETE /v1/secrets/{name}` | same | project_admin and above; `204`, `404` when absent, `409` naming the connector |
| `vault.Vault` | `pkg/lib/vault` | `Resolve`, `Store`, `Delete`, `List`, `Rotate`, `Invalidate`, `Check` |

The project always comes from the verified `X-Forge-Project`; tenant and project keys in a body are dropped. Create and delete are audited (`secret.created`, `secret.deleted`) with the secret name only. Errors use the standard `{code, message}` body: 422 for a bad name or an empty value, 400 for malformed JSON or an unknown field, 409 for the delete guard. Idempotent replays of POST (`Idempotency-Key`) hold the response without the value.

The routes are listed in `pkg/lib/auth/routes.go` and registered by `registerRoutes` from `routeDeps.Secrets`; the wire shape is the `/v1/secrets` entry of `FORGEQA/spec/openapi/forge-qa-ext.yaml` (the live `api/openapi` has no ext file yet, so this ticket adds no OpenAPI change).

## Data

`qa_secret_values (project_id, name, ciphertext, nonce, key_version, created_at)` from `db/migrations/007_secrets.sql`, primary key `(project_id, name)`, forced row level security like every project table. `qa_secret_refs` (002) gets one row per stored secret (`vault_key = 'store:<name>'`). See `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`.

## Config keys

| Key | Default | Meaning |
|---|---|---|
| `QA_VAULT_KEY_REF` | `env:QA_VAULT_MASTER_KEY` | Reference of the base64 master key. |
| `QA_VAULT_KEY_VERSION` | `1` | Version stamped on new rows. |

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| `vault: master key is not configured` | no key at startup | `store:` and write operations fail; `env:`, `gcpsm:`, `vault:` still resolve; `/readyz` `vault` check fails |
| `ErrDecrypt` on a stored secret | wrong master key, altered row, row moved to another name | resolve fails; nothing is returned; readiness stays green until the canary itself fails |
| Rotation aborted | a row did not open with the current key | transaction rolled back, key and rows unchanged |
| Backend unreachable | Secret Manager or Vault down | short error without URL or body; cached values keep serving for up to 5 minutes |

## Observability

Readiness check `vault` is `Vault.Check`: a canary sealed at startup must open with the current master key, and a store that offers `Ping` (the database one does) must answer. The composition root registers it with `reg.Register("vault", v.Check)`. The canary lives in memory, because a database row would need a project and a tenant. Logs carry `service`, `module`, `req_id`, `tenant_id`, `project_id` through the request logger; vault lines add `event`, `scheme` or `secret`.

## How to run it

```bash
go test ./pkg/lib/vault/... ./cmd/qa-api/handlers/secrets/...
# against Postgres (make compose-up, make schema)
go test -tags integration ./pkg/lib/vault/...
```
