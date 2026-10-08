package testutil_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
)

const (
	apiToken = "fixture-credential-value"
	cookie   = "session=abc123def456"
)

func vendor(hits *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Set-Cookie", cookie)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"key":"FQA-1","echoedToken":"`+apiToken+`","reporter":"jane.doe@example.com"}`)
	}))
}

func get(t *testing.T, c *http.Client, url string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)
	req.Header.Set("Cookie", cookie)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestCassette_AC5_RecordThenReplayWithScrubbedSecrets(t *testing.T) {
	var hits atomic.Int32
	srv := vendor(&hits)
	defer srv.Close()
	dir := t.TempDir()
	url := srv.URL + "/rest/api/3/issue/FQA-1?token=" + apiToken + "&fields=summary"

	rec := testutil.New(t, "issue", testutil.WithDir(dir), testutil.WithRecording(true), testutil.WithSecrets(apiToken))
	if !rec.Recording() {
		t.Fatal("WithRecording(true) must record")
	}
	live := get(t, rec.Client(), url)
	if hits.Load() != 1 || !strings.Contains(live, "FQA-1") {
		t.Fatalf("live call: hits %d body %q", hits.Load(), live)
	}
	if err := rec.Stop(); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "issue.yaml"))
	if err != nil {
		t.Fatalf("cassette not written: %v", err)
	}
	for _, leak := range []string{apiToken, "abc123def456", "Authorization", "Set-Cookie", "Cookie:", "jane.doe@example.com"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("cassette leaks %q:\n%s", leak, raw)
		}
	}
	if !strings.Contains(string(raw), testutil.Mask) || !strings.Contains(string(raw), "fields=summary") {
		t.Errorf("cassette should keep the shape and mask the values:\n%s", raw)
	}

	replay := testutil.New(t, "issue", testutil.WithDir(dir), testutil.WithRecording(false), testutil.WithSecrets(apiToken))
	if replay.Recording() {
		t.Fatal("WithRecording(false) must replay")
	}
	srv.Close()
	again := get(t, replay.Client(), url)
	if hits.Load() != 1 {
		t.Errorf("replay reached the server: hits = %d", hits.Load())
	}
	if strings.Contains(again, apiToken) || !strings.Contains(again, "FQA-1") {
		t.Errorf("replayed body = %q, want the scrubbed recording", again)
	}
}

func TestCassette_AC5_ReplayNeverTouchesTheNetwork(t *testing.T) {
	var hits atomic.Int32
	srv := vendor(&hits)
	defer srv.Close()
	dir := t.TempDir()

	rec := testutil.New(t, "one", testutil.WithDir(dir), testutil.WithRecording(true))
	get(t, rec.Client(), srv.URL+"/a")
	if err := rec.Stop(); err != nil {
		t.Fatal(err)
	}

	replay := testutil.New(t, "one", testutil.WithDir(dir), testutil.WithRecording(false))
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/not-recorded", nil)
	if resp, err := replay.Transport().RoundTrip(req); err == nil {
		resp.Body.Close()
		t.Fatal("a request outside the cassette must fail")
	}
	if hits.Load() != 1 {
		t.Errorf("hits = %d, want 1 (the recording only)", hits.Load())
	}
}

func TestCassette_AC5_BodiesMatchAfterScrubbing(t *testing.T) {
	var hits atomic.Int32
	srv := vendor(&hits)
	defer srv.Close()
	dir := t.TempDir()
	post := func(c *http.Client, body string) error {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/comment", strings.NewReader(body))
		resp, err := c.Do(req)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}

	rec := testutil.New(t, "post", testutil.WithDir(dir), testutil.WithRecording(true), testutil.WithSecrets(apiToken))
	if err := post(rec.Client(), `{"body":"hello `+apiToken+`"}`); err != nil {
		t.Fatal(err)
	}
	if err := rec.Stop(); err != nil {
		t.Fatal(err)
	}
	replay := testutil.New(t, "post", testutil.WithDir(dir), testutil.WithRecording(false), testutil.WithSecrets(apiToken))
	if err := post(replay.Client(), `{"body":"hello `+apiToken+`"}`); err != nil {
		t.Errorf("same body with the secret must match the scrubbed cassette: %v", err)
	}
	if err := post(replay.Client(), `{"body":"different"}`); err == nil {
		t.Error("a different body must not match")
	}
}

func TestCassette_AC5_ScrubMasksSecretsAndBearerTokens(t *testing.T) {
	got := testutil.Scrub("sent Authorization Bearer abcdefghijklmnop to https://x/?k=my-secret-val", "my-secret-val")
	if strings.Contains(got, "abcdefghijklmnop") || strings.Contains(got, "my-secret-val") {
		t.Errorf("Scrub = %q", got)
	}
	if testutil.Scrub("plain text") != "plain text" {
		t.Error("Scrub must leave ordinary text alone")
	}
}

func TestCassette_AC5_EnvSwitchesToRecordMode(t *testing.T) {
	t.Setenv(testutil.EnvRecord, "1")
	c := testutil.New(t, "env", testutil.WithDir(t.TempDir()))
	if !c.Recording() {
		t.Error("QA_VCR_RECORD=1 must record")
	}
}

func TestCassette_AC5_ReplayIsTheDefault(t *testing.T) {
	t.Setenv(testutil.EnvRecord, "")
	dir := t.TempDir()
	rec := testutil.New(t, "def", testutil.WithDir(dir), testutil.WithRecording(true))
	if err := rec.Stop(); err != nil {
		t.Fatal(err)
	}
	if c := testutil.New(t, "def", testutil.WithDir(dir)); c.Recording() {
		t.Error("without QA_VCR_RECORD the harness must replay")
	}
}
