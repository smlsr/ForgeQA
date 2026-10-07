# GATE-P01 — retry count default in settings
Issue Type: Story
Layer: backend
Systems: forge-qa/platform
Forge Mode: feature

## Why
Support agents lose time when the default retry value is not visible in the settings page, so they open a ticket for every failed call. Showing the default and letting an admin change it removes that ticket volume, keeps behaviour consistent across tenants and gives the team a way to reason about failures without reading the code. The change is small but it affects every customer on the voice platform every day.

## What
Add a retry-count row to the settings page with a default of 30, persist it per tenant through the settings API, and read it in the call-setup path so a changed value takes effect on the next call.

## Acceptance Criteria
- AC-1: Given the settings page, when an admin opens it, then the retry-count row shows 30 as the default value.
- AC-2: Given an admin sets retry-count to 5, when the page is reloaded, then the row shows 5 and GET /settings returns retryCount 5.
- AC-3 [negative]: Given retry-count 0, when the admin saves, then the API answers 422 and the stored value is unchanged.

## Environment
local-compose
