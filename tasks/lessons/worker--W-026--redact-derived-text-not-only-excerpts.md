---
area: worker
ticket: W-026
trigger: self-review
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# Redact text derived from a failure message, not only the excerpt that quotes it
**Pattern.** The learner redacted the evidence excerpts of a proposal but built the failure signature, and with it the drafted MEMORY entry, the strategy note and the dedupe signature, from the raw message. A message that carried a bearer token would have been copied into `qa_strategy_proposals.draft` and, after approval, into MEMORY.
**Rule.** Redact at the point a raw message enters a detector, before it is normalised, hashed or interpolated into any draft. Everything downstream (signatures, summaries, facts, memory bodies) then inherits a safe string. Test the draft fields, not just the evidence.
**Check.** `TestLearn_AC5_evidenceIsRedactedAndShort` feeds a failure message with a bearer token and asserts it appears in no evidence excerpt, memory body, note, summary, fact or signature.
