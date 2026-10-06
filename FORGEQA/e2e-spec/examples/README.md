# E2E examples for QA agents

## `artifacts/`

Sample shapes of objects `twoway` reads after a call. Filenames are renamed for
clarity; content comes from `test_files/`.

| File | Maps to | Source |
|------|---------|--------|
| `sample_transcript.json` | `<tid>.json` | `test_files/transcript.txt` |
| `sample_stats.json` | `<tid>_stats.json` | `test_files/stats.txt` |
| `sample_stats_alt.json` | `<tid>_stats.json` | `test_files/fd942d9c-…_stats.txt` |
| `sample_qa.json` | `<tid>_qa.json` | `test_files/fd942d9c-…_qa.txt` |
| `sample_score.json` | `<tid>_score.json` | **Synthetic** — mirrors `test01_20s.json` SCORE paths |

These are illustrative; live call IDs / values differ. Use them to teach path
navigation and field names, not as golden expected values.

## `templates/`

Copies of live templates from `AutomatedSIP/twoway/` (keep originals as source
of truth when editing):

| Template | Focus |
|----------|--------|
| `test01_20s.json` | Full STATS + TRANSCRIPT + QA + SCORE |
| `test_glossary.json` | `ContainsI` / `ContainsAnyI` / `NotContainsI` |
| `test_dlp.json` | Redaction markers |
| `test_acronyms_ignoretags.json` | Acronym / ignore-tag strings |
| `test01_20s_spanish.json` | Spanish translation Contains |
| `test_numbers_es.json` | Numeric punctuation / EN→ES |
| `test01_20s_deepgram_stream.json` | `tts_ttfa_ms` streaming proof |
| `test01_20s_assemblyai.json` | `asr_chunks` / `asr_errors` |

WAV inputs remain under repo `test_files/` (not duplicated here — large binaries).
