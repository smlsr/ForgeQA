package main

import (
	"net/http"
	"testing"
)

func TestRouter_WorkAndDashboardRoutesNeedADatabase(t *testing.T) {
	h := newAPIRouter(apiOptions(t))
	hdr := bearerHdr("tok-t1-qa")
	hdr["X-Forge-Project"] = "p-hos"
	for _, path := range []string{"/v1/queue/work", "/v1/dashboard"} {
		if rec := call(h, "GET", path, "", hdr); rec.Code != http.StatusNotFound {
			t.Errorf("%s without a database = %d, want 404 (unmounted)", path, rec.Code)
		}
	}
}
