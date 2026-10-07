package voice_test

import (
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
)

func TestVoice_AC1_loadCatalogReadsRoutesAndArtifacts(t *testing.T) {
	cat, err := voice.LoadCatalogFile(seedPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Routes) != 8 || len(cat.Sources) != 4 {
		t.Fatalf("%d routes, %d sources", len(cat.Routes), len(cat.Sources))
	}
	byDest := map[string]voice.Route{}
	for _, r := range cat.Routes {
		byDest[r.Dest] = r
	}
	stream := byDest["12345_deepgramTTS_stream"]
	if len(stream.RequiredSecrets) != 1 || stream.RequiredSecrets[0] != "DEEPGRAM_TTS_MODEL" || strings.Join(stream.EnabledIn, ",") != "local" {
		t.Errorf("secrets and environments: %+v", stream)
	}
	if v := byDest["12345-deepl"].Vendors; strings.Join(v, ",") != "deepgram,deepl,google" {
		t.Errorf("vendors %v", v)
	}
	if byDest["12345-dlp"].Languages[0] != "en" || len(byDest["12345-dlp"].Languages) != 1 {
		t.Errorf("languages %v", byDest["12345-dlp"].Languages)
	}
	var stats voice.ArtifactSource
	for _, s := range cat.Sources {
		if s.Source == "STATS" {
			stats = s
		}
	}
	if stats.ObjectSuffix != "_stats" || !stats.Required || len(stats.WellKnownPaths) == 0 || stats.WellKnownPaths[0].ValueType == "" {
		t.Errorf("STATS: %+v", stats)
	}
}

func TestVoice_AC1_loadCatalogRejectsBrokenFiles(t *testing.T) {
	for name, doc := range map[string]string{
		"no user":   "e2e:\n  twoway:\n    routes:\n      - { features: [x] }\n",
		"no source": "e2e:\n  twoway:\n    artifacts:\n      - { objectSuffix: _x }\n",
		"not yaml":  "e2e: [",
	} {
		if _, err := voice.LoadCatalog(strings.NewReader(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := voice.LoadCatalogFile("testdata/missing.yaml"); err == nil {
		t.Error("a missing file was accepted")
	}
}

func TestVoice_AC1_aMissingSeedFileLeavesTheCatalogEmptyButServes(t *testing.T) {
	e := newEnv(t, func(c *voice.Config) {
		c.Catalog = func() (voice.Catalog, error) { return voice.LoadCatalogFile("testdata/missing.yaml") }
	})
	e.enable()
	wantStatus(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), 200)
	wantCode(t, e.do("POST", "/v1/voice/scenarios", tokQA, fixture(t, "translation-refund-es-en.json")), 422, "unknown_route")
}
