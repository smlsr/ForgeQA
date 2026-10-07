---
area: connectors
ticket: C-003
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Keep email addresses out of fixture bodies that a cassette records

**Pattern.** A fake Bitbucket server returned a commit author as `Name <name@example.org>`. The cassette scrubber runs `redact.String` over every body, and the JSON-escaped form (`\u003cname@example.org\u003e`) was masked in the middle of the escape sequence, so the recorded body was no longer valid JSON and the test failed with `invalid character '*' in string escape code`.

**Rule.** Fixtures that are recorded into a cassette carry no email address, card-like digit run (13 or more digits in a row, hashes included) or token-shaped text. Use `Name <noreply>` for a raw author and hex shas with isolated digits.

**Check.** Record with `QA_VCR_RECORD=1`, then replay with `go test`; both pass and `grep -c '\*\*\*' testdata/*.yaml` shows no mask inside a JSON string you parse.
