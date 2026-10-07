package scenario

import (
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestSelectRoute_AC5_translationSpanishWithNumbers(t *testing.T) {
	r, reason, err := SelectRoute(loadRoutes(t), Need{Features: []string{"translation", "numbers"}, Languages: []string{"en", "es"}}, SelectOptions{})
	if err != nil {
		t.Fatalf("SelectRoute: %v", err)
	}
	if r.Dest != "12345-deepl" {
		t.Fatalf("route = %s, want 12345-deepl (reason %q)", r.Dest, reason)
	}
	for _, want := range []string{"translation", "es", "medium"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason %q lacks %q", reason, want)
		}
	}
}

func TestSelectRoute_AC5_cheapestThenFewestFeaturesThenDest(t *testing.T) {
	routes := []Route{
		{Dest: "b", Features: []string{"translation"}, Languages: []string{"es"}, CostClass: CostMedium},
		{Dest: "d", Features: []string{"translation", "x"}, Languages: []string{"es"}, CostClass: CostLow},
		{Dest: "c", Features: []string{"translation"}, Languages: []string{"es"}, CostClass: CostLow},
		{Dest: "a", Features: []string{"translation"}, Languages: []string{"es"}, CostClass: CostLow},
	}
	r, _, err := SelectRoute(routes, Need{Features: []string{"translation"}, Languages: []string{"es"}}, SelectOptions{})
	if err != nil || r.Dest != "a" {
		t.Fatalf("route %q, err %v; want a", r.Dest, err)
	}
}

func TestSelectRoute_AC5_languageMatchesPrimarySubtag(t *testing.T) {
	routes := []Route{{Dest: "r", Features: []string{"translation"}, Languages: []string{"en-US", "es-ES"}, CostClass: CostLow}}
	if _, _, err := SelectRoute(routes, Need{Features: []string{"translation"}, Languages: []string{"es"}}, SelectOptions{}); err != nil {
		t.Fatalf("es-ES route rejected for es: %v", err)
	}
	if _, _, err := SelectRoute(routes, Need{Features: []string{"translation"}, Languages: []string{"fr"}}, SelectOptions{}); !errors.Is(err, ports.ErrNoRoute) {
		t.Fatalf("fr: err = %v, want ErrNoRoute", err)
	}
}

func TestSelectRoute_AC5_environmentAndCost(t *testing.T) {
	routes := loadRoutes(t)
	need := Need{Features: []string{"assemblyai_asr"}, Languages: []string{"es"}}
	if _, _, err := SelectRoute(routes, need, SelectOptions{Env: "ci"}); !errors.Is(err, ports.ErrNoRoute) {
		t.Fatalf("ci: err = %v, want ErrNoRoute (route is local only)", err)
	}
	_, reason, err := SelectRoute(routes, need, SelectOptions{Env: "local"})
	if !errors.Is(err, ports.ErrNoRoute) || !strings.Contains(reason, "allow-costly") {
		t.Fatalf("local without allowCostly: err = %v, reason %q", err, reason)
	}
	r, _, err := SelectRoute(routes, need, SelectOptions{Env: "local", AllowCostly: true})
	if err != nil || r.CostClass != CostHigh {
		t.Fatalf("local with allowCostly: %v %v", r.Dest, err)
	}
}

func TestDetectFeatures_AC5_keywords(t *testing.T) {
	got := DetectFeatures("The agent says the refund amount 49.99", "real-time Translation of the call", "empathy_scoring rates turns", "Redact the card (DLP)")
	want := []string{"dlp", "empathy_scoring", "numbers", "translation"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("features = %v, want %v", got, want)
	}
	if got := DetectFeatures("caller says hello", "two legs are up"); len(got) != 0 {
		t.Fatalf("features = %v, want none", got)
	}
}
