## Why
Customers on the ES trunk hear untranslated agent speech whenever the agent talks over them, a barge-in. Support logged 31 such calls last month, and two enterprise accounts have asked for a fix before renewal. Real-time translation is the main reason these customers pick the ES trunk, so every dropped utterance is a visible failure. Fixing it keeps the translated channel reliable during overlapping speech and removes a recurring escalation from the support queue. The change is customer visible.

## What
In the translation service of the voice platform, keep translating the agent channel while the customer channel is active. Attribute overlapping speech to the correct party in the transcript. When the translation provider is down, let the call continue untranslated and emit an analytics event. No change to the PT-BR routing.

## Acceptance Criteria
- [ ] AC-1: Given an EN agent and an ES customer on an active call, when the agent begins speaking 3 s after the customer starts, then the ES translation of the agent's utterance is delivered within 1500 ms of the agent's utterance end.
- [ ] AC-2: Given overlapping speech of at least 700 ms, when both parties are transcribed, then each channel's transcript is attributed to the correct party with WER at most 15%.
- [ ] AC-3 (negative): Given the translation service returns HTTP 503, when a turn ends, then the call continues untranslated and a `translation.degraded` analytics event is emitted within 2 s.
- [ ] AC-4 (declined): Given a barge-in during a hold, when the call resumes, then the first utterance is translated.
- [ ] AC-5 (edge, proposed): Given a barge-in of 100 ms, when the turn ends, then no translation is attempted for the overlap.
- [ ] AC-6 (nfr): p95 translation latency is below 800 ms at 50 concurrent calls for 10 min.

## Technical Details
- Services / modules: cmd/translation, pkg/sip-media
- API contract: none, no public HTTP change
- Config keys / secrets (names only): TRANSLATION_BARGE_IN_ENABLED

## Environment & Test Data
- Environment: staging
- Test data: Synthetic EN/ES conversation set `translation-refund-es-en`; no production recordings.

## Dependencies, Risks & Links
- Risks: Shared staging SIP trunk; run overlapping-speech tests one at a time.
- Link: [Design](https://example.com/wiki/barge-in)
