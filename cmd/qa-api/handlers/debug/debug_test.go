package debug

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func claimsWith(roles ...common.Role) func(context.Context) (common.Claims, bool) {
	return func(context.Context) (common.Claims, bool) {
		return common.Claims{TenantID: "t1", Subject: "u1", Roles: roles}, true
	}
}

func noClaims(context.Context) (common.Claims, bool) { return common.Claims{}, false }

func newRouter(env string, pub bus.Publisher, claims func(context.Context) (common.Claims, bool)) http.Handler {
	r := chi.NewRouter()
	Mount(r, Config{Env: env, Publisher: pub, Claims: claims})
	return r
}

func publish(h http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, PublishPath, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const runStartedBody = `{"type":"com.forgeqa.run.started","data":{"runId":"r1","projectId":"p1","ticketRef":"FQA-1","pass":"A","mode":"server","phase":"intake"}}`

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body %q: %v", rec.Body.String(), err)
	}
	return body["code"]
}

func TestDebug_AC1_PublishesRunStartedToASubscriber(t *testing.T) {
	fb := bus.NewFakeBus("qa-api")
	var got []bus.CloudEvent
	if err := fb.Subscribe("test-subscriber", bus.TypeRunStarted, func(_ context.Context, e bus.CloudEvent) error {
		got = append(got, e)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rec := publish(newRouter("dev", fb, claimsWith(common.RolePlatformAdmin)), runStartedBody)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if len(got) != 1 {
		t.Fatalf("subscriber received %d events, want 1", len(got))
	}
	e := got[0]
	if e.SpecVersion != "1.0" || e.Source != "forge-qa/qa-api" || e.Type != bus.TypeRunStarted {
		t.Fatalf("envelope = %+v", e)
	}
	for _, k := range []string{"runId", "projectId", "ticketRef", "pass", "mode", "phase"} {
		if _, ok := e.Data[k]; !ok {
			t.Errorf("data lacks %q: %v", k, e.Data)
		}
	}
	if len(e.Data) != 6 {
		t.Errorf("data = %v, want exactly the six keys", e.Data)
	}
}

func TestDebug_RouteExistsOnlyInDev(t *testing.T) {
	for _, env := range []string{"", "prod", "test", "DEV"} {
		rec := publish(newRouter(env, bus.NewFakeBus("qa-api"), claimsWith(common.RolePlatformAdmin)), runStartedBody)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("QA_ENV=%q: status = %d, want the route to be absent", env, rec.Code)
		}
	}
}

func TestDebug_RequiresPlatformAdmin(t *testing.T) {
	fb := bus.NewFakeBus("qa-api")
	rec := publish(newRouter("dev", fb, noClaims), runStartedBody)
	if rec.Code != http.StatusUnauthorized || errCode(t, rec) != "unauthorized" {
		t.Errorf("no claims: %d %s", rec.Code, rec.Body)
	}
	for _, role := range []common.Role{common.RoleTenantAdmin, common.RoleProjectAdmin, common.RoleQa, common.RoleApprover, common.RoleViewer} {
		rec := publish(newRouter("dev", fb, claimsWith(role)), runStartedBody)
		if rec.Code != http.StatusForbidden || errCode(t, rec) != "forbidden" {
			t.Errorf("role %s: %d %s", role, rec.Code, rec.Body)
		}
	}
	if n := len(fb.Events()); n != 0 {
		t.Errorf("a refused caller published %d events", n)
	}
}

func TestDebug_RefusalsAreBadRequests(t *testing.T) {
	cases := map[string]struct{ body, code string }{
		"not json":      {`nope`, "invalid_body"},
		"unknown field": {`{"type":"com.forgeqa.run.started","data":{},"extra":1}`, "invalid_body"},
		"unknown type":  {`{"type":"com.forgeqa.made.up","data":{}}`, "unknown_type"},
		"forbidden key": {`{"type":"com.forgeqa.run.started","data":{"runId":"r","projectId":"p","ticketRef":"t","pass":"A","mode":"m","phase":"p","authorization":"x"}}`, "forbidden_key"},
		"missing key":   {`{"type":"com.forgeqa.run.started","data":{"runId":"r"}}`, "missing_key"},
		"no subject":    {`{"type":"com.forgeqa.run.started","data":{"runId":"","projectId":"","ticketRef":"t","pass":"A","mode":"m","phase":"p"}}`, "missing_subject"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fb := bus.NewFakeBus("qa-api")
			rec := publish(newRouter("dev", fb, claimsWith(common.RolePlatformAdmin)), tc.body)
			if rec.Code != http.StatusBadRequest || errCode(t, rec) != tc.code {
				t.Fatalf("%d %s, want 400 %s", rec.Code, rec.Body, tc.code)
			}
			if len(fb.Events()) != 0 {
				t.Fatal("a refused request published an event")
			}
		})
	}
}

type failingPublisher struct{ err error }

func (f failingPublisher) Publish(context.Context, bus.Event) error { return f.err }

func TestDebug_BrokerFailureIsBadGatewayWithoutDetail(t *testing.T) {
	pub := failingPublisher{err: errors.New("dial tcp 10.0.0.7:50001: refused")}
	rec := publish(newRouter("dev", pub, claimsWith(common.RolePlatformAdmin)), runStartedBody)
	if rec.Code != http.StatusBadGateway || errCode(t, rec) != "bus_unavailable" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.7") {
		t.Errorf("body leaks the transport error: %s", rec.Body)
	}
}
