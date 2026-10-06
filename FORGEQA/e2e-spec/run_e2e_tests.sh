#!/bin/bash
# set -e  # Do not exit immediately on error, so we can wait for all parallel tests

echo "==========================================="
echo "Running E2E Test Suite (Parallel)"
echo "==========================================="

cd /workspace/AutomatedSIP/twoway

# Initialize failure tracking
FAIL=0

# Test 1: Basic Translation Test (20 seconds)
echo "Starting Test 1: Basic Translation Test..."
gotestsum --junitfile /workspace/e2e-report-test01.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5081 \
  -out output_test01 \
  -dest sip:12345@127.0.0.1:5060 \
  -wav /workspace/test_files/test01_20s.wav \
  -bucket ${_BUCKET} \
  -template test01_20s.json &
PID1=$!

# Test 2: Glossary Translation Test
echo "Starting Test 2: Glossary Translation Test..."
gotestsum --junitfile /workspace/e2e-report-glossary.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5082 \
  -out output_glossary \
  -dest sip:glossary@127.0.0.1:5060 \
  -wav /workspace/test_files/test_glossary.wav \
  -bucket ${_BUCKET} \
  -template test_glossary.json &
PID2=$!

# Test 3: Ignore Tag and Acronym Test
echo "Starting Test 3: Ignore Tag and Acronym Test..."
gotestsum --junitfile /workspace/e2e-report-ignoretags.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5083 \
  -out output_ignoretags \
  -dest sip:12345-ignoretags@127.0.0.1:5060 \
  -wav /workspace/test_files/IgnoreTag.wav \
  -bucket ${_BUCKET} \
  -template test_acronyms_ignoretags.json &
PID3=$!

# Test 4: DLP Two-Leg Call (Sensitive Data Redaction)
echo "Starting Test 4: DLP Two-Leg Call..."
gotestsum --junitfile /workspace/e2e-report-dlp.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5084 \
  -out output_dlp \
  -dest sip:12345-dlp@127.0.0.1:5060 \
  -wav /workspace/test_files/DLP.wav \
  -bucket ${_BUCKET} \
  -template test_dlp.json &
PID4=$!

# Test 5: Basic Test using Deepgram ASR, Google TTS and Deepl Translation
echo "Starting Test 5: Deepgram ASR + Google TTS + Deepl..."
gotestsum --junitfile /workspace/e2e-report-deepgramASR_googleTTS_deeplTranslation.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5085 \
  -out output_dg_google_deepl \
  -dest sip:12345-deepl@127.0.0.1:5060 \
  -wav /workspace/test_files/test01_20s.wav \
  -bucket ${_BUCKET} \
  -template test01_20s_spanish.json &
PID5=$!

# Test 6: Basic Test using Deepgram ASR, Deepgram TTS and Deepl Translation
echo "Starting Test 6: Deepgram ASR + Deepgram TTS + Deepl..."
gotestsum --junitfile /workspace/e2e-report-deepgramASR_deepgramTTS_deeplTranslation.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5086 \
  -out output_dg_dg_deepl \
  -dest sip:12345_deepgramASR_deepgramTTS_deeplTranslate@127.0.0.1:5060 \
  -wav /workspace/test_files/test01_20s.wav \
  -bucket ${_BUCKET} \
  -template test01_20s_spanish.json &
PID6=$!

# TODO: Re-enable vendor/streaming e2e (Tests 7 / 9+) in PR Gate after vendor
# verification is complete. They burn ASR/TTS tokens on every PR push; keep
# Tests 1–6 + Numbers (Test 8) below until then. Uncomment the blocks and
# matching wait lines together. Note: Deepgram stream historically used :5088 —
# that port is now owned by Numbers; assign a free listen port when re-enabling.

# # Test 7: Google ASR (rotating) E2E
# echo "Starting Test 7: Google ASR (rotating)..."
# gotestsum --junitfile /workspace/e2e-report-googleASR.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5087 \
#   -out output_google_asr \
#   -dest sip:12345-google@127.0.0.1:5060 \
#   -wav /workspace/test_files/E2E-Google-ASR-5-min-fix.wav \
#   -bucket ${_BUCKET} \
#   -template test01_397s_google_asr.json &
# PID7=$!

# Test 8: Numbers Translation Test (EN->ES, numeric punctuation not split)
echo "Starting Test 8: Numbers Translation (EN->ES)..."
gotestsum --junitfile /workspace/e2e-report-numbers_es.xml --raw-command -- ./twoway \
  -gotest \
  -listen :5088 \
  -out output_numbers_es \
  -dest sip:12345-deepl@127.0.0.1:5060 \
  -wav /workspace/test_files/test_numbers.wav \
  -bucket ${_BUCKET} \
  -template test_numbers_es.json &
PID8=$!

# # Test 8: Deepgram ASR + Deepgram streaming TTS (play_on_received) + Deepl
# echo "Starting Test 8: Deepgram ASR + Deepgram streaming TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-deepgramTTS_stream.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5088 \
#   -out output_dg_stream \
#   -dest sip:12345_deepgramTTS_stream@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_deepgram_stream.json &
# PID8=$!

# # Test 9: AssemblyAI ASR + Google TTS + Deepl
# echo "Starting Test 9: AssemblyAI ASR + Google TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-assemblyaiASR.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5089 \
#   -out output_assemblyai \
#   -dest sip:12345_assemblyaiASR_googleTTS_deepl@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_assemblyai.json &
# PID9=$!

# # Test 10: Deepgram ASR + Cartesia streaming TTS (play_on_received) + Deepl
# # Numbered 10 (:5090) so AssemblyAI keeps Test 9 (:5089).
# echo "Starting Test 10: Deepgram ASR + Cartesia streaming TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-cartesiaTTS_stream.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5090 \
#   -out output_cartesia_stream \
#   -dest sip:12345_cartesiaTTS_stream@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_cartesia_stream.json &
# PID10=$!

# # Test 11: Deepgram ASR + Rime streaming TTS (play_on_received) + Deepl
# # Numbered 11 (listen :5091) so Cartesia/Inworld keep 9–10; Soniox 12 / ElevenLabs 13.
# echo "Starting Test 11: Deepgram ASR + Rime streaming TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-rimeTTS_stream.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5091 \
#   -out output_rime_stream \
#   -dest sip:12345_rimeTTS_stream@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_rime_stream.json &
# PID11=$!


# # Test 12: Soniox ASR + Google TTS + Deepl
# # Numbered 12 (listen :5092) so AssemblyAI (9) and TTS vendor PRs keep sibling ports.
# echo "Starting Test 12: Soniox ASR + Google TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-sonioxASR.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5092 \
#   -out output_soniox \
#   -dest sip:12345_sonioxASR_googleTTS_deepl@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_soniox.json &
# PID12=$!

# # Test 13: Deepgram ASR + ElevenLabs streaming TTS (play_on_received) + Deepl
# # Numbered 13 (:5093) so AssemblyAI (9) and sibling vendor PRs (10–12) keep their ports.
# echo "Starting Test 13: Deepgram ASR + ElevenLabs streaming TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-elevenlabsTTS_stream.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5093 \
#   -out output_elevenlabs_stream \
#   -dest sip:12345_elevenlabsTTS_stream@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_elevenlabs_stream.json &
# PID13=$!

# # Test 14: Deepgram ASR + Soniox streaming TTS (play_on_received) + Deepl
# # Numbered 14 (:5094) so AssemblyAI (9) and sibling vendor PRs (10–13) keep their ports.
# echo "Starting Test 14: Deepgram ASR + Soniox streaming TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-sonioxTTS_stream.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5094 \
#   -out output_soniox_stream \
#   -dest sip:12345_sonioxTTS_stream@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_soniox_stream.json &
# PID14=$!

# # Test 15: Deepgram ASR + Inworld streaming TTS (play_on_received) + Deepl
# # Numbered 15 (:5095) so Cartesia keeps Test 10 (:5090) and sibling vendors keep 11–14.
# echo "Starting Test 15: Deepgram ASR + Inworld streaming TTS + Deepl..."
# gotestsum --junitfile /workspace/e2e-report-inworldTTS_stream.xml --raw-command -- ./twoway \
#   -gotest \
#   -listen :5095 \
#   -out output_inworld_stream \
#   -dest sip:12345_inworldTTS_stream@127.0.0.1:5060 \
#   -wav /workspace/test_files/test01_20s.wav \
#   -bucket ${_BUCKET} \
#   -template test01_20s_inworld_stream.json &
# PID15=$!


echo "==========================================="
echo "All tests started. Waiting for completion..."
echo "==========================================="

# Wait for each process and check exit code
wait $PID1 || FAIL=1
wait $PID2 || FAIL=1
wait $PID3 || FAIL=1
wait $PID4 || FAIL=1
wait $PID5 || FAIL=1
wait $PID6 || FAIL=1
# wait $PID7 || FAIL=1
wait $PID8 || FAIL=1
# wait $PID9 || FAIL=1
# wait $PID10 || FAIL=1
# wait $PID11 || FAIL=1
# wait $PID12 || FAIL=1
# wait $PID13 || FAIL=1
# wait $PID14 || FAIL=1
# wait $PID15 || FAIL=1

echo ""
if [ $FAIL -eq 0 ]; then
  echo "==========================================="
  echo "All E2E tests completed successfully!"
  echo "==========================================="
  exit 0
else
  echo "==========================================="
  echo "Some E2E tests FAILED."
  echo "==========================================="
  exit 1
fi
