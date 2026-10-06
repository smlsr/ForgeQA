# VOICE-TWOWAY.md — voice-to-voice E2E via ADDI `twoway` (vFINAL-3)

Voice testing is a SKILL (`skills/twoway-voice-e2e`), never in the base pack, applicable only
when S05a says so. Reference pack: `FORGEQA/e2e-spec/` (SCRIPTING.md, SUITE.md, RUNNING.md, template.go,
example templates and artifacts) — copied into this repo and normative for the DSL.

## Pipeline

```
VoiceScenario ─► TTS per turn (Google | Deepgram | Azure | mock) ─► stereo WAV 8 kHz 16-bit
   (L = caller, R = agent by default; μ-law round-trip when codec pcmu; 20 ms packet alignment;
    inband DTMF; lead-in for call setup + route greeting; per-turn language)
 ─► twoway -gotest -listen <bind>:<port> -out output_<name> -dest <route.dest> -wav <path>
           -bucket <gcs-bucket | disk> -template <name>.json        (cwd = AutomatedSIP/twoway)
 ─► bucket artifacts: <tid>.json TRANSCRIPT · <tid>_stats.json STATS · <tid>_qa.json QA ·
    <tid>_score.json SCORE · (+ future registered outputs)
 ─► native template tests (evaluated by twoway → gotestsum JSONL → JUnit)
 ─► agent-side assertions (WER, chrF / judge, timing, trends) on the same artifacts
 ─► VoiceRunResult → evidence (WAV in/out, JUnit, artifacts, replay HTML with two columns)
```

Go packages: `pkg/lib/voice/scenario` (writer, schema), `pkg/lib/voice/tts` (adapters), `pkg/lib/voice/mixer`
(WAV authoring), `pkg/lib/voice/twoway` (compiler, driver, artifact ingestion, route catalog),
`pkg/lib/voice/assert` (agent-side assertions), `pkg/lib/voice/replay` (HTML render).

## VoiceScenario (`qa_voice_scenarios.timeline`, schema `schemas/voice-scenario.json`)
`{id, name, acIds[], route, languages{caller, agent}, turns[{party caller|agent, lang, text, ssml?, voice?, startMs?, gapMs, dtmf?, overlap?}], expectations[{source, location, op, expected, acId, tolerance?}], agentAssertions[{kind wer|chrf|judge|timing|trend, target, threshold}], audio{sampleRate 8000, channels{caller L, agent R}, codec pcmu|pcm16, leadInMs, hangupOffsetMs}}`.

## Template DSL (mirrors `template.go`)
`{name, description, audioFilename, audioLength, audioPackets, tests[], forge{scenarioId, runId, acMap}}`;
test `{name, source APP|TRANSCRIPT|STATS|QA|SCORE, location, valueType int|int32|int64|string|bool, operation, expected}`.
Location: dot paths, `[i]`, `[]` iterate (any-match for positive ops, none-may-match for negative),
map keys `sessions[<call-id>]`, substitution `{APP.TransactionID|ServerCID|ClientCID}`.
Ops: `ISNULL NOTNULL`; numeric `= < > <= >= Range("min,max")` (**no numeric `!=`**);
string `= != Contains NotContains ContainsI NotContainsI ContainsAnyI("a|b|c") RegexMatch`; bool `=`.
Compiler/linter hard rules: unique test names; `valueType` required except ISNULL/NOTNULL; never
numeric `!=`; ASR-sensitive text uses `Contains*`/`ContainsAnyI` with alternates; STATS/QA/SCORE
required by `templateload` → route must have `qa_scoring`/`translation_scoring` enabled else
environment failure with that exact hint; numbers with punctuation asserted as contiguous strings;
unknown keys ignored so the `forge` block is always written.

## Artifact registry (extensible — "we will add more outputs")
`voice.yaml: artifacts[]` = `{source, objectSuffix, required, fieldMap, wellKnownPaths[], sampleRef}`.
Seeded: TRANSCRIPT (`elements[].participant|timestamp|text|translated|source|target|index|quality_flags`),
STATS (`legs, errors, sessions[<cid>].telephony.{rtp_rx,rtp_tx,dtmf_count,bye_rx,bye_tx,is_agent}, asr_*, translation_*, tts_*, tts_ttfa_ms, e2e_latency_ms, *_max_ms`),
QA (flat: `intent_primary, hold_time, dead_air_time`, booleans), SCORE (`call_id, analysis.{ttec_pq_score,csat_score,cr_score}.score|rationale, sentence_error_analysis.*, word_error_analysis.*, sentiment_scores.caller_sentiment`).
Adding an output (e.g. `<tid>_empathy.json`) = one registry entry; compiler, observation mapper,
console autocomplete and linter pick it up with no code change. An expectation no source can carry
→ `unexpressible` → "add output to E2E" request in the verdict.

## Route catalog (`voice.yaml: routes[]`)
`{dest, features[], languages[], vendors[], requiredSecrets[], enabledIn[ci|local|staging], costClass, greetingLeadInMs, notes}`
seeded from `SUITE.md` (`12345`, `glossary`, `12345-dlp`, `12345-ignoretags`, `12345-deepl`,
`12345_deepgramASR_deepgramTTS_deeplTranslate`, `12345_deepgramTTS_stream`, …). S06 selects a
route by the features/languages an AC implies; `high` cost needs `--allow-costly` or approver.
**`XServer/**` is production code; the agent never edits it.** Missing route/flag → RISK + generated
*route request* (dest user, features, flags, languages) for the dev team.

## Run
Unique `-listen` port from `voice.portRange` and unique `-out` per concurrent call; STATS wait
≤ 480 s; `-bucket` GCS name (ADC) or exactly `disk`. After run: JUnit → native results
(`Have:`/`Expected:` parsed); artifacts downloaded to evidence; observations normalized (party
from `participant`/`is_agent`, relMs vs answer time); agent-side assertions evaluated; merged
`VoiceRunResult`; replay HTML with a "twoway native" column. Classification: missing bucket object /
no callback / SIP failure → environment; assertion failure with artifacts present → product.
Gates: `voice.werMax 0.15`, `voice.judgeMin 4`, timing per AC.

## Suite promotion (PR into the ADDI repo, test paths only)
Template under `AutomatedSIP/twoway/`, WAV under `test_files/`, backgrounded gotestsum block with
free port and `wait $PIDn || FAIL=1` in `CICD_Testing/run_e2e_tests.sh` (mirror
`runtest_parallel.sh`), catalog rows in `e2e/SUITE.md` and `CICD_Testing/E2E_TESTS.md`. Those
paths are the ADDI repo's QA write allowlist; nothing else is writable.

## Open questions (record answers in MEMORY `voice`)
1. WAV channel ↔ leg mapping (default caller=L, agent=R) and whether both channels play or one is far end.
2. DTMF inband vs RFC 2833 in reference WAVs.
3. Greeting lead-in duration per route.
4. twoway against staging (`-dest` non-local + `X-ADDI-Tenant`) vs local no-DB server only.
5. Planned new outputs and object suffixes (pre-seed registry).
