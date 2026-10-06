package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/audio"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func googleEngine(t *testing.T, srv *vendorFake, mod func(*Config)) (*Engine, *fakes.LedgerSink, *fakes.ObjectStore) {
	t.Helper()
	b, err := NewBackend(VendorGoogle, BackendOptions{
		Secrets: secretsWith(t, "env:GOOGLE", "goog-key-123"), KeyRef: "env:GOOGLE", BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	ledger, store := fakes.NewLedgerSink(), fakes.NewObjectStore()
	cfg := Config{Backend: b, Store: store, Ledger: ledger, TenantID: testTenant, ProjectID: testProject, Clock: newFakeClock()}
	cfg.Retry.Rand = func() float64 { return 1 }
	if mod != nil {
		mod(&cfg)
	}
	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return e, ledger, store
}

func TestTTS_AC1_mockSecondCallIsACacheHit(t *testing.T) {
	store := fakes.NewObjectStore()
	e, err := New(Config{Backend: NewMock(MockConfig{}), Store: store, TenantID: testTenant, ProjectID: testProject})
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Text: "hola, quiero un reembolso", Lang: "es-ES", Party: Caller}
	first, err := e.Synthesize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.Synthesize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(store.CallsTo("Put")); n != 1 {
		t.Fatalf("store recorded %d Put calls, want 1", n)
	}
	if first.CacheHit || !second.CacheHit {
		t.Fatalf("CacheHit first=%v second=%v, want false then true", first.CacheHit, second.CacheHit)
	}
	if !bytes.Equal(first.PCM, second.PCM) {
		t.Fatal("the two clips differ")
	}
	if first.DurationMs <= 0 || second.DurationMs != first.DurationMs {
		t.Fatalf("durations %d and %d", first.DurationMs, second.DurationMs)
	}
	if first.SampleRate != 8000 || first.Vendor != "mock" || first.Voice != "mock-caller" {
		t.Fatalf("clip = rate %d vendor %s voice %s", first.SampleRate, first.Vendor, first.Voice)
	}
	key := CacheKey(testTenant, testProject, "mock", "mock-caller", "es-ES", req.Text, "")
	if !strings.HasPrefix(key, "qa/01TENANT/01PROJECT/voice/tts-cache/") {
		t.Fatalf("cache key %q is not under the project tts-cache", key)
	}
	if info, err := store.Head(context.Background(), key); err != nil || info.ContentType != "audio/wav" {
		t.Fatalf("clip is not stored under the documented key: %v %+v", err, info)
	}
}

func TestTTS_AC2_googleResamples24kTo8kAndLedgers(t *testing.T) {
	srv := newVendorFake(t, googleJSON(sineWAV(24000, 1000)))
	e, ledger, _ := googleEngine(t, srv, nil)
	text := "Quiero un reembolso"
	clip, err := e.Synthesize(context.Background(), Request{Text: text, Lang: "es-ES", Party: Caller, RunID: "01RUN"})
	if err != nil {
		t.Fatal(err)
	}
	if clip.SampleRate != 8000 {
		t.Fatalf("sample rate = %d, want 8000", clip.SampleRate)
	}
	if got := len(clip.PCM) / 2; got != 8000 {
		t.Fatalf("%d samples, want 8000", got)
	}
	if math.Abs(float64(clip.DurationMs)-1000)/1000 > 0.01 {
		t.Fatalf("duration = %d ms, want 1000 within 1%%", clip.DurationMs)
	}
	if w, err := audio.DecodeWAV(clip.WAV()); err != nil || w.SampleRate != 8000 || w.Channels != 1 {
		t.Fatalf("WAV() = %+v, %v", w, err)
	}

	entries := ledger.Entries()
	if len(entries) != 1 {
		t.Fatalf("ledger has %d entries, want 1", len(entries))
	}
	got := entries[0]
	if got.Kind != "tts" || got.ProjectID != testProject || got.RunID != "01RUN" || got.Model != "google" {
		t.Fatalf("entry = %+v", got)
	}
	if got.TokensIn != len(text) || clip.Characters != len(text) {
		t.Fatalf("characters: entry %d clip %d, want %d", got.TokensIn, clip.Characters, len(text))
	}
	if want := int64(len(text)) * 16; got.CostUsdMicros != want {
		t.Fatalf("cost = %d micros, want %d", got.CostUsdMicros, want)
	}

	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Path != "/v1/text:synthesize" || reqs[0].Header.Get("X-Goog-Api-Key") != "goog-key-123" {
		t.Fatalf("vendor saw %+v", reqs)
	}
	var body struct {
		Input       map[string]string `json:"input"`
		Voice       map[string]string `json:"voice"`
		AudioConfig map[string]string `json:"audioConfig"`
	}
	if err := json.Unmarshal(reqs[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Input["text"] != text || body.Voice["name"] != "es-ES-Neural2-A" || body.Voice["languageCode"] != "es-ES" || body.AudioConfig["audioEncoding"] != "LINEAR16" {
		t.Fatalf("google body = %+v", body)
	}
}

func TestTTS_AC2_googleCacheHitWritesNoSecondLedgerEntry(t *testing.T) {
	srv := newVendorFake(t, googleJSON(sineWAV(24000, 500)))
	e, ledger, _ := googleEngine(t, srv, nil)
	req := Request{Text: "hola", Lang: "es-ES"}
	for i := 0; i < 2; i++ {
		if _, err := e.Synthesize(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(srv.Requests()); n != 1 {
		t.Fatalf("vendor called %d times, want 1", n)
	}
	if n := len(ledger.Entries()); n != 1 {
		t.Fatalf("ledger has %d entries, want 1: a cache hit costs nothing", n)
	}
}

func TestTTS_AC2_googleBearerTokenAndSSML(t *testing.T) {
	srv := newVendorFake(t, googleJSON(sineWAV(24000, 200)))
	b, err := NewBackend(VendorGoogle, BackendOptions{Secrets: secretsWith(t, "env:G", "ya29.token-abc"), KeyRef: "env:G", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(Config{Backend: b})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Synthesize(context.Background(), Request{SSML: "<speak>Hola <break time='1s'/> mundo</speak>", Lang: "es-ES", Party: Agent}); err != nil {
		t.Fatal(err)
	}
	r := srv.Requests()[0]
	if r.Header.Get("Authorization") != "Bearer ya29.token-abc" || r.Header.Get("X-Goog-Api-Key") != "" {
		t.Fatalf("auth headers = %v", r.Header)
	}
	if !strings.Contains(string(r.Body), `"ssml"`) || !strings.Contains(string(r.Body), "es-ES-Neural2-B") {
		t.Fatalf("body = %s", r.Body)
	}
}

func TestTTS_AC3_retriesThenSucceeds(t *testing.T) {
	srv := newVendorFake(t, status(429), status(429), googleJSON(sineWAV(24000, 300)))
	clk := newFakeClock()
	e, ledger, _ := googleEngine(t, srv, func(c *Config) { c.Clock = clk })
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"}); err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if n := len(srv.Requests()); n != 3 {
		t.Fatalf("vendor called %d times, want 3", n)
	}
	sleeps := clk.Sleeps()
	if len(sleeps) != 2 || sleeps[0] != 500*time.Millisecond || sleeps[1] != time.Second {
		t.Fatalf("backoff sleeps = %v, want [500ms 1s]", sleeps)
	}
	if n := len(ledger.Entries()); n != 1 {
		t.Fatalf("ledger has %d entries, want 1: only the call that paid is ledgered", n)
	}
}

func TestTTS_AC3_fourRateLimitsFail(t *testing.T) {
	srv := newVendorFake(t, status(429))
	clk := newFakeClock()
	e, ledger, store := googleEngine(t, srv, func(c *Config) { c.Clock = clk })
	_, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if n := len(srv.Requests()); n != 4 {
		t.Fatalf("vendor called %d times, want 4", n)
	}
	if n := len(clk.Sleeps()); n != 3 {
		t.Fatalf("slept %d times, want 3", n)
	}
	if len(ledger.Entries()) != 0 || len(store.CallsTo("Put")) != 0 {
		t.Fatal("a failed synthesis must not write the ledger or the cache")
	}
}

func TestTTS_AC3_retryAfterRaisesTheWait(t *testing.T) {
	srv := newVendorFake(t, statusAfter(429, "7"), googleJSON(sineWAV(24000, 300)))
	clk := newFakeClock()
	e, _, _ := googleEngine(t, srv, func(c *Config) { c.Clock = clk })
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"}); err != nil {
		t.Fatal(err)
	}
	if s := clk.Sleeps(); len(s) != 1 || s[0] != 7*time.Second {
		t.Fatalf("sleeps = %v, want [7s]", s)
	}
}

func TestTTS_AC3_serverErrorsRetryAndClientErrorsDoNot(t *testing.T) {
	srv := newVendorFake(t, status(503), status(500), googleJSON(sineWAV(24000, 300)))
	e, _, _ := googleEngine(t, srv, nil)
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"}); err != nil {
		t.Fatalf("5xx then 200: %v", err)
	}

	down := newVendorFake(t, status(502))
	e, _, _ = googleEngine(t, down, nil)
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"}); !errors.Is(err, ErrVendor) {
		t.Fatalf("persistent 502: %v, want ErrVendor", err)
	}
	if n := len(down.Requests()); n != 4 {
		t.Fatalf("502 called %d times, want 4", n)
	}

	bad := newVendorFake(t, status(403))
	e, _, _ = googleEngine(t, bad, nil)
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"}); !errors.Is(err, ErrRejected) {
		t.Fatalf("403: %v, want ErrRejected", err)
	}
	if n := len(bad.Requests()); n != 1 {
		t.Fatalf("403 called %d times, want 1", n)
	}
}

func TestTTS_AC3_cancelledContextStopsRetrying(t *testing.T) {
	srv := newVendorFake(t, status(429))
	e, _, _ := googleEngine(t, srv, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Synthesize(ctx, Request{Text: "hola", Lang: "es-ES"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if n := len(srv.Requests()); n != 0 {
		t.Fatalf("vendor called %d times after cancel", n)
	}
}

func TestTTS_AC4_frCAFallsBackToFr(t *testing.T) {
	srv := newVendorFake(t, googleJSON(sineWAV(24000, 300)))
	e, _, _ := googleEngine(t, srv, nil)
	clip, err := e.Synthesize(context.Background(), Request{Text: "bonjour", Lang: "fr-CA", Party: Agent})
	if err != nil {
		t.Fatal(err)
	}
	if clip.Voice != "fr-FR-Neural2-B" {
		t.Fatalf("voice = %s, want the fr agent default fr-FR-Neural2-B", clip.Voice)
	}
	if got := clip.Metadata[MetaVoiceFallback]; got != "fr" {
		t.Fatalf("metadata voice_fallback = %q, want fr (metadata %v)", got, clip.Metadata)
	}
	var body struct{ Voice map[string]string }
	_ = json.Unmarshal(srv.Requests()[0].Body, &body)
	if body.Voice["languageCode"] != "fr-FR" {
		t.Fatalf("languageCode = %q, want the locale of the chosen voice", body.Voice["languageCode"])
	}

	exact, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es-ES"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := exact.Metadata[MetaVoiceFallback]; ok {
		t.Fatalf("an exact match must not record a fallback: %v", exact.Metadata)
	}
}

func TestTTS_AC4_catalogSelection(t *testing.T) {
	c, err := DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		vendor, lang string
		party        Party
		voice        string
		fallback     string
	}{
		{"google", "es-ES", Caller, "es-ES-Neural2-A", ""},
		{"google", "en-US", Agent, "en-US-Neural2-D", ""},
		{"google", "es_es", "", "es-ES-Neural2-A", ""},
		{"google", "ES-mx", Agent, "es-ES-Neural2-B", "es"},
		{"google", "fr-CA", Caller, "fr-FR-Neural2-A", "fr"},
		{"azure", "fr-CA", Agent, "fr-FR-HenriNeural", "fr"},
		{"deepgram", "en-GB", Caller, "aura-asteria-en", "en"},
		{"mock", "ja-JP", Agent, "mock-agent", "*"},
	}
	for _, tc := range cases {
		got, err := c.Select(tc.vendor, tc.lang, tc.party)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.vendor, tc.lang, err)
		}
		if got.Voice != tc.voice || got.FallbackLang != tc.fallback || got.Fallback != (tc.fallback != "") {
			t.Errorf("%s %s %s = %+v, want voice %s fallback %q", tc.vendor, tc.lang, tc.party, got, tc.voice, tc.fallback)
		}
	}
	if _, err := c.Select("deepgram", "fr-CA", Caller); !errors.Is(err, ErrNoVoice) {
		t.Fatalf("deepgram fr: %v, want ErrNoVoice", err)
	}
	if _, err := c.Select("google", "es-ES", "narrator"); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("bad party: %v", err)
	}
	if _, err := c.Select("google", "", Caller); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("empty lang: %v", err)
	}
}

func TestTTS_AC4_projectOverridesWinFieldByField(t *testing.T) {
	c, err := DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	o := c.Override(map[string]map[string]VoicePair{"Google": {"fr-CA": {Agent: "fr-CA-Neural2-B"}, "es": {Caller: "es-US-Neural2-A"}}})
	got, _ := o.Select("google", "fr-CA", Agent)
	if got.Voice != "fr-CA-Neural2-B" || got.Fallback || got.Locale != "fr-CA" {
		t.Fatalf("override agent = %+v", got)
	}
	if got, _ = o.Select("google", "fr-CA", Caller); got.Voice != "fr-FR-Neural2-A" || got.FallbackLang != "fr" {
		t.Fatalf("an override without a caller must fall through to the default: %+v", got)
	}
	if got, _ = o.Select("google", "es-MX", Agent); got.Voice != "es-ES-Neural2-B" {
		t.Fatalf("es agent kept = %+v", got)
	}
	if got, _ = o.Select("google", "es-MX", Caller); got.Voice != "es-US-Neural2-A" {
		t.Fatalf("es caller overridden = %+v", got)
	}
	if base, _ := c.Select("google", "es-MX", Caller); base.Voice != "es-ES-Neural2-A" {
		t.Fatal("Override must not change the catalog it was called on")
	}
}

func TestTTS_AC4_explicitVoiceBeatsTheCatalog(t *testing.T) {
	srv := newVendorFake(t, googleJSON(sineWAV(24000, 200)))
	e, _, _ := googleEngine(t, srv, nil)
	clip, err := e.Synthesize(context.Background(), Request{Text: "hello", Lang: "en-US", Voice: "en-GB-Neural2-B"})
	if err != nil {
		t.Fatal(err)
	}
	if clip.Voice != "en-GB-Neural2-B" || clip.Metadata != nil {
		t.Fatalf("clip voice %s metadata %v", clip.Voice, clip.Metadata)
	}
	var body struct{ Voice map[string]string }
	_ = json.Unmarshal(srv.Requests()[0].Body, &body)
	if body.Voice["languageCode"] != "en-GB" {
		t.Fatalf("languageCode = %q", body.Voice["languageCode"])
	}
}

func TestTTS_AC5_deepgramAdapter(t *testing.T) {
	srv := newVendorFake(t, rawWAV(sineWAV(24000, 1000)))
	b, err := NewBackend(VendorDeepgram, BackendOptions{
		Secrets: secretsWith(t, "vault:dg", "dg-key-456"), Getenv: func(k string) string {
			if k == EnvDeepgramKeyRef {
				return "vault:dg"
			}
			return ""
		}, BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	ledger := fakes.NewLedgerSink()
	e, err := New(Config{Backend: b, Ledger: ledger, ProjectID: testProject})
	if err != nil {
		t.Fatal(err)
	}
	clip, err := e.Synthesize(context.Background(), Request{SSML: "<speak>Hello <b>there</b></speak>", Lang: "en-US", Party: Agent})
	if err != nil {
		t.Fatal(err)
	}
	r := srv.Requests()[0]
	if r.Path != "/v1/speak" || r.Header.Get("Authorization") != "Token dg-key-456" {
		t.Fatalf("request = %s %v", r.Path, r.Header)
	}
	for _, want := range []string{"model=aura-orion-en", "encoding=linear16", "sample_rate=24000"} {
		if !strings.Contains(r.Query, want) {
			t.Errorf("query %q lacks %s", r.Query, want)
		}
	}
	if !strings.Contains(string(r.Body), "Hello") || !strings.Contains(string(r.Body), "there") {
		t.Fatalf("body = %s", r.Body)
	}
	if strings.Contains(string(r.Body), "<") {
		t.Fatalf("Aura has no SSML, markup must be stripped: %s", r.Body)
	}
	if clip.SampleRate != 8000 || math.Abs(float64(clip.DurationMs)-1000) > 10 {
		t.Fatalf("clip = %d Hz %d ms", clip.SampleRate, clip.DurationMs)
	}
	if e := ledger.Entries(); len(e) != 1 || e[0].Model != "deepgram" || e[0].CostUsdMicros != int64(clip.Characters)*15 {
		t.Fatalf("ledger = %+v", e)
	}
}

func TestTTS_AC5_azureAdapter(t *testing.T) {
	srv := newVendorFake(t, rawWAV(sineWAV(24000, 500)), rawWAV(sineWAV(24000, 500)))
	b, err := NewBackend(VendorAzure, BackendOptions{Secrets: secretsWith(t, "env:AZ", "az-key-789"), KeyRef: "env:AZ", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(Config{Backend: b})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Synthesize(context.Background(), Request{Text: `Tom & "Jerry" <3`, Lang: "fr-CA", Party: Caller}); err != nil {
		t.Fatal(err)
	}
	r := srv.Requests()[0]
	if r.Path != "/cognitiveservices/v1" || r.Header.Get("Ocp-Apim-Subscription-Key") != "az-key-789" ||
		r.Header.Get("Content-Type") != "application/ssml+xml" || r.Header.Get("X-Microsoft-Outputformat") != "riff-24khz-16bit-mono-pcm" {
		t.Fatalf("request = %s %v", r.Path, r.Header)
	}
	want := `<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="fr-FR"><voice name="fr-FR-DeniseNeural">Tom &amp; &#34;Jerry&#34; &lt;3</voice></speak>`
	if string(r.Body) != want {
		t.Fatalf("ssml = %s\nwant  %s", r.Body, want)
	}

	full := `<speak version="1.0" xml:lang="es-ES"><voice name="es-ES-ElviraNeural">Hola</voice></speak>`
	if _, err := e.Synthesize(context.Background(), Request{SSML: full, Lang: "es-ES"}); err != nil {
		t.Fatal(err)
	}
	if got := string(srv.Requests()[1].Body); got != full {
		t.Fatalf("a full <speak> document must be sent as written, got %s", got)
	}
}

func TestTTS_AC5_azureFragmentIsWrapped(t *testing.T) {
	got := azureSSML(BackendRequest{SSML: `Hola <break time="1s"/> mundo`, Lang: "es-ES", Voice: "es-ES-ElviraNeural"})
	if !strings.Contains(got, `<voice name="es-ES-ElviraNeural">Hola <break time="1s"/> mundo</voice>`) {
		t.Fatalf("ssml = %s", got)
	}
}

func TestTTS_AC5_mockIsDeterministicAndProportional(t *testing.T) {
	m := NewMock(MockConfig{})
	ctx := context.Background()
	a, err := m.Synthesize(ctx, BackendRequest{Text: "hola amigo", Voice: "mock-caller"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := m.Synthesize(ctx, BackendRequest{Text: "hola amigo", Voice: "mock-caller"})
	if !bytes.Equal(a.PCM, b.PCM) || a.SampleRate != 16000 {
		t.Fatal("mock output is not deterministic")
	}
	other, _ := m.Synthesize(ctx, BackendRequest{Text: "hola amigo", Voice: "mock-agent"})
	if bytes.Equal(a.PCM, other.PCM) {
		t.Fatal("the two parties must sound different")
	}
	short, _ := m.Synthesize(ctx, BackendRequest{Text: "hola", Voice: "mock-caller"})
	long, _ := m.Synthesize(ctx, BackendRequest{Text: "hola hola hola hola", Voice: "mock-caller"})
	if got, want := audio.DurationMs(len(a.PCM), a.SampleRate), int64(10*50); got != want {
		t.Fatalf("10 characters = %d ms, want %d", got, want)
	}
	if len(long.PCM) != 19*len(short.PCM)/4 {
		t.Fatalf("duration is not proportional to length: %d vs %d bytes", len(short.PCM), len(long.PCM))
	}
	if _, err := m.Synthesize(canceled(), BackendRequest{Text: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}

func TestTTS_AC5_mockTonesAvoidDTMF(t *testing.T) {
	dtmf := []float64{697, 770, 852, 941, 1209, 1336, 1477, 1633}
	for _, f := range mockTones {
		for _, d := range dtmf {
			if math.Abs(f-d) < 40 {
				t.Errorf("mock tone %.0f Hz is within 40 Hz of DTMF %.0f Hz", f, d)
			}
		}
	}
}

func TestTTS_AC5_mockEspeakHookAndFallback(t *testing.T) {
	var gotLang, gotText string
	m := NewMock(MockConfig{Espeak: true, EspeakRun: func(_ context.Context, lang, text string) ([]byte, error) {
		gotLang, gotText = lang, text
		return sineWAV(22050, 400), nil
	}})
	a, err := m.Synthesize(context.Background(), BackendRequest{Text: "hola", Lang: "es-ES", Voice: "mock-caller"})
	if err != nil || a.SampleRate != 22050 || gotLang != "es-ES" || gotText != "hola" {
		t.Fatalf("espeak path: %+v %v lang %q text %q", a.SampleRate, err, gotLang, gotText)
	}
	boom := NewMock(MockConfig{Espeak: true, EspeakRun: func(context.Context, string, string) ([]byte, error) { return nil, errors.New("exit 1") }})
	if _, err := boom.Synthesize(context.Background(), BackendRequest{Text: "hola"}); !errors.Is(err, ErrVendor) {
		t.Fatalf("espeak failure: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	tones, err := NewMock(MockConfig{Espeak: true}).Synthesize(context.Background(), BackendRequest{Text: "hola", Voice: "mock-caller"})
	if err != nil || tones.SampleRate != 16000 {
		t.Fatalf("no espeak-ng on PATH must fall back to tones: %v %d", err, tones.SampleRate)
	}
}

func TestTTS_AC5_cacheKeyIsTheDocumentedHash(t *testing.T) {
	a := CacheKey("t", "p", "google", "v", "es-ES", "hola", "")
	if a == CacheKey("t", "p", "google", "v", "es-ES", "hola", "<speak/>") ||
		a == CacheKey("t", "p", "azure", "v", "es-ES", "hola", "") ||
		a == CacheKey("t", "p", "google", "w", "es-ES", "hola", "") ||
		a == CacheKey("t", "p", "google", "v", "es-MX", "hola", "") ||
		a == CacheKey("t", "p", "google", "v", "es-ES", "chau", "") {
		t.Fatal("every field of vendor|voice|lang|text|ssml must change the key")
	}
	if a != CacheKey("t", "p", "google", "v", "es-ES", "hola", "") || !strings.HasPrefix(a, "qa/t/p/voice/tts-cache/") {
		t.Fatalf("key %q is not stable or not under the project folder", a)
	}
}

func TestTTS_AC5_cacheFailuresNeverStopASynthesis(t *testing.T) {
	store := fakes.NewObjectStore()
	store.FailWith("Get", errors.New("store down"))
	store.FailWith("Put", errors.New("store down"))
	ledger := fakes.NewLedgerSink()
	ledger.FailWith("Append", errors.New("ledger down"))
	e, err := New(Config{Backend: NewMock(MockConfig{}), Store: store, Ledger: ledger, TenantID: testTenant, ProjectID: testProject})
	if err != nil {
		t.Fatal(err)
	}
	if clip, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es"}); err != nil || clip.DurationMs <= 0 {
		t.Fatalf("clip %+v err %v", clip, err)
	}
}

func TestTTS_AC5_corruptCacheEntryIsAMiss(t *testing.T) {
	store := fakes.NewObjectStore()
	e, err := New(Config{Backend: NewMock(MockConfig{}), Store: store, TenantID: testTenant, ProjectID: testProject})
	if err != nil {
		t.Fatal(err)
	}
	key := CacheKey(testTenant, testProject, "mock", "mock-caller", "es", "hola", "")
	if _, err := store.Put(context.Background(), key, strings.NewReader("garbage"), -1, "audio/wav"); err != nil {
		t.Fatal(err)
	}
	clip, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es"})
	if err != nil || clip.CacheHit || clip.DurationMs <= 0 {
		t.Fatalf("clip %+v err %v", clip, err)
	}
	if again, _ := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es"}); !again.CacheHit {
		t.Fatal("the rewritten entry must serve the next call")
	}
}

func TestTTS_AC5_requestValidation(t *testing.T) {
	e, err := New(Config{Backend: NewMock(MockConfig{})})
	if err != nil {
		t.Fatal(err)
	}
	for name, req := range map[string]Request{
		"empty":      {Lang: "es"},
		"blank":      {Text: "  ", SSML: " ", Lang: "es"},
		"no lang":    {Text: "hola"},
		"bad party":  {Text: "hola", Lang: "es", Party: "narrator"},
		"blank lang": {Text: "hola", Lang: " "},
	} {
		_, err := e.Synthesize(context.Background(), req)
		if !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: err = %v, want ErrInvalidRequest", name, err)
		}
	}
}

func TestTTS_AC5_configValidation(t *testing.T) {
	if _, err := New(Config{}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("no backend: %v", err)
	}
	if _, err := New(Config{Backend: NewMock(MockConfig{}), Store: fakes.NewObjectStore()}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("cache without scope: %v", err)
	}
	if _, err := New(Config{Backend: NewMock(MockConfig{}), Ledger: fakes.NewLedgerSink()}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("ledger without project: %v", err)
	}
	if _, err := NewBackend("polly", BackendOptions{}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("unknown vendor: %v", err)
	}
	if _, err := NewBackend(VendorAzure, BackendOptions{Secrets: fakes.NewSecretResolver()}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("missing ref: %v", err)
	}
	if b, err := NewBackend(" Mock ", BackendOptions{}); err != nil || b.Name() != "mock" {
		t.Fatalf("mock: %v", err)
	}
}

func TestTTS_AC5_unknownSecretFailsBeforeAnyCall(t *testing.T) {
	srv := newVendorFake(t, status(200))
	b, err := NewBackend(VendorGoogle, BackendOptions{Secrets: fakes.NewSecretResolver(), KeyRef: "vault:missing", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := New(Config{Backend: b})
	_, err = e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es"})
	if !errors.Is(err, ports.ErrNotFound) || len(srv.Requests()) != 0 {
		t.Fatalf("err = %v, requests = %d", err, len(srv.Requests()))
	}
}

func TestTTS_AC5_badVendorAudioIsAVendorError(t *testing.T) {
	srv := newVendorFake(t, rawWAV([]byte("not audio")))
	b, _ := NewBackend(VendorAzure, BackendOptions{Secrets: secretsWith(t, "env:AZ", "k-12345"), KeyRef: "env:AZ", BaseURL: srv.URL})
	e, _ := New(Config{Backend: b, Retry: retryOnce()})
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es"}); !errors.Is(err, ErrVendor) {
		t.Fatalf("err = %v, want ErrVendor", err)
	}
	empty := newVendorFake(t, googleJSON(audio.EncodeWAV(nil, 24000, 1)))
	g, _ := NewBackend(VendorGoogle, BackendOptions{Secrets: secretsWith(t, "env:G", "k-12345"), KeyRef: "env:G", BaseURL: empty.URL})
	e, _ = New(Config{Backend: g, Retry: retryOnce()})
	if _, err := e.Synthesize(context.Background(), Request{Text: "hola", Lang: "es"}); !errors.Is(err, ErrVendor) {
		t.Fatalf("empty audio: %v", err)
	}
}

func TestTTS_AC5_stereoVendorAudioIsDownmixed(t *testing.T) {
	st := audio.SamplesToBytes([]int16{1000, 3000, 1000, 3000, 1000, 3000, 1000, 3000})
	a, err := decodeVendorWAV("x", audio.EncodeWAV(st, 8000, 2))
	if err != nil || len(a.PCM) != 8 {
		t.Fatalf("downmix: %v %d", err, len(a.PCM))
	}
}

func TestTTS_AC5_costAndCharacters(t *testing.T) {
	c, _ := DefaultCatalog()
	if got := c.CostMicros("Google", 1_000_000); got != 16_000_000 {
		t.Fatalf("1M chars = %d micros, want 16 USD", got)
	}
	if c.CostMicros("mock", 500) != 0 || c.CostMicros("unknown", 500) != 0 {
		t.Fatal("mock and unknown vendors are free")
	}
	if got := billableChars("héllo", ""); got != 5 {
		t.Fatalf("runes = %d, want 5", got)
	}
	if got := billableChars("", "<speak>Hi <break time='1s'/>there</speak>"); got != 8 {
		t.Fatalf("ssml chars = %d, want 8 (markup is not billed)", got)
	}
	if _, err := ParseCatalog([]byte("pricing: {x: {usdPerMillionChars: -1}}")); err == nil {
		t.Fatal("negative price must fail")
	}
	if _, err := ParseCatalog([]byte("voices: [")); err == nil {
		t.Fatal("bad yaml must fail")
	}
}

func TestTTS_AC5_logsLeakNeitherTextNorKey(t *testing.T) {
	const (
		key  = "fake-key-one-for-leak-test"
		text = "mi tarjeta es 4111 1111 1111 1111 y quiero cancelar el reembolso de Lucía"
	)
	for _, level := range []zerolog.Level{zerolog.InfoLevel, zerolog.DebugLevel} {
		var buf bytes.Buffer
		srv := newVendorFake(t, status(429), googleJSON(sineWAV(24000, 300)))
		b, _ := NewBackend(VendorGoogle, BackendOptions{Secrets: secretsWith(t, "env:G", key), KeyRef: "env:G", BaseURL: srv.URL})
		e, err := New(Config{
			Backend: b, Store: fakes.NewObjectStore(), TenantID: testTenant, ProjectID: testProject, Clock: newFakeClock(),
			Logger: log.New("qa-worker", "voice/tts", log.WithOutput(&buf), log.WithLevel(level)),
		})
		if err != nil {
			t.Fatal(err)
		}
		req := Request{Text: text, Lang: "es-ES"}
		for i := 0; i < 2; i++ {
			if _, err := e.Synthesize(context.Background(), req); err != nil {
				t.Fatal(err)
			}
		}
		out := buf.String()
		if !strings.Contains(out, "tts synthesized") {
			t.Fatalf("level %s: no log line was written: %q", level, out)
		}
		redact.Test_NoLeak(t, out, key)
		if strings.Contains(out, "reembolso") && level == zerolog.InfoLevel {
			t.Errorf("info log carries the text: %s", out)
		}
		if strings.Contains(out, "4111") {
			t.Errorf("log carries the card number: %s", out)
		}
		if level == zerolog.DebugLevel && !strings.Contains(out, "tts request") {
			t.Errorf("debug level must log the redacted request: %s", out)
		}
	}
}

func TestTTS_AC5_errorsLeakNeitherTextNorKey(t *testing.T) {
	const key = "fake-key-two-for-leak-test"
	text := "quiero cancelar mi plan secreto"
	fail := func(w *vendorFake) error {
		b, _ := NewBackend(VendorAzure, BackendOptions{Secrets: secretsWith(t, "env:A", key), KeyRef: "env:A", BaseURL: w.URL})
		e, _ := New(Config{Backend: b, Retry: retryOnce()})
		_, err := e.Synthesize(context.Background(), Request{Text: text, Lang: "es"})
		return err
	}
	rejected := newVendorFake(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte("bad request: " + key + " " + text))
	})
	err := fail(rejected)
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v", err)
	}
	redact.Test_NoLeak(t, err.Error(), key)
	if strings.Contains(err.Error(), "secreto") {
		t.Fatalf("error carries the text: %v", err)
	}

	rejected.Close()
	err = fail(rejected)
	if !errors.Is(err, ErrVendor) {
		t.Fatalf("closed server err = %v, want ErrVendor", err)
	}
	if strings.Contains(err.Error(), rejected.URL) {
		t.Fatalf("transport error keeps the URL: %v", err)
	}
}
