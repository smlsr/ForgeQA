# Compile notes — translation-refund-es-en → twoway (illustrates TwowayCompileResult partitions)

Route selected: `12345-deepl` (features translation+deepl, en-US↔es-ES; CONFIRM the ES-caller direction is supported by this route or use a dedicated `es-caller` route).

| Expectation (scenario) | Partition | twoway test / reason |
|---|---|---|
| t1 transcript WER ≤ 0.15 | agent-side | WER is not expressible in the DSL; computed from `TRANSCRIPT.elements[].text` for caller elements |
| t1 translation judge ≥ 4 | agent-side + native | native `AC1_translation_t1_any` (ContainsAnyI alternates) + `AC1_translation_amount` (regex) as a coarse guard; chrF++/judge run agent-side on the same `translated` field |
| t1 empathy frustration ≥ 0.6 | **unexpressible** | no artifact carries per-turn empathy today → RISK + "add output to E2E" request (suggest `<tid>_empathy.json`, registry entry ready) |
| t1 latency translation_out ≤ 1500 ms | native | `AC1_latency_translation_p95` on STATS `translation_latency_ms` (session aggregate, not per-turn — noted as approximation) |
| t2 agent_assist | **unexpressible** | no agent-assist artifact → same request |
| t3 transcript (overlap turn) WER ≤ 0.2 | native + agent-side | `AC2_transcript_t3_contig` proves the phrase survived barge-in contiguously; WER agent-side |
| t4 analytics_event refund.issued | native (proxy) | `AC4_event_refund_marker` on QA `resolved_primary != "N/A"` — proxy only; exact event needs an analytics artifact |
| t5 empathy trend falling | unexpressible | as above |
| scenario sentiment rising | native (coarse) | `Score_CallerSentiment_Range` presence; trend needs per-turn data |
| scenario routing stay_with_agent | unexpressible | no routing artifact |

Numeric `!=` avoided (DSL limitation). Exact `=` on ASR text avoided in favour of `ContainsI`/`ContainsAnyI`/`RegexMatch`.
