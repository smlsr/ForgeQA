/** A run with nested suites and exactly one failure (AC-4 of U-015). */
export const junitXml = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="HOS-77" tests="5" failures="1" skipped="1" time="4.82">
  <testsuite name="retention" tests="5" failures="1" skipped="1" time="4.82">
    <testsuite name="retention/unit" tests="2" failures="0" time="0.62">
      <testcase classname="retention.unit" name="TestRetention_AC1_trims31d" time="0.31"/>
      <testcase classname="retention.unit" name="TestRetention_AC2_override" time="0.31"/>
    </testsuite>
    <testsuite name="retention/api" tests="3" failures="1" skipped="1" time="4.2">
      <testcase classname="retention.api" name="TestRetention_AC3_invalid" time="3.1">
        <failure message="expected status 422, got 200" type="AssertionError">retention_api_test.go:88: PUT /v1/config/retention days=-1
  want: 422
  got:  200</failure>
      </testcase>
      <testcase classname="retention.api" name="TestRetention_AC4_audit" time="1.1"/>
      <testcase classname="retention.api" name="TestRetention_AC5_voice_only" time="0">
        <skipped message="voice skill disabled"/>
      </testcase>
    </testsuite>
  </testsuite>
</testsuites>`;

export const chaptersVtt = `WEBVTT

1
00:00:00.000 --> 00:00:02.000
Sign in

2
00:00:02.000 --> 00:00:04.000
Change retention to 31 days

3
00:00:04.000 --> 00:00:06.000
Saved banner
`;

export const logLines = [
  "2026-10-06T10:12:01Z INFO  run S06 start ticket=HOS-77",
  "2026-10-06T10:12:03Z INFO  PUT /v1/config/retention days=31 -> 200",
  "2026-10-06T10:12:04Z WARN  retry 1/2 TestRetention_AC3_invalid",
  "2026-10-06T10:12:06Z ERROR PUT /v1/config/retention days=-1 -> 200 (want 422)",
  "2026-10-06T10:12:06Z INFO  run S06 done verdict=risk",
];

export const transcriptTurns = [
  { id: "t1", speaker: "Caller", side: "left" as const, text: "I want to change my delivery address.", at: "0:02" },
  { id: "t2", speaker: "Agent", side: "right" as const, text: "Sure. Can you confirm the postcode on the account?", at: "0:05" },
  { id: "t3", speaker: "Caller", side: "left" as const, text: "It is 2000.", at: "0:09" },
  { id: "t4", speaker: "Agent", side: "right" as const, text: "Thanks. What is the new address?", at: "0:11" },
];
