---
title: packages/platform
ticket: U-018
audience: technical
related: [U-020, U-016, U-017, U-001]
updated: 2026-10-06
---
# packages/platform

`@forge-qa/platform` is the framework-free layer under every console screen: the HTTP client, session handling, server-sent events, telemetry, feature flags and a small `Result` type. It depends on nothing else in the repository, so the same code can later run in a Chrome extension worker. Screens and API hooks reach the network only through it.

Import by subpath, never from a barrel: `@forge-qa/platform/http`, `/auth`, `/sse`, `/telemetry`, `/flags`, `/result`, `/utils`, `/react`. The package exports TypeScript source, so Vite, Vitest and `tsc` read it directly and there is no build step.

## How it works

```mermaid
flowchart LR
  page["screen / API hook"] --> http["http client"]
  http -->|"Bearer, X-Forge-Project, traceparent"| api["qa-api /v1/*"]
  http -->|"401"| unauth["onUnauthorized"]
  unauth --> auth["auth core"]
  auth -->|"sign-out hook"| caches["clear query caches"]
  auth --> store["session adapter"]
  http --> tel["telemetry"]
  page --> sse["sse"]
  sse -->|"stream()"| http
```

Everything that touches the outside world is injected: `fetch`, the token provider, the project provider, the storage adapter and the telemetry adapter. Nothing reads `window` unless you hand it over (`webSessionAdapter` defaults to `sessionStorage` and falls back to memory when storage is blocked).

### Result

`Result<T, E>` is `{ ok: true, value }` or `{ ok: false, error }`. Helpers: `ok`, `err`, `map`, `mapErr`, `andThen`, `unwrapOr`, `match`, `fromPromise`, `all`. The HTTP client never throws; it returns `Result<T, ApiError>`.

### HTTP client

`createHttpClient({ fetch, baseUrl, getToken, getProject, telemetry, onUnauthorized })` returns `get`, `post`, `put`, `patch`, `delete` and `stream`.

- Each request carries `Authorization: Bearer <token>` (when there is a token), `X-Forge-Project` (when there is a project) and `traceparent` (from the telemetry adapter).
- `post(path, schema, body, { idempotencyKey: true })` adds an `Idempotency-Key`; a string value is sent as given.
- The caller passes a schema, which is anything with `safeParse` or `parse` (a Zod schema from `@forge-qa/contracts` fits). A body that is not JSON or does not match the schema is a `Parse` error.
- Error mapping: 401 `Unauthorized`, 403 `Forbidden`, 404 `NotFound`, 409 `Conflict`, 422 `Validation`, 429 `RateLimited` (with `retryAfterMs`), other 4xx `BadRequest`, 5xx `Server`, a thrown `fetch` `Network`, an abort `Aborted`. Each error carries `method` and `path` (the path as given, without the query string) plus the server's `code` and `message`.
- Only idempotent `GET`s are retried, only on 502, 503 and 504, up to two more times, with 250 ms, 500 ms backoff (capped at 4 s). Nothing else is retried.
- On 401 `onUnauthorized` runs once for that response, then the call resolves to `err(Unauthorized)`. A throwing hook is swallowed.
- Lists: `getPage`, `iteratePages` and `collectItems` follow `{ items[], nextCursor }`.
- `stream(path)` is an authorised `GET` that returns the raw `Response` for SSE. It is never retried.

### Auth

`createAuth({ storage, exchangeApiKey, onSignOut, onProjectChange })` owns the token. It keeps the token in a closure and exposes only `getToken()`, so the state that React reads (`status`, `projectId`, `expiresAt`) never contains it.

```mermaid
stateDiagram-v2
  [*] --> loading
  loading --> signed_in: restore() finds a valid session
  loading --> signed_out: restore() finds none or an expired one
  signed_out --> signed_in: signInWithApiKey() / setToken()
  signed_in --> signed_out: signOut() / handleUnauthorized() / token expired
```

- `signOut` clears memory and storage, then runs `onSignOut`. Wire the hook to clear the TanStack Query cache and stores. A second call while signed out does nothing, so the hook runs once however many requests hit a 401.
- `selectProject` stores the choice and calls `onProjectChange`, where the app invalidates every query.
- `exchangeApiKey` is a function you supply, because the API-key login endpoint is not in the OpenAPI files yet.
- Adapters: `webSessionAdapter` (memory first, mirrored to `sessionStorage`; a closed tab drops it) and `extensionStorageAdapter(area)` for a future extension, which takes a `chrome.storage`-style area.

### SSE

`openSse({ source: client, path, schema, onEvent, onStatus })` reads `text/event-stream` through `client.stream()`, so it sends the same auth headers as any request. A native `EventSource` cannot set them, which is why the parser is ours.

```mermaid
stateDiagram-v2
  [*] --> connecting
  connecting --> open: response 200
  open --> reconnecting: stream ends
  open --> stale: no bytes for 45 s
  stale --> reconnecting: after backoff
  reconnecting --> open: response 200 with Last-Event-ID
  connecting --> closed: 401, 403, 404 or close()
  open --> closed: close()
```

- The last event `id` goes out as `Last-Event-ID` on every reconnect.
- Any bytes, including `: ping` comments, reset the 45 s heartbeat timer (`heartbeatTimeoutMs`). When it fires the status becomes `stale`, the connection is cancelled and a reconnect follows.
- Backoff doubles from 1 s to 30 s and resets once data flows. A `retry:` field from the server overrides it.
- 401, 403, 404, 409, 422 and other 4xx close the stream for good. Network errors, 429 and 5xx retry.
- Each event's `data` is parsed as JSON and checked with the schema. A bad event is reported through `onError` and skipped; the stream continues. Events named `heartbeat` or `ping` are not delivered.
- `createSseStore` wraps a connection for `useSyncExternalStore`: it opens with the first subscriber and closes with the last.

### Telemetry

`@forge-qa/platform/telemetry` is the only module that imports `@opentelemetry/*`.

| Function | Use |
|---|---|
| `init({ serviceName: 'forge-qa-console', otlpUrl })` | Start the web tracer. Without `otlpUrl` spans are created but not exported. A second call is ignored until `shutdown()`. |
| `span(name, attrs, fn)` | Run `fn` in an active span. A throw or rejection marks it failed and is rethrown. |
| `event(name, attrs)` | Event on the active span, or a one-off span. |
| `error(err, attrs)` | Record an exception on the active span, or on a one-off `error` span. |
| `pageView(route, attrs)` | One `page_view` span. Pass the route template, not the URL. |
| `httpTelemetry()` | Adapter for the HTTP client: one `http.client` span per request, its context sent as `traceparent`. |

Attributes follow `docs/technical/contracts/OTEL.md`: at most five per span. Keys that look like secrets (`token`, `authorization`, `secret`, `password`, `email`, `api_key`, `cookie`) are dropped, and `Bearer …` strings and email addresses are redacted from values and exception messages. The client span uses a route template (`/v1/runs/:id`), never the concrete path.

An ESLint rule in `packages/platform/eslint.config.mjs` fails any file in the package outside `src/telemetry` (and its tests) that imports `@opentelemetry/*`, with the message `import telemetry through @forge-qa/platform/telemetry`. A second rule keeps React and `react-dom` inside `src/react`.

### Flags

`createFlags({ config, env })` reads typed flags from the `flags` object of the `/v1/config` payload, then from env variables named `VITE_FLAG_<KEY>` (the key upper-cased, other characters as `_`), then the default you pass. Getters: `bool`, `string`, `number`, `oneOf`, `has`. Booleans accept `true/false`, `1/0`, `yes/no`, `on/off`. A value of the wrong type falls back to the default.

### React subpath

Only `@forge-qa/platform/react` imports React.

| Export | Purpose |
|---|---|
| `HttpClientProvider`, `useHttp()` | API hooks get the client from context. `useHttp()` throws outside the provider. |
| `AuthProvider`, `useSession()` | `status`, `projectId`, `expiresAt` and the actions `signInWithApiKey`, `selectProject`, `signOut`. No token. |
| `useSSE({ path, schema, onEvent, enabled })` | Returns `{ status, lastEventId }`. `enabled: false` keeps the stream closed. |

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Package | `@forge-qa/platform` | Subpaths `result`, `utils`, `http`, `auth`, `sse`, `telemetry`, `flags`, `react` |
| HTTP | every `/v1/*` path | Client only; no server change |
| Header out | `Authorization`, `X-Forge-Project`, `Idempotency-Key`, `traceparent`, `Last-Event-ID` | See `FORGEQA/spec/UNPACK_TOKEN.md` for the token and project rules |
| Storage | `sessionStorage` key `forge-qa.session` | Token, project id, expiry; web adapter only |

## Data

No persisted data beyond the session record above. Telemetry leaves the browser as OTLP/HTTP spans to the URL given to `init`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `otlpUrl` (argument to `init`) | none: no export | browser | no |
| `heartbeatTimeoutMs` (SSE option) | 45000 | per stream | no |
| `VITE_FLAG_<KEY>` | unset | build | no |

No server config key is added.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Token rejected (401) | `onUnauthorized`, session cleared, caches cleared, `err(Unauthorized)` | The screen shows its sign-in state |
| API returns 502/503/504 on a GET | Up to two retries, then `err(Server)` | A `Server` error with status and path |
| Response does not match the contract | `err(Parse)`, details attached | Contract drift shows as a `Parse` error, not a crash |
| SSE connection drops | Status `reconnecting`, resume from the last event id | Live chips pause, then continue |
| SSE silent for 45 s | Status `stale`, then a new connection | A stale indicator until data returns |
| `sessionStorage` blocked | Session lives in memory only | The user signs in again after a reload |
| Collector unreachable | Spans are dropped; the app is unaffected | Missing traces in Datadog |

## Observability

Spans: `http.client` (one per request), `page_view`, and anything the app opens with `span()`. Nothing logs tokens, secrets or email. The package writes no console output.

## Run and test locally

```bash
pnpm install
pnpm --filter @forge-qa/platform test
pnpm --filter @forge-qa/platform lint typecheck
```

The React subpath is tested with server rendering (`react-dom/server`), not a browser DOM: the catalog's `jsdom` needs Node 22.22 or newer, and this package keeps `pnpm install` working on older Node 22 releases.
