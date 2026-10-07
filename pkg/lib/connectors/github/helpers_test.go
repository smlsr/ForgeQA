package github_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/github"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const webhookKey = "fixture-webhook-signing-secret"

type rig struct {
	t      *testing.T
	clock  *clock.Fake
	fake   *fakeGitHub
	http   *connectors.HTTPClient
	shared *github.Shared
	logs   *bytes.Buffer
	ctx    context.Context
}

func newRig(t *testing.T) *rig {
	t.Helper()
	clk := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	r := &rig{t: t, clock: clk, fake: newFakeGitHub(t, clk), shared: github.NewShared(), logs: &bytes.Buffer{}}
	r.http = connectors.NewHTTPClient(connectors.HTTPOptions{Clock: clk, RatePerSecond: -1})
	lg := log.New("qa-worker", "connectors", log.WithOutput(r.logs), log.WithLevel(zerolog.DebugLevel))
	r.ctx = log.WithCtx(context.Background(), lg)
	return r
}

func (r *rig) config(mod func(*github.Config)) github.Config {
	c := github.Config{BaseURL: r.fake.url(), Owner: testOwner, Repo: testRepo}
	if mod != nil {
		mod(&c)
	}
	return c
}

func (r *rig) adapter(cfg github.Config, secret string) *github.Adapter {
	r.t.Helper()
	a, err := github.New(cfg, github.Options{
		HTTP: r.http, Clock: r.clock, Shared: r.shared,
		Secret: connectors.NewSecret(secret), WebhookSecret: connectors.NewSecret(webhookKey),
	})
	if err != nil {
		r.t.Fatalf("github.New: %v", err)
	}
	return a
}

func (r *rig) pat() *github.Adapter { return r.adapter(r.config(nil), testPAT) }

func (r *rig) app() *github.Adapter {
	cfg := r.config(func(c *github.Config) { c.Auth = github.AuthApp; c.AppID = testApp; c.InstallationID = testInst })
	return r.adapter(cfg, pkcs1PEM(testKey(r.t)))
}

func (r *rig) logText() string { return r.logs.String() }

func delivery(t testing.TB, event string, payload any, secret string) *http.Request {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/hooks/github", strings.NewReader(string(body)))
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-Hub-Signature-256", github.Sign(secret, body))
	return req
}

func commentPayload(number int, user, body string, isPR bool) map[string]any {
	issue := map[string]any{"number": number}
	if isPR {
		issue["pull_request"] = map[string]string{"url": "https://api.github.example/pulls/1"}
	}
	return map[string]any{
		"action":     "created",
		"issue":      issue,
		"comment":    map[string]any{"body": body, "user": map[string]string{"login": user}},
		"repository": map[string]string{"full_name": testOwner + "/" + testRepo},
		"sender":     map[string]string{"login": user},
	}
}
