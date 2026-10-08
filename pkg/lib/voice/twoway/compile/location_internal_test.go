package compile

import (
	"encoding/json"
	"testing"
)

func TestLocation_normalizeMakesEveryBracketAnArrayShape(t *testing.T) {
	cases := map[string]string{
		"elements[0].text": "elements[].text",
		"elements[].text":  "elements[].text",
		"sessions[{APP.ClientCID}].telephony.rtp_rx": "sessions[].telephony.rtp_rx",
		"sessions[<cid>].telephony.rtp_rx":           "sessions[].telephony.rtp_rx",
		"analysis.csat_score.score":                  "analysis.csat_score.score",
		"a[1][2].b":                                  "a[][].b",
		"sessions[abc.def@host.example].asr_errors":  "sessions[].asr_errors",
	}
	for in, want := range cases {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLocation_resolvesWalksASample(t *testing.T) {
	var sample any
	if err := json.Unmarshal([]byte(`{
		"legs": 2,
		"elements": [{"text": "a"}, {"translated": "b"}],
		"sessions": {"call-1": {"telephony": {"rtp_rx": 10}}},
		"grid": [[{"v": 1}]]
	}`), &sample); err != nil {
		t.Fatal(err)
	}
	cases := map[string]bool{
		"legs":                                       true,
		"legs.nope":                                  false,
		"elements[].translated":                      true,
		"elements[0].text":                           true,
		"elements[0].translated":                     false,
		"elements[5].text":                           false,
		"elements[].missing":                         false,
		"sessions[call-1].telephony.rtp_rx":          true,
		"sessions[call-2].telephony.rtp_rx":          false,
		"sessions[{APP.ClientCID}].telephony.rtp_rx": true,
		"sessions[<cid>].telephony.nope":             false,
		"sessions[].telephony":                       false,
		"grid[0][0].v":                               true,
		"grid[][].v":                                 true,
		"elements[key].text":                         false,
		"missing":                                    false,
	}
	for loc, want := range cases {
		segs, err := parseLocation(loc)
		if err != nil {
			t.Fatalf("%q: %v", loc, err)
		}
		if got := resolves(sample, segs); got != want {
			t.Errorf("resolves(%q) = %v, want %v", loc, got, want)
		}
	}
}

func TestLocation_parseRejectsBadSyntax(t *testing.T) {
	for _, loc := range []string{"", "  ", "a..b", ".a", "a.", "a[", "a]", "a[1]x", "{APP.Other}", "a[{APP.ClientCID}", "[0].a", "a b"} {
		if _, err := parseLocation(loc); err == nil {
			t.Errorf("parseLocation(%q) must fail", loc)
		}
	}
	for _, loc := range []string{"TransactionID", "{APP.TransactionID}", "a[{APP.ServerCID}].b"} {
		if _, err := parseLocation(loc); err != nil {
			t.Errorf("parseLocation(%q): %v", loc, err)
		}
	}
}

func TestLeaf(t *testing.T) {
	if leaf("elements[].text") != "text" || leaf("legs") != "legs" || leaf("a[") != "" {
		t.Error("leaf returns the last segment name, or empty for a broken location")
	}
}
