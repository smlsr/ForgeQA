package driver_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/driver"
)

func exampleCatalog(t *testing.T) *driver.Catalog {
	t.Helper()
	f, err := os.Open(filepath.Join(repoRoot(t), "FORGEQA", "examples", ".forge", "qa", "voice.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	c, err := driver.LoadCatalog(f)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	return c
}

func TestCatalog_AC5_noEsRouteRendersARouteRequest(t *testing.T) {
	c := mustCatalog(t,
		driver.Route{Dest: "sip:12345@127.0.0.1:5060", Features: []string{"translation"}, Languages: []string{"en-US", "fr-CA"}},
		driver.Route{Dest: "sip:12345-dlp@127.0.0.1:5060", Features: []string{"dlp"}, Languages: []string{"en-US"}},
	)
	_, err := c.Select([]string{"translation"}, []string{"es"}, "ci")
	if !errors.Is(err, ports.ErrNoRoute) {
		t.Fatalf("Select = %v, want ErrNoRoute", err)
	}
	var nr *driver.NoRouteError
	if !errors.As(err, &nr) {
		t.Fatalf("Select error is %T, want *NoRouteError", err)
	}
	req := nr.Request
	if req.DestSuggestion != "12345-translation-es" || strings.Join(req.Features, ",") != "translation" || strings.Join(req.Languages, ",") != "es" {
		t.Errorf("request = %+v", req)
	}
	text := req.Render()
	for _, want := range []string{"dest user: 12345-translation-es", "features: translation", "languages: es", "qa_scoring", "translation_scoring"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered request lacks %q:\n%s", want, text)
		}
	}
}

func TestCatalog_AC6_seedFromVoiceYAML(t *testing.T) {
	c := exampleCatalog(t)
	routes := c.Routes()
	if len(routes) != 8 {
		t.Fatalf("seeded %d routes, want the 8 of examples/.forge/qa/voice.yaml", len(routes))
	}
	deepl, err := c.Lookup("12345-deepl")
	if err != nil {
		t.Fatal(err)
	}
	if deepl.Dest != "sip:12345-deepl@127.0.0.1:5060" || deepl.CostClass != driver.CostMedium ||
		strings.Join(deepl.Vendors, ",") != "deepgram,deepl,google" || strings.Join(deepl.EnabledIn, ",") != "ci,local" {
		t.Errorf("12345-deepl = %+v", deepl)
	}
	stream, err := c.Lookup("sip:12345_deepgramTTS_stream@127.0.0.1:5060")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(stream.RequiredSecrets, ",") != "DEEPGRAM_TTS_MODEL" || strings.Join(stream.EnabledIn, ",") != "local" {
		t.Errorf("stream route = %+v", stream)
	}
}

func TestCatalog_AC6_seedFromTheSpecShape(t *testing.T) {
	c, err := driver.LoadCatalog(strings.NewReader(`
routes:
  - dest: "12345"
    features: [Translation]
    languages: [en-US, fr-CA]
    vendors: [google]
    requiredSecrets: [GOOGLE_TTS]
    enabledIn: [ci, local, staging]
    costClass: low
    greetingLeadInMs: 3500
    headers: { X-ADDI-Tenant: TWOWAYTEST }
    notes: basic
`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Lookup("12345")
	if err != nil {
		t.Fatal(err)
	}
	if r.GreetingLeadInMs != 3500 || r.Headers["X-ADDI-Tenant"] != "TWOWAYTEST" || r.Features[0] != "translation" || !r.EnabledFor("staging") || r.Notes != "basic" {
		t.Errorf("route = %+v", r)
	}
}

func TestCatalog_AC6_selectPrefersTheCheapestEnabledRoute(t *testing.T) {
	c := exampleCatalog(t)
	cases := []struct {
		features, langs []string
		env, want       string
	}{
		{[]string{"translation"}, []string{"es"}, "ci", "glossary"},
		{[]string{"translation"}, []string{"en", "es"}, "ci", "glossary"},
		{[]string{"translation", "numbers"}, []string{"es"}, "ci", "12345-deepl"},
		{[]string{"dlp"}, nil, "ci", "12345-dlp"},
		{[]string{"tts_stream"}, []string{"es"}, "local", "12345_deepgramTTS_stream"},
		{[]string{"assemblyai_asr"}, nil, "local", "12345_assemblyaiASR_googleTTS_deepl"},
		{[]string{"translation"}, []string{"fr"}, "", "12345"},
	}
	for _, tc := range cases {
		r, err := c.Select(tc.features, tc.langs, tc.env)
		if err != nil || r.Name() != tc.want {
			t.Errorf("Select(%v, %v, %q) = %s, %v; want %s", tc.features, tc.langs, tc.env, r.Name(), err, tc.want)
		}
	}
	for _, tc := range []struct {
		features []string
		env      string
	}{{[]string{"tts_stream"}, "ci"}, {[]string{"assemblyai_asr"}, "ci"}, {[]string{"translation"}, "staging"}} {
		if _, err := c.Select(tc.features, nil, tc.env); !errors.Is(err, ports.ErrNoRoute) {
			t.Errorf("Select(%v, %s) = %v, want ErrNoRoute (route is not enabled there)", tc.features, tc.env, err)
		}
	}
}

func TestCatalog_AC6_newCatalogValidates(t *testing.T) {
	for name, routes := range map[string][]driver.Route{
		"no dest":       {{Features: []string{"x"}}},
		"bad cost":      {{Dest: "a", CostClass: "free"}},
		"duplicate":     {{Dest: "sip:a@h:5060"}, {Dest: "a"}},
		"duplicate dst": {{Dest: "sip:a@h:5060"}, {Dest: "sip:a@h:5060"}},
	} {
		if _, err := driver.NewCatalog(routes); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: NewCatalog = %v, want ErrInvalid", name, err)
		}
	}
	c, err := driver.NewCatalog([]driver.Route{{Dest: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := c.Lookup("a"); r.CostClass != driver.CostLow {
		t.Errorf("default cost class = %q, want low", r.CostClass)
	}
	if _, err := c.Lookup("b"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Lookup(b) = %v, want ErrNotFound", err)
	}
	if _, err := driver.LoadCatalog(strings.NewReader("routes: [[")); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("LoadCatalog(bad yaml) = %v, want ErrInvalid", err)
	}
	if _, err := driver.LoadCatalog(strings.NewReader("routes:\n  - {dest: a, features: {x: [1]}}\n")); err == nil {
		t.Error("LoadCatalog accepted a nested mapping where a list is expected")
	}
}

func TestCatalog_AC6_routesReturnsACopy(t *testing.T) {
	c := mustCatalog(t, driver.Route{Dest: "a"})
	got := c.Routes()
	got[0].Dest = "changed"
	if r, err := c.Lookup("a"); err != nil || r.Dest != "a" {
		t.Errorf("catalog changed through Routes(): %+v, %v", r, err)
	}
}

func TestConfig_AC6_fromEnv(t *testing.T) {
	env := map[string]string{driver.EnvBin: "/opt/twoway/twoway", driver.EnvBucket: "addi-dev-tests", driver.EnvAllowCostly: "true"}
	c := driver.ConfigFromEnv(func(k string) string { return env[k] })
	if c.Bin != "/opt/twoway/twoway" || c.Bucket != "addi-dev-tests" || !c.AllowCostly || c.Timeout.Seconds() != 480 || c.PortMin != 5100 || c.PortMax != 5199 {
		t.Errorf("config = %+v", c)
	}
	d := driver.ConfigFromEnv(func(string) string { return "" })
	if d.Bin != "./twoway" || d.Bucket != driver.BucketDisk || d.AllowCostly || d.Env != driver.EnvCI {
		t.Errorf("default config = %+v", d)
	}
	if driver.ConfigFromEnv(func(k string) string {
		if k == driver.EnvAllowCostly {
			return "maybe"
		}
		return ""
	}).AllowCostly {
		t.Error("an unparsable QA_ALLOW_COSTLY_SKILLS must stay off")
	}
}
