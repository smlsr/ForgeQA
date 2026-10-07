package gitlab_test

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/gitlab"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
)

const webhookToken = "whsec-fixture-token-4242"

// call is one request the adapter sent.
type call struct {
	Method string
	URL    string
	Body   string
	Header http.Header
}

// spy records every request that passes through to the next round tripper.
type spy struct {
	next  http.RoundTripper
	mu    sync.Mutex
	calls []call
}

func (s *spy) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	if r.Body != nil && r.Body != http.NoBody {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(b))
		body = string(b)
	}
	s.mu.Lock()
	s.calls = append(s.calls, call{Method: r.Method, URL: r.URL.String(), Body: body, Header: r.Header.Clone()})
	s.mu.Unlock()
	return s.next.RoundTrip(r)
}

func (s *spy) all() []call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]call(nil), s.calls...)
}

// find returns the calls whose method matches and whose URL contains sub.
func (s *spy) find(method, sub string) []call {
	var out []call
	for _, c := range s.all() {
		if c.Method == method && strings.Contains(c.URL, sub) {
			out = append(out, c)
		}
	}
	return out
}

// toFake sends every request to the fake instead of the host in its URL, so a
// cassette recorded against it holds the real gitlab.com URLs.
type toFake struct{ srv string }

func (t toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	u, err := url.Parse(t.srv)
	if err != nil {
		return nil, err
	}
	c := r.Clone(r.Context())
	c.URL.Scheme, c.URL.Host = u.Scheme, u.Host
	c.Host = u.Host
	return http.DefaultTransport.RoundTrip(c)
}

func projectConfig() gitlab.Config { return gitlab.Config{ProjectPath: fakeProject} }

// newAdapter returns an adapter for gitlab.com whose HTTP replays the cassette.
// With QA_VCR_RECORD=1 the cassette is recorded against the in-test fake
// instead, so the same test code produces and checks the file.
func newAdapter(t *testing.T, cassette string, fake *fakeGitLab, cfg gitlab.Config, opts ...gitlab.Option) (*gitlab.Adapter, *spy) {
	t.Helper()
	c := testutil.New(t, cassette,
		testutil.WithSecrets(fakeToken, webhookToken),
		testutil.WithRealTransport(toFake{srv: fake.srv.URL}),
	)
	sp := &spy{next: c.Transport()}
	hc := connectors.NewHTTPClient(connectors.HTTPOptions{Transport: sp, RatePerSecond: -1, MaxAttempts: 1})
	opts = append([]gitlab.Option{gitlab.WithWebhookToken(connectors.NewSecret(webhookToken))}, opts...)
	a, err := gitlab.New(cfg, connectors.NewSecret(fakeToken), hc, opts...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a, sp
}

// newLiveAdapter talks to the fake over HTTP without a cassette.
func newLiveAdapter(t *testing.T, fake *fakeGitLab, cfg gitlab.Config, opts ...gitlab.Option) *gitlab.Adapter {
	t.Helper()
	cfg.BaseURL = fake.srv.URL
	hc := connectors.NewHTTPClient(connectors.HTTPOptions{RatePerSecond: -1, MaxAttempts: 1})
	a, err := gitlab.New(cfg, connectors.NewSecret(fakeToken), hc, opts...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

// stubTransport answers every request with a canned response and records it.
type stubTransport struct {
	mu    sync.Mutex
	calls []call
	reply func(r *http.Request) (int, string)
}

func (s *stubTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.calls = append(s.calls, call{Method: r.Method, URL: r.URL.String(), Header: r.Header.Clone()})
	s.mu.Unlock()
	code, body := s.reply(r)
	return &http.Response{
		StatusCode: code,
		Status:     http.StatusText(code),
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}, nil
}
