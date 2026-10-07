package bitbucket_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	kindCloud = "bitbucket"
	kindDC    = "bitbucket_dc"
)

// vault is a SecretResolver over a map.
type vault map[string]string

func (v vault) Resolve(_ context.Context, ref string) (string, error) {
	if s, ok := v[ref]; ok {
		return s, nil
	}
	return "", fmt.Errorf("%w: %s", ports.ErrNotFound, ref)
}

var testVault = vault{"env:BB_TOKEN": fixtureToken, "env:BB_HOOK": fixtureHook}

func cloudConfig() map[string]any {
	return map[string]any{"baseUrl": cloudBase, "workspace": "acme", "repo": "app", "jiraKey": "HOS", "webhookSecretRef": "env:BB_HOOK"}
}

func dcConfig() map[string]any {
	return map[string]any{"baseUrl": dcBase, "projectKey": "HOS", "repo": "app", "jiraKey": "HOS", "webhookSecretRef": "env:BB_HOOK"}
}

func httpClient(rt http.RoundTripper) *connectors.HTTPClient {
	return connectors.NewHTTPClient(connectors.HTTPOptions{
		Transport:     rt,
		RatePerSecond: -1,
		Clock:         clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
	})
}

func newAdapterWith(t testing.TB, kind string, cfg map[string]any, rt http.RoundTripper, opts ...bitbucket.Option) *bitbucket.Adapter {
	t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a, err := bitbucket.New(connectors.Spec{
		ID: "c-" + kind, ProjectID: "p-hos", Kind: kind, Name: kind, Config: raw,
		Secret: connectors.NewSecret(fixtureToken), HTTP: httpClient(rt),
	}, testVault, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func newAdapter(t testing.TB, kind string, rt http.RoundTripper, opts ...bitbucket.Option) *bitbucket.Adapter {
	t.Helper()
	cfg := cloudConfig()
	if kind == kindDC {
		cfg = dcConfig()
	}
	return newAdapterWith(t, kind, cfg, rt, opts...)
}

// host is a fake host plus the model behind it.
type host struct {
	*model
	h http.Handler
}

func newHost(kind string) host {
	m := newModel()
	if kind == kindDC {
		return host{m, fakeDC{m}}
	}
	return host{m, fakeCloud{m}}
}

// live returns an adapter on a fresh fake host and the capture of its traffic.
func live(t testing.TB, kind string, opts ...bitbucket.Option) (*bitbucket.Adapter, host, *capture) {
	t.Helper()
	h := newHost(kind)
	c := &capture{next: handlerTransport{h.h}}
	return newAdapter(t, kind, c, opts...), h, c
}

// recorded returns an adapter whose traffic replays the cassette name. With
// QA_VCR_RECORD=1 the cassette is recorded again from the fake host; the same
// harness records against the vendor when given a real transport.
func recorded(t *testing.T, kind, name string, opts ...bitbucket.Option) (*bitbucket.Adapter, *capture) {
	t.Helper()
	h := newHost(kind)
	cas := testutil.New(t, name, testutil.WithDir("testdata"),
		testutil.WithSecrets(fixtureToken, fixtureHook), testutil.WithRealTransport(handlerTransport{h.h}))
	c := &capture{next: cas.Transport()}
	return newAdapter(t, kind, c, opts...), c
}

var allKinds = []string{kindCloud, kindDC}
