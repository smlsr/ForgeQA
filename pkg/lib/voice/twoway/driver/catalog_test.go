package driver

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
)

func exampleCatalog(t testing.TB) *Catalog {
	t.Helper()
	c, err := LoadCatalog(bytes.NewReader(repoFile(t, "FORGEQA/examples/.forge/qa/voice.yaml")))
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	return c
}

func TestCatalog_AC6_seedsFromTheRoutesOfVoiceYaml(t *testing.T) {
	c := exampleCatalog(t)
	if n := len(c.Routes()); n != 8 {
		t.Fatalf("routes = %d, want the 8 of voice.yaml", n)
	}
	deepl, ok := c.Lookup("12345-deepl")
	if !ok {
		t.Fatal("12345-deepl is not in the catalog")
	}
	if deepl.CostClass != scenario.CostMedium || strings.Join(deepl.Languages, ",") != "en-US,es-ES" {
		t.Errorf("deepl = %+v", deepl)
	}
	if strings.Join(deepl.Vendors, ",") != "deepgram,deepl,google" {
		t.Errorf("vendors = %v", deepl.Vendors)
	}
	if strings.Join(deepl.EnabledIn, ",") != "ci,local" {
		t.Errorf("enabledIn = %v", deepl.EnabledIn)
	}
	stream, _ := c.Lookup("12345_deepgramTTS_stream")
	if strings.Join(stream.EnabledIn, ",") != "local" || strings.Join(stream.RequiredSecrets, ",") != "DEEPGRAM_TTS_MODEL" {
		t.Errorf("stream = %+v", stream)
	}
	if high, _ := c.Lookup("12345_assemblyaiASR_googleTTS_deepl"); high.CostClass != scenario.CostHigh {
		t.Errorf("assemblyai cost = %q", high.CostClass)
	}
}

func TestCatalog_AC6_readsTheCatalogShapeToo(t *testing.T) {
	c, err := LoadCatalog(strings.NewReader(`
routes:
  - dest: r1
    features: [translation]
    languages: [en-US, es-MX]
    vendors: [google]
    requiredSecrets: [K]
    enabledIn: [staging]
    costClass: HIGH
    greetingLeadInMs: 2500
    tenantHeader: TWOWAYTEST
  - dest: "sip:r2@10.0.0.1:5060"
    ciEnabled: false
`))
	if err != nil {
		t.Fatal(err)
	}
	r1, _ := c.Lookup("r1")
	if r1.CostClass != "high" || r1.GreetingLeadInMs != 2500 || r1.TenantHeader != "TWOWAYTEST" || len(r1.EnabledIn) != 1 {
		t.Errorf("r1 = %+v", r1)
	}
	r2, ok := c.Lookup("r2")
	if !ok || r2.CostClass != "medium" || len(r2.EnabledIn) != 1 || r2.EnabledIn[0] == "ci" {
		t.Errorf("r2 = %+v, ok=%v", r2, ok)
	}
}

func TestCatalog_AC6_rejectsBadRows(t *testing.T) {
	for name, doc := range map[string]string{
		"no dest":      "routes:\n  - features: [a]\n",
		"bad cost":     "routes:\n  - dest: r\n    costClass: free\n",
		"duplicate":    "routes:\n  - dest: r\n  - user: r\n",
		"not yaml":     "routes: [",
		"routes shape": "routes: 3\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadCatalog(strings.NewReader(doc)); err == nil {
				t.Errorf("LoadCatalog accepted %q", doc)
			}
		})
	}
}

func TestCatalog_AC6_selectPicksTheCheapestEnabledRoute(t *testing.T) {
	c := exampleCatalog(t)
	r, err := c.Select([]string{"translation"}, []string{"es"}, "ci")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if r.Dest != "glossary" {
		t.Errorf("ci route = %q, want glossary (low cost, fewest features among es routes)", r.Dest)
	}
	r, err = c.Select([]string{"translation", "assemblyai_asr"}, []string{"es-ES"}, "local")
	if err != nil || r.Dest != "12345_assemblyaiASR_googleTTS_deepl" || r.CostClass != scenario.CostHigh {
		t.Errorf("assemblyai route = %+v, err=%v; Select must return a costly route and leave the gate to Run", r, err)
	}
	if _, err := c.Select([]string{"translation", "assemblyai_asr"}, nil, "ci"); !errors.Is(err, ports.ErrNoRoute) {
		t.Errorf("assemblyai in ci: err = %v, want ErrNoRoute (route is off in ci)", err)
	}
}

func TestCatalog_AC5_noEsRouteReturnsErrNoRouteWithARouteRequest(t *testing.T) {
	c, err := LoadCatalog(strings.NewReader(`
routes:
  - { dest: "12345", features: [translation], languages: [en-US, fr-CA], costClass: low }
  - { dest: "12345-dlp", features: [dlp], languages: [en-US], costClass: low }
`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Select([]string{"translation"}, []string{"es"}, "local")
	if !errors.Is(err, ports.ErrNoRoute) {
		t.Fatalf("Select err = %v, want ErrNoRoute", err)
	}
	var none *NoRouteError
	if !errors.As(err, &none) {
		t.Fatalf("error is not a NoRouteError: %T", err)
	}
	req := none.Request
	if req.Dest != "12345-translation-es" {
		t.Errorf("suggested dest = %q", req.Dest)
	}
	if strings.Join(req.Features, ",") != "translation" || strings.Join(req.Languages, ",") != "es" || req.Env != "local" {
		t.Errorf("request = %+v", req)
	}
	for _, want := range []string{"Route request", "12345-translation-es", "features: translation", "languages: es", "enabled in: local"} {
		if !strings.Contains(req.Text, want) {
			t.Errorf("rendered request lacks %q:\n%s", want, req.Text)
		}
	}
}

func TestCatalog_AC5_featuresAndLanguagesAreMatchedCaseInsensitively(t *testing.T) {
	c := exampleCatalog(t)
	if _, err := c.Select([]string{" Translation "}, []string{"ES_mx"}, "ci"); err != nil {
		t.Errorf("Select: %v", err)
	}
	_, err := c.Select(nil, []string{"de"}, "")
	var none *NoRouteError
	if !errors.As(err, &none) || none.Request.Env != "ci" || !strings.Contains(none.Request.Text, "features: none") {
		t.Errorf("err = %v", err)
	}
}
