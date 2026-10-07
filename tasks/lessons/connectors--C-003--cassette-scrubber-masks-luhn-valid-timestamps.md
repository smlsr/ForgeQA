---
area: connectors
ticket: C-003
trigger: self-review
severity: low
status: new
seen-before: [quality--W-030--redact-masks-long-digit-runs]
date: 2026-10-07
---
# A cassette's response body can lose a number to the card-number redactor

**Pattern.** The `testutil` scrubber runs `redact.String` over every recorded response body. Bitbucket Data Center sends epoch milliseconds (13 digits); about one value in ten passes the Luhn check and is rewritten to asterisks, which turns the recorded JSON into invalid JSON. The test then failed on replay with `invalid character '*'`, while the live path was fine.

**Rule.** When a connector test serves or records JSON with 13 to 19 digit numbers (epoch milliseconds, ids), pick fixture values that fail the Luhn check, or record a field as a string. Do not edit the shared harness from a vendor ticket; report the limit to the owner of `pkg/lib/connectors/testutil`.

**Check.** Replay the cassette once without `QA_VCR_RECORD`; `grep -n '\*\*\*' testdata/*.yaml` prints nothing.
