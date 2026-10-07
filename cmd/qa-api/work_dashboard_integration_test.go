//go:build integration

package main

import (
	"net/http"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
)

func TestRouter_WorkAndDashboardOverPostgres(t *testing.T) {
	env := dbtest.New(t)
	o := apiOptions(t)
	o.Unpacker = authtest.Unpacker(t)
	o.DB = env.DB
	h := newAPIRouter(o)

	hos := bearerHdr(authtest.TokenT1Viewer)
	hos["X-Forge-Project"] = authtest.ProjectHOS
	for path, key := range map[string]string{"/v1/queue/work": `"items":[]`, "/v1/dashboard": `"inFlight":0`} {
		rec := call(h, "GET", path, "", hos)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), key) {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}

	other := bearerHdr(authtest.TokenT2QA)
	other["X-Forge-Project"] = authtest.ProjectHOS
	for _, path := range []string{"/v1/queue/work", "/v1/dashboard"} {
		if rec := call(h, "GET", path, "", other); rec.Code != http.StatusNotFound {
			t.Errorf("%s as another tenant = %d, want 404", path, rec.Code)
		}
	}
	if rec := call(h, "GET", "/v1/queue/work?state=teleporting", "", hos); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), `"code":"invalid_state"`) {
		t.Errorf("teleporting = %d %s", rec.Code, rec.Body)
	}
}
