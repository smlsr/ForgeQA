package tts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/audio"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

const (
	testTenant  = "01TENANT"
	testProject = "01PROJECT"
)

// sineWAV returns a mono PCM16 WAV of ms milliseconds of a 1 kHz tone.
func sineWAV(rate, ms int) []byte {
	n := rate * ms / 1000
	s := make([]int16, n)
	for i := range s {
		s[i] = int16(8000 * math.Sin(2*math.Pi*1000*float64(i)/float64(rate)))
	}
	return audio.EncodeWAV(audio.SamplesToBytes(s), rate, 1)
}

// recorded is one request a fake vendor saw.
type recorded struct {
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

// vendorFake is an httptest server that answers from a script of handlers, one
// per call; the last handler repeats.
type vendorFake struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recorded
	script   []http.HandlerFunc
}

func newVendorFake(t *testing.T, script ...http.HandlerFunc) *vendorFake {
	t.Helper()
	v := &vendorFake{script: script}
	v.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		v.mu.Lock()
		v.requests = append(v.requests, recorded{Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: body})
		i := min(len(v.requests), len(v.script)) - 1
		h := v.script[i]
		v.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(v.Close)
	return v
}

func (v *vendorFake) Requests() []recorded {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]recorded(nil), v.requests...)
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func statusAfter(code int, retryAfter string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", retryAfter)
		w.WriteHeader(code)
	}
}

func rawWAV(wav []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(wav)
	}
}

func googleJSON(wav []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"audioContent": base64.StdEncoding.EncodeToString(wav)})
	}
}

// secretsWith returns a resolver holding ref -> value and resets the redactor
// when the test ends.
func secretsWith(t *testing.T, ref, value string) *fakes.SecretResolver {
	t.Helper()
	t.Cleanup(redact.ResetSecrets)
	return fakes.NewSecretResolver().Set(ref, value)
}

func newFakeClock() *clock.Fake { return clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) }

func canceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func retryOnce() retry.Config { return retry.Config{MaxAttempts: 1} }
