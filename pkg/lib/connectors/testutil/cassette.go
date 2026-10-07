package testutil

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gopkg.in/dnaeon/go-vcr.v4/pkg/cassette"
	"gopkg.in/dnaeon/go-vcr.v4/pkg/recorder"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// EnvRecord switches the harness from replay to record when it is "1" or "true".
const EnvRecord = "QA_VCR_RECORD"

// Mask replaces every scrubbed value in a cassette.
const Mask = "[REDACTED]"

// ErrNoNetworkInReplay is what a request outside the cassette gets in replay mode.
var ErrNoNetworkInReplay = errors.New("testutil: request is not in the cassette and replay mode never calls the network")

var sensitiveHeaders = []string{
	"Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie",
	"X-Api-Key", "X-Auth-Token", "X-Access-Token", "X-Hub-Signature", "X-Hub-Signature-256",
}

var sensitiveQuery = []string{"token", "access_token", "api_key", "apikey", "key", "secret", "password", "client_secret", "signature"}

// Option tunes New.
type Option func(*config)

type config struct {
	dir     string
	secrets []string
	real    http.RoundTripper
	record  bool
}

// WithDir stores cassettes in dir instead of ./testdata.
func WithDir(dir string) Option { return func(c *config) { c.dir = dir } }

// WithSecrets lists values that must never reach a cassette; each is replaced
// with Mask wherever it appears (URL, headers, bodies).
func WithSecrets(values ...string) Option {
	return func(c *config) {
		for _, v := range values {
			if v != "" {
				c.secrets = append(c.secrets, v)
			}
		}
	}
}

// WithRealTransport sets the transport used when recording. Default is
// http.DefaultTransport.
func WithRealTransport(rt http.RoundTripper) Option { return func(c *config) { c.real = rt } }

// WithRecording forces record mode on or off regardless of QA_VCR_RECORD.
func WithRecording(on bool) Option { return func(c *config) { c.record = on } }

// Cassette is an open recording.
type Cassette struct {
	rec  *recorder.Recorder
	once sync.Once
	err  error
}

// New opens the cassette called name (without extension) and stops it when the
// test ends, which writes it to disk in record mode.
func New(t testing.TB, name string, opts ...Option) *Cassette {
	t.Helper()
	cfg := config{dir: "testdata", record: envRecord()}
	for _, o := range opts {
		o(&cfg)
	}
	s := scrubber{secrets: cfg.secrets}
	mode := recorder.ModeReplayOnly
	if cfg.record {
		mode = recorder.ModeRecordOnly
	}
	real := cfg.real
	if real == nil {
		real = http.DefaultTransport
	}
	if !cfg.record {
		real = denyTransport{}
	}
	rec, err := recorder.New(filepath.Join(cfg.dir, name),
		recorder.WithMode(mode),
		recorder.WithRealTransport(real),
		recorder.WithMatcher(s.matcher),
		recorder.WithSkipRequestLatency(true),
		recorder.WithHook(s.interaction, recorder.AfterCaptureHook),
		recorder.WithHook(s.interaction, recorder.BeforeSaveHook),
	)
	if err != nil {
		t.Fatalf("testutil: open cassette %s: %v", name, err)
	}
	c := &Cassette{rec: rec}
	t.Cleanup(func() {
		if err := c.Stop(); err != nil {
			t.Errorf("testutil: stop cassette %s: %v", name, err)
		}
	})
	return c
}

// Stop closes the cassette; in record mode it writes the scrubbed file. The test
// cleanup calls it, so call it yourself only to replay what you just recorded.
func (c *Cassette) Stop() error {
	c.once.Do(func() { c.err = c.rec.Stop() })
	return c.err
}

func envRecord() bool {
	v := strings.ToLower(os.Getenv(EnvRecord))
	return v == "1" || v == "true"
}

// Transport returns the recording round tripper for connectors.HTTPOptions.
func (c *Cassette) Transport() http.RoundTripper { return c.rec }

// Client returns an *http.Client that goes through the cassette.
func (c *Cassette) Client() *http.Client { return c.rec.GetDefaultClient() }

// Recording reports whether the cassette records instead of replaying.
func (c *Cassette) Recording() bool { return c.rec.IsRecording() }

type denyTransport struct{}

func (denyTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, ErrNoNetworkInReplay
}

// Scrub returns s with every secret replaced by Mask and the shared redactor
// (bearer tokens, JWTs, card numbers, emails) applied.
func Scrub(s string, secrets ...string) string { return scrubber{secrets: secrets}.text(s) }

type scrubber struct{ secrets []string }

func (s scrubber) text(v string) string {
	for _, sec := range s.secrets {
		v = strings.ReplaceAll(v, sec, Mask)
	}
	return redact.String(v)
}

func (s scrubber) url(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return s.text(raw)
	}
	u.User = nil
	q := u.Query()
	for k := range q {
		if isSensitiveKey(k) {
			q.Set(k, Mask)
		}
	}
	u.RawQuery = q.Encode()
	return s.text(u.String())
}

func isSensitiveKey(k string) bool {
	k = strings.ToLower(k)
	for _, s := range sensitiveQuery {
		if k == s {
			return true
		}
	}
	return redact.SensitiveKey(k)
}

func (s scrubber) headers(h http.Header) {
	for _, name := range sensitiveHeaders {
		h.Del(name)
	}
	for k, vs := range h {
		for i, v := range vs {
			vs[i] = s.text(v)
		}
		h[k] = vs
	}
}

func (s scrubber) interaction(i *cassette.Interaction) error {
	s.headers(i.Request.Headers)
	s.headers(i.Response.Headers)
	i.Request.URL = s.url(i.Request.URL)
	i.Request.Body = s.text(i.Request.Body)
	i.Request.RemoteAddr = ""
	i.Response.Body = s.text(i.Response.Body)
	for k, vs := range i.Request.Form {
		for j, v := range vs {
			if isSensitiveKey(k) {
				vs[j] = Mask
				continue
			}
			vs[j] = s.text(v)
		}
		i.Request.Form[k] = vs
	}
	return nil
}

// matcher compares method, scrubbed URL and scrubbed body. Headers are not
// compared: the cassette holds none of the credential headers.
func (s scrubber) matcher(r *http.Request, i cassette.Request) bool {
	if r.Method != i.Method || s.url(r.URL.String()) != i.URL {
		return false
	}
	var body string
	if r.Body != nil && r.Body != http.NoBody {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return false
		}
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(b))
		body = string(b)
	}
	return s.text(body) == i.Body
}
