**Voice replay — Order status with a PIN** · route `12345` · **pass**

Classification: **pass**
Call: transaction `CAmock0001`, server `srv-0001@0.0.0.0`, client `cli-0001@0.0.0.0`

Acceptance criteria:
- `AC-1`: **pass** (3 tests)
- `AC-2`: **pass** (1 test)
- `AC-3`: **pass** (2 tests)

Failed assertions:
- none

Scores: ttec_pq_score 82, csat_score 4, cr_score 90, caller_sentiment 70, sentence_error_analysis error rate 0.0%, word_error_analysis error rate 2.5%
QA: dead_air_time 3, hold_time 0, non_responsive false, intent_primary order_status, greeting true, transferred false
Stats: legs 2, errors 0, e2e_latency_ms 940 ms, session cli-0001 rtp_rx 640, session cli-0001 rtp_tx 702, session cli-0001 dtmf_count 0, session cli-0001 tts_ttfa_ms 395 ms, session srv-0001 rtp_rx 700, session srv-0001 rtp_tx 650, session srv-0001 dtmf_count 5, session srv-0001 translation_time_max_ms 220 ms, session srv-0001 tts_ttfa_ms 410 ms

Replay: https://console.example.test/runs/01JFAKERUN/replay
