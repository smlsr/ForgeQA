---
area: platform
ticket: P-007
trigger: self-review
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# set_config(.., true) outlives a released savepoint

**Pattern.** `qa_set_tenant` uses transaction-local settings. When `WithTenant` runs inside an outer transaction (every `dbtest` test), GORM turns it into a savepoint, and the settings stay after the savepoint is released. My first version read the "previous" values after it had already set the new ones, so a bare query after `WithTenant` still saw the tenant's rows.

**Rule.** In any helper that sets transaction-local state, capture the previous values before setting, and put them back on success when the connection is already in a transaction (`gorm.TxCommitter`).

**Check.** `TestRLS_AC5_TenantSettingsDoNotOutliveTheCall` and `TestRLS_AC5_WithSystemDoesNotLeaveTheProjectDoorOpen` run a bare query after the helper and expect no rows.
