---
area: quality
ticket: W-030
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Format numbers before they pass through redact.String

**Pattern.** A failure detail printed a float with `%g` (`174.49999999999994`). `redact.String` reads a run of 16 digits as a card number and masked it (`174.**********9994`), so the message was unreadable.

**Rule.** Round numbers for human text (`%.6g`) before the text goes through `redact.String`, and never rely on a long digit run surviving redaction.

**Check.** A test that expects a measured value in an error or detail string compares it against a short, rounded form.
