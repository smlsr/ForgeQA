# UnpackToken

Do not write a JWT parser. Import the provided module (stub in `cmd/unpack-stub` for local).

## Claims (pkg/common/claims.go)

```go
type Claims struct {
    TenantID    string // required
    SubTenantID string // optional empty = whole tenant
    Subject     string // user or service id
    Roles       []string // platform_admin | tenant_admin | project_admin | qa | approver | viewer
    ProjectIDs  []string // empty = all projects in tenant for platform_admin only
    Exp         int64
}
```

## HTTP mapping (Chi middleware only)

| Unpack error | HTTP |
|---|---|
| missing/malformed Bearer | 401 |
| expired | 401 |
| tenant empty | 401 |
| role not in route allow-list | 403 |
| project not in token and not platform_admin | 403 |

Body `tenant_id` / `project_id` from client is ignored. Tenant comes from claims. Project comes from path or `X-Forge-Project` header after membership check.

## Stub tokens for tests (`fixtures/data/tokens.json`)

| Token string | Tenant | Sub | Roles | Projects |
|---|---|---|---|---|
| `tok-t1-admin` | t1 | | tenant_admin | * |
| `tok-t1-qa` | t1 | | qa | p-hos |
| `tok-t1-approver` | t1 | | approver | p-hos |
| `tok-t1-viewer` | t1 | | viewer | p-hos |
| `tok-t1-loom` | t1 | | qa | p-loom |
| `tok-t2-qa` | t2 | | qa | p-other |
| `tok-expired` | t1 | | qa | p-hos |
