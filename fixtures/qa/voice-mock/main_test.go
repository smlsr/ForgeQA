package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureFiles(t *testing.T) (wav, dir string) {
	t.Helper()
	dir = t.TempDir()
	wav = filepath.Join(dir, "silence.wav")
	if err := os.WriteFile(wav, silentWAV(8000), 0o600); err != nil {
		t.Fatal(err)
	}
	return wav, dir
}

func twoway(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVoiceMock_VersionAndFlags(t *testing.T) {
	if code, out, _ := twoway(t, "--version"); code != 0 || !strings.HasPrefix(out, "voice-mock ") {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, _, errOut := twoway(t); code != 2 || !strings.Contains(errOut, "-dest") {
		t.Fatalf("missing dest: %d %q", code, errOut)
	}
	wav, dir := fixtureFiles(t)
	if err := os.WriteFile(filepath.Join(dir, "bad.wav"), []byte("not a wav at all, just text that is long enough to pass the length check"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := twoway(t, "-dest", "sip:a@b", "-wav", filepath.Join(dir, "bad.wav")); code != 2 || !strings.Contains(errOut, "RIFF") {
		t.Fatalf("bad wav: %d %q", code, errOut)
	}
	if code, _, errOut := twoway(t, "-dest", "sip:a@b", "-wav", wav, "-bucket", "gcs-bucket", "-template", "testdata/pass.json"); code != 2 || !strings.Contains(errOut, "-bucket disk") {
		t.Fatalf("bucket: %d %q", code, errOut)
	}
	if code, out, errOut := twoway(t, "-dest", "sip:a@b", "-wav", wav); code != 0 || !strings.Contains(out, "TransactionID: CA") || !strings.Contains(errOut, "connectivity-only") {
		t.Fatalf("connectivity-only: %d %q %q", code, out, errOut)
	}
}

func TestVoiceMock_DiskBucketWritesTheFourArtifactsNextToOut(t *testing.T) {
	wav, dir := fixtureFiles(t)
	code, out, errOut := twoway(t, "-gotest", "-listen", ":5081", "-out", filepath.Join(dir, "output_t1"), "-dest", "sip:12345@127.0.0.1:5060", "-wav", wav, "-bucket", "disk", "-template", "testdata/pass.json")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	var tid, server, client string
	for _, line := range strings.Split(out, "\n") {
		for prefix, dst := range map[string]*string{"TransactionID: ": &tid, "ServerCID: ": &server, "ClientCID: ": &client} {
			if v, ok := strings.CutPrefix(line, prefix); ok {
				*dst = v
			}
		}
	}
	if !strings.HasPrefix(tid, "CA") || server == "" || client == "" || server == client {
		t.Fatalf("ids not printed: %q", out)
	}
	for _, name := range []string{tid + ".json", tid + "_stats.json", tid + "_qa.json", tid + "_score.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("artifact %s: %v", name, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s is not JSON: %v", name, err)
		}
	}
	stats, _ := os.ReadFile(filepath.Join(dir, tid+"_stats.json"))
	if !strings.Contains(string(stats), client) || !strings.Contains(string(stats), server) {
		t.Fatal("STATS sessions are not keyed by the printed call ids")
	}
	if !strings.Contains(out, `"Action":"pass"`) || strings.Contains(out, `"Action":"fail"`) {
		t.Fatalf("-gotest events missing pass lines:\n%s", out)
	}
}

func TestVoiceMock_SameInputsGiveTheSameIds(t *testing.T) {
	wav, dir := fixtureFiles(t)
	args := []string{"-out", filepath.Join(dir, "o"), "-dest", "sip:a@b", "-wav", wav, "-bucket", "disk", "-template", "testdata/pass.json"}
	_, first, _ := twoway(t, args...)
	_, second, _ := twoway(t, args...)
	if first != second {
		t.Fatalf("output differs between identical runs:\n%s\n---\n%s", first, second)
	}
}

func TestVoiceMock_ExitFollowsTheTemplateEvaluation(t *testing.T) {
	wav, dir := fixtureFiles(t)
	base := []string{"-out", filepath.Join(dir, "o"), "-dest", "sip:a@b", "-wav", wav, "-bucket", "disk"}
	if code, out, _ := twoway(t, append(base, "-template", "testdata/fail.json")...); code != 1 || !strings.Contains(out, "--- FAIL: PQ_AtMostTen") || !strings.Contains(out, "--- PASS: Legs") || !strings.Contains(out, "Have: 75") {
		t.Fatalf("failing template: %d\n%s", code, out)
	}
	t.Setenv("FIXTURE_BUG", "1")
	if code, out, _ := twoway(t, append(base, "-template", "testdata/pass.json")...); code != 1 || !strings.Contains(out, "--- FAIL: Score_CSAT_Range") || strings.Count(out, "--- FAIL") != 1 {
		t.Fatalf("FIXTURE_BUG=1 must fail exactly Score_CSAT_Range: %d\n%s", code, out)
	}
}

func TestVoiceMock_Operations(t *testing.T) {
	id := newIDs(nil, "sip:a@b", "t")
	a := buildArtifacts(id, false)
	cases := []struct {
		tc   testCase
		want bool
	}{
		{testCase{Source: "STATS", Location: "legs", ValueType: "int", Operation: "=", Expected: "2"}, true},
		{testCase{Source: "STATS", Location: "legs", ValueType: "int", Operation: "<", Expected: "2"}, false},
		{testCase{Source: "STATS", Location: "legs", ValueType: "int", Operation: "Range", Expected: "1,2"}, true},
		{testCase{Source: "STATS", Location: "sessions[{APP.ServerCID}].telephony.is_agent", ValueType: "bool", Operation: "=", Expected: "true"}, true},
		{testCase{Source: "STATS", Location: "sessions[{APP.ClientCID}].telephony.is_agent", ValueType: "bool", Operation: "=", Expected: "true"}, false},
		{testCase{Source: "TRANSCRIPT", Location: "elements[].translated", ValueType: "string", Operation: "ContainsI", Expected: "QUI SERAI"}, true},
		{testCase{Source: "TRANSCRIPT", Location: "elements[].translated", ValueType: "string", Operation: "ContainsAnyI", Expected: "nope|gracias"}, true},
		{testCase{Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "NotContains", Expected: "Thank you"}, false},
		{testCase{Source: "TRANSCRIPT", Location: "elements[0].participant", ValueType: "string", Operation: "!=", Expected: "caller"}, true},
		{testCase{Source: "SCORE", Location: "analysis.word_error_analysis.error_rate_percentage", ValueType: "string", Operation: "RegexMatch", Expected: `^\d+\.\d+%$`}, true},
		{testCase{Source: "SCORE", Location: "analysis.nothing", Operation: "ISNULL"}, true},
		{testCase{Source: "SCORE", Location: "call_id", Operation: "NOTNULL"}, true},
		{testCase{Source: "QA", Location: "missing", ValueType: "string", Operation: "=", Expected: "x"}, false},
		{testCase{Source: "NOPE", Location: "x", Operation: "NOTNULL"}, false},
	}
	for _, c := range cases {
		if _, got := c.tc.evaluate(a, id); got != c.want {
			t.Errorf("%s %s %s %q: got %v, want %v", c.tc.Source, c.tc.Location, c.tc.Operation, c.tc.Expected, got, c.want)
		}
	}
}
