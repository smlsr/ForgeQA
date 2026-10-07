package notify

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	testProject = "p-hos"
	testConsole = "https://console.example.test"
	testSecret  = "fake-signing-secret-for-notify-tests"
)

var testEpoch = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

// capture is an httptest receiver that records every request.
type capture struct {
	*httptest.Server
	mu       sync.Mutex
	requests []received
	status   func(n int) int
	// retryAfter, when set, is sent as the Retry-After header of a 429.
	retryAfter string
}

type received struct {
	Body   []byte
	Header http.Header
}

func newCapture(t *testing.T, status func(n int) int) *capture {
	t.Helper()
	c := &capture{status: status}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		c.requests = append(c.requests, received{Body: body, Header: r.Header.Clone()})
		n := len(c.requests)
		c.mu.Unlock()
		code := http.StatusOK
		if c.status != nil {
			code = c.status(n)
		}
		if code == http.StatusTooManyRequests && c.retryAfter != "" {
			w.Header().Set("Retry-After", c.retryAfter)
		}
		w.WriteHeader(code)
	}))
	t.Cleanup(c.Close)
	return c
}

func (c *capture) all() []received {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]received(nil), c.requests...)
}

// harness wires a Notifier to fakes.
type harness struct {
	*Notifier
	store    *MemoryStore
	secrets  *fakes.SecretResolver
	clock    *clock.Fake
	counters *Counters
	logs     *bytes.Buffer
}

func newHarness(t *testing.T, mutate ...func(*Config)) *harness {
	t.Helper()
	t.Cleanup(redact.ResetSecrets)
	h := &harness{
		store:    NewMemoryStore(),
		secrets:  fakes.NewSecretResolver(),
		clock:    clock.NewFake(testEpoch),
		counters: NewCounters(),
		logs:     &bytes.Buffer{},
	}
	logger := log.New("forge-qa", "notify", log.WithOutput(h.logs))
	cfg := Config{
		ConsoleBaseURL: testConsole,
		Clock:          h.clock,
		Metrics:        h.counters,
		Logger:         &logger,
	}
	for _, m := range mutate {
		m(&cfg)
	}
	n, err := New(h.store, h.secrets, cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	h.Notifier = n
	h.secrets.Set("store:notify-webhook", testSecret)
	return h
}

// subscribe adds an enabled row whose target is url.
func (h *harness) subscribe(channel, event, id, url string) Subscription {
	ref := "store:target-" + id
	h.secrets.Set(ref, url)
	s := Subscription{ID: id, ProjectID: testProject, Channel: channel, Event: event, TargetRef: ref}
	h.store.Add(s)
	return s
}

func withPII(t *testing.T, on bool) {
	t.Helper()
	was := redact.PIIEnabled()
	redact.SetPII(on)
	t.Cleanup(func() { redact.SetPII(was) })
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("body is not JSON: %v\n%s", err, body)
	}
	return m
}

func logLines(h *harness) []map[string]any {
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(h.logs.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

func hasLog(h *harness, level, msg string) bool {
	for _, l := range logLines(h) {
		if l["level"] == level && l["message"] == msg {
			return true
		}
	}
	return false
}

func finishedPayload() map[string]any {
	return map[string]any{
		"runId":      "01RUN",
		"ticketRef":  "FQA-12",
		"overall":    "RISK",
		"pass":       2,
		"projectId":  testProject,
		"prRef":      "LEAK-prRef",
		"ticketBody": "LEAK-ticketBody: the customer wants a refund",
		"prompt":     "LEAK-prompt: you are a QA agent",
		"completion": "LEAK-completion",
	}
}

// fakeFS builds an in-memory template directory.
func fakeFS(files map[string]string) fs.FS {
	m := fstest.MapFS{}
	for name, body := range files {
		m[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return m
}
