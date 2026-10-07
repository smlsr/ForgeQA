# HOS-42 — Real-time ES↔EN translation must survive agent barge-in
Forge Mode: feature
Forge Repo: https://github.com/ttec/humanifyos-voice
Components: translation, sip-media

## Context
Customers on the ES trunk see untranslated agent speech when the agent talks over them (barge-in). Design: https://ttec.atlassian.net/wiki/x/abc.

## Acceptance Criteria
- [ ] AC-1: Given an EN agent and an ES customer on an active call, when the agent begins speaking 3 s after the customer starts, then the ES translation of the agent's utterance is delivered within 1500 ms of the agent's utterance end.
- [ ] AC-2: Given overlapping speech of ≥ 700 ms, when both parties are transcribed, then each channel's transcript is attributed to the correct party with WER ≤ 15%.
- [ ] AC-3 (negative): Given the translation service returns HTTP 503, when a turn ends, then the call continues untranslated and an `translation.degraded` analytics event is emitted within 2 s.

## Non-Functional Requirements
- [ ] NFR-1: p95 translation latency < 800 ms at 50 concurrent calls for 10 min.

## Environment
staging

## Test Data
Synthetic EN/ES conversation set `translation-refund-es-en`; no production recordings.

## Out of Scope
PT-BR routing.
