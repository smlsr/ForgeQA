package bitbucket_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// authSpy records the Authorization header of every request it forwards.
type authSpy struct {
	next http.Handler
	mu   sync.Mutex
	seen []string
}

func (s *authSpy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.seen = append(s.seen, r.Header.Get("Authorization"))
	s.mu.Unlock()
	s.next.ServeHTTP(w, r)
}

func (s *authSpy) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.seen) == 0 {
		return ""
	}
	return s.seen[len(s.seen)-1]
}

func cfgJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBitbucket_AC5_RegisterBindsBothKindsAndProbesThroughTheRegistry(t *testing.T) {
	cloudSpy := &authSpy{next: fakeCloud{newModel()}}
	dcSpy := &authSpy{next: fakeDC{newModel()}}
	cloudSrv := httptest.NewServer(cloudSpy)
	defer cloudSrv.Close()
	dcSrv := httptest.NewServer(dcSpy)
	defer dcSrv.Close()

	vault := fakes.NewSecretResolver().Set("env:BB_CLOUD", testToken).Set("env:BB_DC", testToken).Set("env:BB_APP", testToken).Set(hookRef, webhookSecret)
	store := connectors.NewMemoryStore(
		connectors.Row{ID: "c-cloud", ProjectID: "p-hos", Kind: bitbucket.KindCloud, Name: "cloud", SecretRef: "env:BB_CLOUD", Enabled: true,
			Config: cfgJSON(t, map[string]any{"baseUrl": cloudSrv.URL + "/2.0", "workspace": "hos", "repo": "demo", "jiraKey": "HOS", "webhookSecretRef": hookRef, "reviewers": []string{"{u1}"}})},
		connectors.Row{ID: "c-app", ProjectID: "p-hos", Kind: bitbucket.KindCloud, Name: "app password", SecretRef: "env:BB_APP", Enabled: false,
			Config: cfgJSON(t, map[string]any{"baseUrl": cloudSrv.URL + "/2.0", "workspace": "hos", "repo": "demo", "username": "ci-bot"})},
		connectors.Row{ID: "c-dc", ProjectID: "p-hos", Kind: bitbucket.KindDC, Name: "dc", SecretRef: "env:BB_DC", Enabled: false,
			Config: cfgJSON(t, map[string]any{"baseUrl": dcSrv.URL, "projectKey": "HOS", "repo": "demo", "jiraKey": "HOS"})},
		connectors.Row{ID: "c-bad-dc", ProjectID: "p-hos", Kind: bitbucket.KindDC, Name: "bad", SecretRef: "env:BB_DC", Enabled: false,
			Config: cfgJSON(t, map[string]any{"baseUrl": dcSrv.URL, "repo": "demo"})},
		connectors.Row{ID: "c-bad-key", ProjectID: "p-hos", Kind: bitbucket.KindCloud, Name: "bad key", SecretRef: "env:BB_CLOUD", Enabled: false,
			Config: cfgJSON(t, map[string]any{"workspace": "hos", "repo": "demo", "jiraKey": "not a key"})},
	)
	reg := connectors.NewRegistry(store, vault, connectors.WithClock(clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))))
	bitbucket.Register(reg, vault)

	if got := strings.Join(reg.Kinds(), ","); got != "bitbucket,bitbucket_dc" {
		t.Fatalf("registered kinds = %s", got)
	}

	res, err := reg.ForProject(context.Background(), "p-hos")
	if err != nil {
		t.Fatal(err)
	}
	if res.Scm == nil {
		t.Fatalf("no SCM adapter: skipped = %+v", res.Skipped)
	}
	if _, ok := res.Scm.(*bitbucket.Cloud); !ok {
		t.Errorf("adapter = %T, want *bitbucket.Cloud", res.Scm)
	}
	if _, err := res.Scm.GetPR(ctx(), "12"); err != nil {
		t.Fatal(err)
	}
	if got := cloudSpy.last(); got != "Bearer "+testToken {
		t.Errorf("Cloud token auth header = %q, want Bearer", got)
	}

	for _, id := range []string{"c-cloud", "c-app", "c-dc"} {
		p, err := reg.Probe(context.Background(), "p-hos", id)
		if err != nil || !p.OK {
			t.Errorf("Probe(%s) = %+v, %v", id, p, err)
		}
	}
	if got := cloudSpy.last(); !strings.HasPrefix(got, "Basic ") {
		t.Errorf("app password auth header = %q, want Basic", got)
	}
	if got := dcSpy.last(); got != "Bearer "+testToken {
		t.Errorf("DC PAT auth header = %q, want Bearer", got)
	}
	for _, id := range []string{"c-bad-dc", "c-bad-key"} {
		p, err := reg.Probe(context.Background(), "p-hos", id)
		if err != nil || p.OK || !strings.Contains(p.Detail, "invalid config") {
			t.Errorf("Probe(%s) = %+v, %v, want a schema failure", id, p, err)
		}
	}
}

func TestBitbucket_AC5_PaginationNeverLeavesTheConnectorHost(t *testing.T) {
	var evilHits int
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { evilHits++ }))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"values": []any{}, "next": evil.URL + "/steal"})
	}))
	defer srv.Close()
	cfg := cloudConfig()
	cfg.BaseURL = srv.URL + "/2.0"
	a, err := bitbucket.NewCloud(spec(t, bitbucket.KindCloud, cfg, connectors.NewHTTPClient(connectors.HTTPOptions{})), secrets())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ListPRs(ctx()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("ListPRs = %v, want ErrInvalid", err)
	}
	if evilHits != 0 {
		t.Errorf("the other host got %d requests with the credentials", evilHits)
	}
}

func TestBitbucket_AC5_ErrorsMapToPortSentinelsAndNeverCarrySecrets(t *testing.T) {
	status := http.StatusUnauthorized
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":{"message":"token ` + testToken + ` rejected for jane.doe@example.com"}}`))
	}))
	defer srv.Close()
	cfg := cloudConfig()
	cfg.BaseURL = srv.URL + "/2.0"
	a, err := bitbucket.NewCloud(spec(t, bitbucket.KindCloud, cfg, connectors.NewHTTPClient(connectors.HTTPOptions{})), secrets())
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.GetPR(ctx(), "12")
	if !errors.Is(err, bitbucket.ErrUnauthorized) || errors.Is(err, ports.ErrNotFound) {
		t.Errorf("401 = %v, want ErrUnauthorized", err)
	}
	if strings.Contains(err.Error(), "jane.doe@example.com") {
		t.Errorf("error leaks an email: %v", err)
	}
	p, err := a.Probe(ctx())
	if err != nil || p.OK || !strings.Contains(p.Detail, "authentication") {
		t.Errorf("Probe on 401 = %+v, %v", p, err)
	}
	status = http.StatusConflict
	if _, err := a.GetPR(ctx(), "12"); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("409 = %v, want ErrConflict", err)
	}
	status = http.StatusBadGateway
	fast := connectors.NewHTTPClient(connectors.HTTPOptions{MaxAttempts: 1})
	b, _ := bitbucket.NewCloud(spec(t, bitbucket.KindCloud, cfg, fast), secrets())
	if _, err := b.Probe(ctx()); err == nil {
		t.Error("Probe on 502 must return the error")
	}
}
