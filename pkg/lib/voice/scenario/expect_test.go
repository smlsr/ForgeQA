package scenario

import (
	"encoding/json"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestAmountAlternates_AC4_digitsSpokenAndComma(t *testing.T) {
	got := strings.Join(AmountAlternates("49.99"), "|")
	if got != "49.99|forty-nine ninety-nine|49,99" {
		t.Fatalf("alternates = %q", got)
	}
}

func TestAmountAlternates_AC5_forms(t *testing.T) {
	cases := map[string]string{
		"5.05":     "5.05|five oh five|5,05",
		"120.00":   "120.00|one hundred twenty dollars|120,00",
		"1,240.50": "1,240.50|one thousand two hundred forty fifty|1240.50|1240,50",
		"0.99":     "0.99|zero ninety-nine|0,99",
	}
	for in, want := range cases {
		if got := strings.Join(AmountAlternates(in), "|"); got != want {
			t.Errorf("AmountAlternates(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"49", "abc", "49.9", "1,24.50", "5000000.00"} {
		if got := AmountAlternates(bad); got != nil {
			t.Errorf("AmountAlternates(%q) = %v, want nil", bad, got)
		}
	}
}

func TestHardenTranscript_AC5_rewrites(t *testing.T) {
	raw := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	e := hardenTranscript(common.VoiceExpectation{Source: "TRANSCRIPT", Location: "elements[].text", Op: "=", Expected: raw("49.99"), ACID: "AC-1"})
	if e.Op != "ContainsAnyI" || string(e.Expected) != `"49.99|forty-nine ninety-nine|49,99"` {
		t.Fatalf("amount: %+v %s", e, e.Expected)
	}
	e = hardenTranscript(common.VoiceExpectation{Source: "TRANSCRIPT", Location: "elements[].translated", Op: "=", Expected: raw("premium plan")})
	if e.Op != "ContainsI" {
		t.Fatalf("text =: %+v", e)
	}
	keep := common.VoiceExpectation{Source: "TRANSCRIPT", Location: "elements[].text", Op: "RegexMatch", Expected: raw("a|b")}
	if got := hardenTranscript(keep); got.Op != "RegexMatch" {
		t.Fatalf("regex changed: %+v", got)
	}
	stats := common.VoiceExpectation{Source: "STATS", Location: "legs", Op: "=", Expected: json.RawMessage("2")}
	if got := hardenTranscript(stats); got.Op != "=" {
		t.Fatalf("STATS changed: %+v", got)
	}
}
