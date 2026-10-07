# MEMORY

## purpose
twoway-voice-e2e end to end without SIP: reads a WAV and a template, writes TRANSCRIPT, STATS, QA and SCORE artifacts into the `disk` bucket, prints the call ids, exits by template evaluation.

## services
- voice-mock: Go 1.23 fake of the ADDI `twoway` binary (same flags), writes the four artifacts without SIP.

## build_run
- Build: `make build`. Run: `bin/voice-mock -dest sip:12345@127.0.0.1:5060 -wav in.wav -bucket disk -out out/output_t -template testdata/pass.json`.

## test_commands
- `make test` (go test ./...); `make selftest-pass` and `make selftest-bug` run the binary.

## environments
- local-compose: healthcheck `bin/voice-mock -version`.

## known_flakes
- The flaky test fails its first attempt when `FIXTURE_FLAKY=1` and passes the retry.

## do_not
- Never point -bucket at anything but `disk`; there is no SIP stack here.
