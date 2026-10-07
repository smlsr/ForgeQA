**Voice replay — Order status with a PIN** · route `12345` · **fail**

Classification: **product** — assertion failed with every artifact present
Call: transaction `CAmock0001`, server `srv-0001@0.0.0.0`, client `cli-0001@0.0.0.0`

Acceptance criteria:
- `AC-1`: **fail** (3 tests, 1 failed)
- `AC-2`: **pass** (1 test)
- `AC-3`: **fail** (2 tests, 1 failed)

Failed assertions:
- `AC-3` · twoway native `CSAT_Min` (SCORE analysis.csat_score.score >=): have `2`, expected `4`
- `AC-1` · agent wer `caller turn 4`: measured 0.31, threshold 0.15

Scores: ttec_pq_score 82, csat_score 4, cr_score 90, caller_sentiment 70, sentence_error_analysis error rate 0.0%, word_error_analysis error rate 2.5%
QA: dead_air_time 3, hold_time 0, non_responsive false, intent_primary order_status, greeting true, transferred false
Stats: legs 2, errors 0, e2e_latency_ms 940 ms, session cli-0001 rtp_rx 640, session cli-0001 rtp_tx 702, session cli-0001 dtmf_count 0, session cli-0001 tts_ttfa_ms 395 ms, session srv-0001 rtp_rx 700, session srv-0001 rtp_tx 650, session srv-0001 dtmf_count 5, session srv-0001 translation_time_max_ms 220 ms, session srv-0001 tts_ttfa_ms 410 ms

Replay: https://console.example.test/runs/01JFAKERUN/replay
