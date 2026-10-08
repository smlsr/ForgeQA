package assert

import (
	"errors"
	"testing"
)

func TestAssert_AC5_normalizePartyAndRelMs(t *testing.T) {
	transcript := []byte(`{"callid":"c1","startts":"2026-01-01T09:59:00Z","elements":[
		{"participant":"agent","timestamp":"2026-01-01T10:00:01.250Z","text":"hello","translated":"hola","source":"EN-US","target":"ES-ES","index":7},
		{"participant":"Caller","timestamp":"2026-01-01T10:00:03Z","text":"hi"},
		{"is_agent":true,"timestamp":"2026-01-01T10:00:04.500Z","text":"bye"},
		{"is_agent":false,"timestamp":"2026-01-01T09:59:59.500Z","text":"early"}]}`)
	obs, err := Normalize(Artifacts{Transcript: transcript, Stats: statsJSON(t, nil)})
	if err != nil {
		t.Fatal(err)
	}
	wantParty := []Party{PartyAgent, PartyCaller, PartyAgent, PartyCaller}
	wantRel := []int64{1250, 3000, 4500, -500}
	wantIdx := []int{7, 1, 2, 3}
	for i, o := range obs.Turns {
		if o.Party != wantParty[i] || o.RelMs != wantRel[i] || o.Index != wantIdx[i] {
			t.Errorf("element %d = %+v, want party %s relMs %d index %d", i, o, wantParty[i], wantRel[i], wantIdx[i])
		}
	}
	if obs.Turns[0].Translated != "hola" || obs.Turns[0].Source != "EN-US" {
		t.Errorf("translation fields lost: %+v", obs.Turns[0])
	}
	if obs.CallID != "c1" {
		t.Errorf("CallID = %q", obs.CallID)
	}
}

func TestAssert_AC5_normalizeAnswerTimeFallbacks(t *testing.T) {
	transcript := transcriptJSON(t, "2026-01-01T09:59:58Z", [3]string{"agent", "hello", ""})
	obs, err := Normalize(Artifacts{Transcript: transcript})
	if err != nil {
		t.Fatal(err)
	}
	if got := obs.Turns[0].RelMs; got != 3500 {
		t.Errorf("without STATS relMs is measured from startts: got %d, want 3500", got)
	}
	obs, err = Normalize(Artifacts{Transcript: transcriptJSON(t, "", [3]string{"agent", "hello", ""}, [3]string{"caller", "hi", ""})})
	if err != nil {
		t.Fatal(err)
	}
	if obs.Turns[0].RelMs != 0 || obs.Turns[1].RelMs != 1000 {
		t.Errorf("without startts relMs is measured from the first element: %+v", obs.Turns)
	}
	obs, err = Normalize(Artifacts{Transcript: transcriptJSON(t, "2020-01-01T00:00:00Z", [3]string{"agent", "hello", ""}), Stats: statsJSON(t, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if got := obs.Turns[0].RelMs; got != 1500 {
		t.Errorf("the STATS answer time wins over startts: got %d, want 1500", got)
	}
}

func TestAssert_AC5_normalizeAnswerTimeOfSampleStats(t *testing.T) {
	obs, err := Normalize(Artifacts{Transcript: sample(t, "sample_transcript.json"), Stats: sample(t, "sample_stats_alt.json")})
	if err != nil {
		t.Fatal(err)
	}
	if got := obs.AnswerTime.Format("15:04:05.000"); got != "11:34:13.756" {
		t.Errorf("answer time = %s, want the inbound session's 11:34:13.756", got)
	}
}

func TestAssert_AC5_normalizeMetrics(t *testing.T) {
	stats := []byte(`{"errors":0,"sessions":{
		"a":{"tts_ttfa_ms":420,"e2e_latency_ms":1300,"asr_words":54,"telephony":{"rtp_rx":5}},
		"b":{"tts_ttfa_ms":610,"e2e_latency_ms":900}}}`)
	obs, err := Normalize(Artifacts{Transcript: sample(t, "sample_transcript.json"), Stats: stats, QA: sample(t, "sample_qa.json")})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := obs.Max(MetricTTSTTFA); !ok || v != 610 {
		t.Errorf("Max(tts_ttfa_ms) = %v, %v; want 610", v, ok)
	}
	if v, ok := obs.Max(MetricE2ELat); !ok || v != 1300 {
		t.Errorf("Max(e2e_latency_ms) = %v, %v; want 1300", v, ok)
	}
	if v, ok := obs.Max(MetricDeadAir); !ok || v != 8 {
		t.Errorf("Max(dead_air_time) = %v, %v; want 8 from QA", v, ok)
	}
	if _, ok := obs.Max("nope"); ok {
		t.Error("an absent metric must report false")
	}
	if _, ok := obs.Metrics["rtp_rx"]; ok {
		t.Error("only top-level and session-level numbers are metrics")
	}
}

func TestAssert_AC5_normalizeErrors(t *testing.T) {
	obs, err := Normalize(Artifacts{Stats: statsJSON(t, map[string]float64{MetricTTSTTFA: 900})})
	if !errors.Is(err, ErrMissingArtifact) {
		t.Fatalf("missing transcript: err = %v, want ErrMissingArtifact", err)
	}
	if v, ok := obs.Max(MetricTTSTTFA); !ok || v != 900 {
		t.Errorf("metrics must survive a missing transcript, got %v %v", v, ok)
	}
	bad := map[string]Artifacts{
		"invalid transcript json": {Transcript: []byte("{")},
		"unknown participant":     {Transcript: []byte(`{"elements":[{"participant":"bot","timestamp":"2026-01-01T10:00:00Z","text":"x"}]}`)},
		"no participant":          {Transcript: []byte(`{"elements":[{"timestamp":"2026-01-01T10:00:00Z","text":"x"}]}`)},
		"bad timestamp":           {Transcript: []byte(`{"elements":[{"participant":"agent","timestamp":"yesterday","text":"x"}]}`)},
		"bad startts":             {Transcript: []byte(`{"startts":"x","elements":[]}`)},
		"invalid stats":           {Transcript: sample(t, "sample_transcript.json"), Stats: []byte("[")},
		"invalid qa":              {Transcript: sample(t, "sample_transcript.json"), QA: []byte("[")},
	}
	for name, a := range bad {
		if _, err := Normalize(a); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
