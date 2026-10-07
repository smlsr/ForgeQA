package bitbucket_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const hookRef = "env:BITBUCKET_WEBHOOK_SECRET"

// call is one request the adapter sent.
type call struct {
	Method string
	URL    string
	Body   string
}

// spy records what crosses the wire, replayed or recorded.
type spy struct {
	inner http.RoundTripper
	mu    sync.Mutex
	calls []call
}

func (s *spy) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	if req.Body != nil && req.Body != http.NoBody {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(b))
		body = string(b)
	}
	s.mu.Lock()
	s.calls = append(s.calls, call{Method: req.Method, URL: req.URL.String(), Body: body})
	s.mu.Unlock()
	return s.inner.RoundTrip(req)
}

func (s *spy) all() []call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]call(nil), s.calls...)
}

// matching returns the calls whose method is method and whose URL contains part.
func (s *spy) matching(method, part string) []call {
	var out []call
	for _, c := range s.all() {
		if c.Method == method && strings.Contains(c.URL, part) {
			out = append(out, c)
		}
	}
	return out
}

type rewrite struct{ to *url.URL }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	c := req.Clone(req.Context())
	c.URL.Scheme, c.URL.Host = r.to.Scheme, r.to.Host
	c.Host = r.to.Host
	return http.DefaultTransport.RoundTrip(c)
}

func recording() bool {
	v := strings.ToLower(os.Getenv(testutil.EnvRecord))
	return v == "1" || v == "true"
}

// wire opens the cassette called name. Replay is the default; with
// QA_VCR_RECORD=1 the requests go to handler and are written to testdata.
func wire(t *testing.T, name string, handler http.Handler) (*spy, *connectors.HTTPClient) {
	t.Helper()
	opts := []testutil.Option{testutil.WithDir("testdata"), testutil.WithSecrets(testToken, webhookSecret)}
	if recording() {
		srv := httptest.NewServer(handler)
		t.Cleanup(srv.Close)
		u, err := url.Parse(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		opts = append(opts, testutil.WithRealTransport(rewrite{to: u}))
	}
	cas := testutil.New(t, name, opts...)
	sp := &spy{inner: cas.Transport()}
	h := connectors.NewHTTPClient(connectors.HTTPOptions{
		Transport:     sp,
		Clock:         clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
		RatePerSecond: -1,
	})
	return sp, h
}

func secrets() *fakes.SecretResolver {
	return fakes.NewSecretResolver().Set(hookRef, webhookSecret)
}

func spec(t *testing.T, kind string, cfg bitbucket.Config, h *connectors.HTTPClient) connectors.Spec {
	t.Helper()
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return connectors.Spec{ID: "c-bb", ProjectID: "p-hos", Kind: kind, Name: "bitbucket", Config: b, Secret: connectors.NewSecret(testToken), HTTP: h}
}

func cloudConfig() bitbucket.Config {
	return bitbucket.Config{Workspace: "hos", Repo: "demo", JiraKey: "HOS", WebhookSecretRef: hookRef}
}

func dcConfig() bitbucket.Config {
	return bitbucket.Config{BaseURL: dcSite, ProjectKey: "HOS", Repo: "demo", JiraKey: "HOS", WebhookSecretRef: hookRef}
}

func newCloud(t *testing.T, cassette string, mod ...func(*bitbucket.Config)) (*bitbucket.Cloud, *spy) {
	t.Helper()
	sp, h := wire(t, cassette, fakeCloud{newModel()})
	cfg := cloudConfig()
	for _, m := range mod {
		m(&cfg)
	}
	a, err := bitbucket.NewCloud(spec(t, bitbucket.KindCloud, cfg, h), secrets())
	if err != nil {
		t.Fatal(err)
	}
	return a, sp
}

func newDC(t *testing.T, cassette string, mod ...func(*bitbucket.Config)) (*bitbucket.DC, *spy) {
	t.Helper()
	sp, h := wire(t, cassette, fakeDC{newModel()})
	cfg := dcConfig()
	for _, m := range mod {
		m(&cfg)
	}
	a, err := bitbucket.NewDC(spec(t, bitbucket.KindDC, cfg, h), secrets())
	if err != nil {
		t.Fatal(err)
	}
	return a, sp
}

func ctx() context.Context { return context.Background() }
