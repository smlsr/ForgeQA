package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/tickets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

const ticketTokens = `{"tokens":[
 {"token":"tok-qa","tenantId":"t1","subject":"u-qa","roles":["qa"],"projectIds":["p-hos"]},
 {"token":"tok-viewer","tenantId":"t1","subject":"u-view","roles":["viewer"],"projectIds":["p-hos"]},
 {"token":"tok-loom","tenantId":"t1","subject":"u-loom","roles":["qa"],"projectIds":["p-loom"]}
]}`

const ticketMarkdown = "# T-1 — Retry\n## Why\nw\n## What\nx\n## Acceptance Criteria\n- [ ] AC-1: Given a, when b, then c.\n- [ ] AC-2: Given d, when e, then f.\n"

// ticketsChain mounts the tickets routes behind the same /v1 middleware chain
// as newAPIRouter, with a store, which newAPIRouter does not wire yet.
func ticketsChain(t *testing.T, store tickets.Store) http.Handler {
	t.Helper()
	unpacker, err := auth.NewStubUnpackerFromJSON([]byte(ticketTokens))
	if err != nil {
		t.Fatal(err)
	}
	dir, aud, idem := authtest.Directory(t), &auth.MemoryAuditor{}, &auth.MemoryIdempotencyStore{}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(unpacker))
		g.Use(auth.Project(dir, auth.Routes, aud))
		g.Use(auth.Require(auth.Routes, aud))
		g.Use(auth.Idempotency(idem))
		registerRoutes(g, routeDeps{Claims: auth.ClaimsFrom, Tickets: store})
	})
	return r
}

func ticketHdr(token, project string, extra ...string) map[string]string {
	h := map[string]string{"Authorization": "Bearer " + token, "Content-Type": "application/json"}
	if project != "" {
		h[auth.HeaderProject] = project
	}
	for i := 0; i+1 < len(extra); i += 2 {
		h[extra[i]] = extra[i+1]
	}
	return h
}

func TestTickets_AC6_routesAreRoleAndProjectScoped(t *testing.T) {
	store := tickets.NewMemoryStore(func() time.Time { return time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC) })
	h := ticketsChain(t, store)
	post := `{"source":"pasted","markdown":"` + strings.ReplaceAll(strings.ReplaceAll(ticketMarkdown, "\n", `\n`), `"`, `\"`) + `"}`

	if rec := call(h, "GET", "/v1/tickets", "", ticketHdr("tok-viewer", "p-hos")); rec.Code != http.StatusOK {
		t.Errorf("viewer list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "POST", "/v1/tickets", post, ticketHdr("tok-viewer", "p-hos")); rec.Code != http.StatusForbidden {
		t.Errorf("viewer create: %d", rec.Code)
	}
	if rec := call(h, "POST", "/v1/tickets", post, ticketHdr("tok-qa", "")); rec.Code != http.StatusBadRequest {
		t.Errorf("no project: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "GET", "/v1/tickets", "", ticketHdr("tok-loom", "p-hos")); rec.Code != http.StatusForbidden {
		t.Errorf("a token without the project: %d", rec.Code)
	}

	first := call(h, "POST", "/v1/tickets", post, ticketHdr("tok-qa", "p-hos", "Idempotency-Key", "k-1"))
	if first.Code != http.StatusCreated || !strings.Contains(first.Body.String(), `"ref":"LOCAL-1"`) {
		t.Fatalf("create: %d %s", first.Code, first.Body.String())
	}
	replay := call(h, "POST", "/v1/tickets", post, ticketHdr("tok-qa", "p-hos", "Idempotency-Key", "k-1"))
	if replay.Code != http.StatusCreated || replay.Body.String() != first.Body.String() {
		t.Errorf("same key and body replays the first response: %d %s", replay.Code, replay.Body.String())
	}
	if rec := call(h, "POST", "/v1/tickets", strings.Replace(post, "Retry", "Other", 1), ticketHdr("tok-qa", "p-hos", "Idempotency-Key", "k-1")); rec.Code != http.StatusConflict {
		t.Errorf("same key, different body: %d", rec.Code)
	}
	if list := call(h, "GET", "/v1/tickets", "", ticketHdr("tok-viewer", "p-hos")); strings.Count(list.Body.String(), `"ref"`) != 1 {
		t.Errorf("the replay created no second ticket: %s", list.Body.String())
	}
	if rec := call(h, "GET", "/v1/tickets/LOCAL-1", "", ticketHdr("tok-loom", "p-loom")); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Errorf("cross-project read: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "PUT", "/v1/tickets/LOCAL-1", `{"notes":"n"}`, ticketHdr("tok-viewer", "p-hos")); rec.Code != http.StatusForbidden {
		t.Errorf("viewer edit: %d", rec.Code)
	}
	if rec := call(h, "PUT", "/v1/tickets/LOCAL-1", `{"notes":"n"}`, ticketHdr("tok-qa", "p-hos")); rec.Code != http.StatusOK {
		t.Errorf("qa edit: %d %s", rec.Code, rec.Body.String())
	}
}

func TestTickets_AC6_newAPIRouterAnswers503UntilAStoreIsWired(t *testing.T) {
	o := apiOptions(t)
	h := newAPIRouter(o)
	rec := call(h, "GET", "/v1/tickets", "", map[string]string{"Authorization": "Bearer tok-t1-qa", auth.HeaderProject: "p-hos"})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "store_unavailable") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}
