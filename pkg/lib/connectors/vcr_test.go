package connectors_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// A connector test records once against the vendor and replays forever after:
// here the "vendor" is a local server, and the shared HTTP client runs on the
// cassette transport exactly as an adapter's tests will.
func TestConnectors_AC5_HTTPClientRunsOnACassette(t *testing.T) {
	const token = "fixture-credential-value"
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"key":"FQA-9","summary":"recorded"}`)
	}))
	defer srv.Close()
	dir := t.TempDir()

	call := func(c *testutil.Cassette) string {
		t.Helper()
		client := connectors.NewHTTPClient(connectors.HTTPOptions{Transport: c.Transport(), Clock: clock.NewFake(time.Now())})
		ctx, _ := httpCtx(t)
		req := newReq(ctx, t, http.MethodGet, srv.URL+"/issue/FQA-9", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	rec := testutil.New(t, "issue", testutil.WithDir(dir), testutil.WithRecording(true), testutil.WithSecrets(token))
	if got := call(rec); !strings.Contains(got, "FQA-9") {
		t.Fatalf("recorded call body = %q", got)
	}
	if err := rec.Stop(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "issue.yaml"))
	if strings.Contains(string(raw), token) || strings.Contains(string(raw), "Authorization") {
		t.Errorf("cassette leaks the credential:\n%s", raw)
	}
	if strings.Count(string(raw), "code: 429") != 1 || strings.Count(string(raw), "code: 200") != 1 {
		t.Errorf("cassette should hold the 429 and the 200:\n%s", raw)
	}

	srv.Close()
	replay := testutil.New(t, "issue", testutil.WithDir(dir), testutil.WithRecording(false), testutil.WithSecrets(token))
	if got := call(replay); !strings.Contains(got, "FQA-9") {
		t.Errorf("replayed call body = %q, want the recording including its retry", got)
	}
	if hits.Load() != 2 {
		t.Errorf("hits = %d, want 2 from the recording only", hits.Load())
	}
}
