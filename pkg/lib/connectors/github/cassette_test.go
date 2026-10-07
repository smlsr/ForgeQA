package github_test

import (
	"bytes"
	"net/http"
	"net/url"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/github"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
)

// toStub sends requests for api.github.com to the in-process stub. It is the
// real transport behind a cassette in record mode (QA_VCR_RECORD=1), so the
// recorded exchange carries the public API host. Re-record against a live test
// repository by swapping it for http.DefaultTransport and real credentials.
type toStub struct{ target *url.URL }

func (t toStub) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = t.target.Scheme, t.target.Host
	return http.DefaultTransport.RoundTrip(r)
}

// The App flow recorded once and replayed: installation token, probe, a RISK
// check run created and then updated in place.
func TestGithub_AC5_CassetteReplayOfTheAppCheckRunFlow(t *testing.T) {
	s := newStub(t)
	target, _ := url.Parse(s.srv.URL)
	cas := testutil.New(t, "app_check_run", testutil.WithDir("testdata"), testutil.WithRealTransport(toStub{target}))

	pemKey, _ := fixtureKey(t)
	cfg := github.Config{Owner: testOwner, Repo: testRepo, AppID: testAppID, InstallationID: testInstall}
	hc := connectors.NewHTTPClient(connectors.HTTPOptions{Transport: cas.Transport(), Clock: s.clk, RatePerSecond: -1, MaxAttempts: 1})
	a, err := github.New(cfg, pemKey, github.Options{HTTP: hc, Clock: s.clk})
	if err != nil {
		t.Fatal(err)
	}
	ctx := newCtx(&bytes.Buffer{})

	if p, err := a.Probe(ctx); err != nil || !p.OK {
		t.Fatalf("probe = %+v, %v", p, err)
	}
	if err := a.SetStatus(ctx, headSHA, "forge-qa", "neutral", "https://qa.example/run/7", "RISK: 2 steps unverified"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetStatus(ctx, headSHA, "forge-qa", "success", "https://qa.example/run/7", "all steps passed"); err != nil {
		t.Fatal(err)
	}
	if a.InstallationTokenMints() != 1 {
		t.Errorf("mints = %d, want 1", a.InstallationTokenMints())
	}
	if cas.Recording() {
		if len(s.checks) != 1 {
			t.Errorf("recorded run left %d check runs on the stub, want 1", len(s.checks))
		}
	}
}
