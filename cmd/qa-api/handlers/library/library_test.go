package library_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	libraryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func TestLibrary_AC1_listSeededAssetBySkill(t *testing.T) {
	g := newRig(t)
	// Only the P-014 asset carries the gotest-unit skill and the approved
	// state; the orders asset has the same skill but is a k6 candidate.
	got := decode[page](t, g.qaGet("/v1/library?skill=gotest-unit&kind=test"), http.StatusOK)
	if len(got.Items) != 1 || got.NextCursor != nil {
		t.Fatalf("items = %v, next = %v, want exactly the seeded asset", ids(got.Items), got.NextCursor)
	}
	it := got.Items[0]
	if it.ID != seededID || it.Path != "fixtures/qa/go-service/service_test.go" || it.Name != "TestService_AC1_OrderIsStored" {
		t.Errorf("item identity = %+v", it)
	}
	if it.Approval != common.AssetApprovalApproved || it.SkillKey != "gotest-unit" || it.Kind != common.AssetKindTest || !it.Reusable {
		t.Errorf("item state = %+v", it)
	}
	if it.Provenance.RunID != "run-1" || it.Provenance.TicketRef != "FQA-1" || it.Provenance.StepsRev != 1 {
		t.Errorf("provenance = %+v, want runId run-1", it.Provenance)
	}
	if it.Provenance.Fingerprint != "" {
		t.Errorf("the list carries a provenance summary without the fingerprint, got %q", it.Provenance.Fingerprint)
	}
	if it.Stats.Uses != 3 || it.Stats.Passes != 3 || it.Stats.LastUsedAt == nil {
		t.Errorf("stats = %+v", it.Stats)
	}
	if it.LatestVersion != 1 {
		t.Errorf("latestVersion = %d, want 1", it.LatestVersion)
	}
}

func TestLibrary_AC1_listFiltersByAreaStatusAndKind(t *testing.T) {
	g := newRig(t)
	cases := []struct {
		query string
		want  []string
	}{
		{"", []string{seededID, ordersID, retentionI}},
		{"?area=services/orders", []string{ordersID}},
		{"?area=redis", []string{retentionI}},
		{"?status=candidate", []string{ordersID, retentionI}},
		{"?status=approved", []string{seededID}},
		{"?status=retired", nil},
		{"?kind=k6", []string{ordersID}},
		{"?skill=redis-inject", []string{retentionI}},
		{"?skill=gotest-unit&status=candidate", []string{ordersID}},
	}
	for _, c := range cases {
		got := decode[page](t, g.qaGet("/v1/library"+c.query), http.StatusOK)
		if !slices.Equal(ids(got.Items), append([]string{}, c.want...)) && !(len(got.Items) == 0 && len(c.want) == 0) {
			t.Errorf("GET /v1/library%s = %v, want %v", c.query, ids(got.Items), c.want)
		}
	}
}

func TestLibrary_AC1_retiredAssetsListOnlyWhenAskedFor(t *testing.T) {
	g := newRig(t)
	if rec := g.approverPost("/v1/library/"+ordersID+"/approve", `{"approval":"retired","reason":"duplicate of the seeded test"}`); rec.Code != http.StatusOK {
		t.Fatalf("retire: %d %s", rec.Code, rec.Body.String())
	}
	if got := decode[page](t, g.qaGet("/v1/library"), http.StatusOK); slices.Contains(ids(got.Items), ordersID) {
		t.Errorf("the default list holds the retired asset: %v", ids(got.Items))
	}
	got := decode[page](t, g.qaGet("/v1/library?status=retired"), http.StatusOK)
	if len(got.Items) != 1 || got.Items[0].ID != ordersID || got.Items[0].Reusable {
		t.Errorf("status=retired = %+v", got.Items)
	}
}

func TestLibrary_AC1_listPaginatesWithAnOpaqueCursor(t *testing.T) {
	g := newRig(t)
	var seen []string
	target := "/v1/library?limit=2"
	for pages := 0; pages < 5; pages++ {
		got := decode[page](t, g.qaGet(target), http.StatusOK)
		if len(got.Items) > 2 {
			t.Fatalf("page has %d items, limit 2", len(got.Items))
		}
		seen = append(seen, ids(got.Items)...)
		if got.NextCursor == nil {
			break
		}
		target = "/v1/library?limit=2&cursor=" + *got.NextCursor
	}
	if want := []string{seededID, ordersID, retentionI}; !slices.Equal(seen, want) {
		t.Errorf("pages walked = %v, want %v", seen, want)
	}
	wantError(t, g.qaGet("/v1/library?cursor=not-a-cursor"), http.StatusBadRequest, "bad_request")
	wantError(t, g.qaGet("/v1/library?limit=0"), http.StatusBadRequest, "bad_request")
	wantError(t, g.qaGet("/v1/library?status=weird"), http.StatusBadRequest, "bad_request")
	wantError(t, g.qaGet("/v1/library?kind=weird"), http.StatusBadRequest, "bad_request")
}

func TestLibrary_AC1_getReturnsTheFullProvenanceAndVersions(t *testing.T) {
	g := newRig(t)
	got := decode[libraryapi.Detail](t, g.qaGet("/v1/library/"+retentionI), http.StatusOK)
	if got.ID != retentionI || got.LatestVersion != 2 {
		t.Fatalf("detail = %+v", got.Item)
	}
	p := got.Provenance
	if p.RunID != "run-2" || p.TicketRef != "FQA-100" || p.StepsRev != 3 || !slices.Equal(p.ACIDs, []string{"AC-1"}) || p.Fingerprint != "fp-retention-2" {
		t.Errorf("provenance = %+v", p)
	}
	if len(got.Versions) != 2 || got.Versions[0].Version != 1 || got.Versions[1].Version != 2 || got.Versions[1].Supersedes != got.Versions[0].ID {
		t.Errorf("versions = %+v", got.Versions)
	}
}

func TestLibrary_AC1_versionsListTheHistoryOldestFirst(t *testing.T) {
	g := newRig(t)
	got := decode[struct {
		Items      []libraryapi.VersionItem `json:"items"`
		NextCursor *string                  `json:"nextCursor"`
	}](t, g.qaGet("/v1/library/"+retentionI+"/versions"), http.StatusOK)
	if len(got.Items) != 2 || got.NextCursor != nil {
		t.Fatalf("versions = %+v", got)
	}
	if got.Items[0].Version != 1 || got.Items[1].Version != 2 || got.Items[1].Fingerprint == "" || got.Items[1].CreatedAt.IsZero() {
		t.Errorf("versions = %+v", got.Items)
	}
}

func TestLibrary_AC2_anotherTenantGets404(t *testing.T) {
	g := newRig(t)
	rec := g.do(http.MethodGet, "/v1/library", "", as(authtest.TokenT2QA), project(authtest.ProjectHOS))
	wantError(t, rec, http.StatusNotFound, "not_found")
	if strings.Contains(rec.Body.String(), "p-hos") || strings.Contains(rec.Body.String(), seededID) {
		t.Errorf("the 404 names what it hides: %s", rec.Body.String())
	}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/library/" + seededID, ""},
		{http.MethodGet, "/v1/library/" + seededID + "/versions", ""},
		{http.MethodPost, "/v1/library/search", `{"acText":"orders"}`},
		{http.MethodPost, "/v1/library/" + seededID + "/approve", `{"approval":"approved"}`},
	} {
		wantError(t, g.do(c.method, c.path, c.body, as(authtest.TokenT2QA), project(authtest.ProjectHOS)), http.StatusNotFound, "not_found")
	}
}

func TestLibrary_AC2_aViewerCannotApprove(t *testing.T) {
	g := newRig(t)
	rec := g.do(http.MethodPost, "/v1/library/"+ordersID+"/approve", `{"approval":"approved"}`, as(authtest.TokenT1Viewer), project(authtest.ProjectHOS))
	wantError(t, rec, http.StatusForbidden, "forbidden")
	// a QA user runs steps but does not decide approvals either
	rec = g.do(http.MethodPost, "/v1/library/"+ordersID+"/approve", `{"approval":"approved"}`, as(authtest.TokenT1QA), project(authtest.ProjectHOS))
	wantError(t, rec, http.StatusForbidden, "forbidden")
	if len(g.audit.all()) != 0 || len(g.bus.Events()) != 0 {
		t.Errorf("a refused call left %d audit rows and %d events", len(g.audit.all()), len(g.bus.Events()))
	}
	// the viewer still reads
	if rec := g.do(http.MethodGet, "/v1/library", "", as(authtest.TokenT1Viewer), project(authtest.ProjectHOS)); rec.Code != http.StatusOK {
		t.Errorf("viewer GET /v1/library = %d", rec.Code)
	}
}

func TestLibrary_AC2_anAssetOfAnotherProjectIsNotFound(t *testing.T) {
	g := newRig(t)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/library/" + loomID, ""},
		{http.MethodGet, "/v1/library/" + loomID + "/versions", ""},
		{http.MethodPost, "/v1/library/" + loomID + "/approve", `{"approval":"retired","reason":"x"}`},
		{http.MethodGet, "/v1/library/01JNOSUCHASSET", ""},
	} {
		rec := g.do(c.method, c.path, c.body, as(authtest.TokenT1Approver), project(authtest.ProjectHOS))
		wantError(t, rec, http.StatusNotFound, "not_found")
	}
	if len(g.audit.all()) != 0 {
		t.Errorf("a cross-project decision was audited: %v", g.audit.all())
	}
	// the other project's asset is listed in its own project and never in p-hos
	list := decode[page](t, g.qaGet("/v1/library"), http.StatusOK)
	if slices.Contains(ids(list.Items), loomID) {
		t.Errorf("p-hos lists a p-loom asset: %v", ids(list.Items))
	}
	own := decode[page](t, g.do(http.MethodGet, "/v1/library", "", as(authtest.TokenT1Loom), project(authtest.ProjectLoom)), http.StatusOK)
	if !slices.Equal(ids(own.Items), []string{loomID}) {
		t.Errorf("p-loom lists %v", ids(own.Items))
	}
}

func TestLibrary_AC2_aProjectIsRequired(t *testing.T) {
	g := newRig(t)
	wantError(t, g.do(http.MethodGet, "/v1/library", "", as(authtest.TokenT1QA)), http.StatusBadRequest, "bad_request")
	wantError(t, g.do(http.MethodGet, "/v1/library", ""), http.StatusUnauthorized, "unauthorized")
}

func TestLibrary_AC3_anAcFilterWithNoMatchIsAnEmptyPage(t *testing.T) {
	g := newRig(t)
	rec := g.qaGet("/v1/library?ac=AC-404")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"items":[],"nextCursor":null}` {
		t.Errorf("body = %s, want {\"items\":[],\"nextCursor\":null}", got)
	}
}

func TestLibrary_AC3_anAcFilterKeepsTheAssetsThatProveIt(t *testing.T) {
	g := newRig(t)
	got := decode[page](t, g.qaGet("/v1/library?ac=AC-1"), http.StatusOK)
	if !slices.Equal(ids(got.Items), []string{retentionI}) {
		t.Errorf("ac=AC-1 = %v, want only the retention asset", ids(got.Items))
	}
	// AC-1 is also in the seeded asset's name, not its provenance: the filter reads provenance only
	got = decode[page](t, g.qaGet("/v1/library?ac=AC-1&skill=gotest-unit"), http.StatusOK)
	if len(got.Items) != 0 {
		t.Errorf("ac=AC-1&skill=gotest-unit = %v, want none", ids(got.Items))
	}
}

func TestLibrary_AC4_searchRanksByScoreWithTheMockEmbedder(t *testing.T) {
	g := newRig(t)
	rec := g.do(http.MethodPost, "/v1/library/search", `{"acText":"retention trims entries older than 30 days"}`, as(authtest.TokenT1QA), project(authtest.ProjectHOS))
	got := decode[searchPage](t, rec, http.StatusOK)
	if want := []string{retentionI, ordersID, seededID}; !slices.Equal(searchIDs(got.Items), want) {
		t.Fatalf("order = %v, want %v", searchIDs(got.Items), want)
	}
	for i, it := range got.Items {
		if it.Method != "embedding" {
			t.Errorf("item %d method = %q, want embedding", i, it.Method)
		}
		if i > 0 && it.Score >= got.Items[i-1].Score {
			t.Errorf("scores not strictly descending: %v then %v", got.Items[i-1].Score, it.Score)
		}
	}
	if top := got.Items[0]; top.Score < 0.99 || !slices.Equal(top.MatchedOn, []string{"acText"}) || top.Provenance.RunID != "run-2" {
		t.Errorf("top = %+v", top)
	}
	if last := got.Items[2]; last.Score != 0 || len(last.MatchedOn) != 0 {
		t.Errorf("an asset with nothing in common scores 0 and matches on nothing: %+v", last)
	}
	if g.embed.calls == 0 {
		t.Error("the embedder was not called")
	}
}

func TestLibrary_AC4_searchReportsAreaAndSkillInMatchedOn(t *testing.T) {
	g := newRig(t)
	body := `{"acText":"orders are listed","areas":["services"],"skillKey":"gotest-unit"}`
	got := decode[searchPage](t, g.do(http.MethodPost, "/v1/library/search", body, as(authtest.TokenT1QA), project(authtest.ProjectHOS)), http.StatusOK)
	if len(got.Items) != 1 || got.Items[0].ID != ordersID {
		t.Fatalf("items = %v, want the orders asset only", searchIDs(got.Items))
	}
	if want := []string{"acText", "area", "skill"}; !slices.Equal(got.Items[0].MatchedOn, want) {
		t.Errorf("matchedOn = %v, want %v", got.Items[0].MatchedOn, want)
	}
}

func TestLibrary_AC4_searchFallsBackToTrigramsWithoutEmbeddings(t *testing.T) {
	for name, opts := range map[string][]rigOption{
		"no model":     {withoutEmbedder()},
		"model failed": nil,
	} {
		t.Run(name, func(t *testing.T) {
			g := newRig(t, opts...)
			g.embed.fail = errors.New("qa-embed unavailable")
			rec := g.do(http.MethodPost, "/v1/library/search", `{"acText":"retention trims entries older than 30 days"}`, as(authtest.TokenT1QA), project(authtest.ProjectHOS))
			got := decode[searchPage](t, rec, http.StatusOK)
			if len(got.Items) == 0 || got.Items[0].ID != retentionI {
				t.Fatalf("items = %v, want the retention asset first", searchIDs(got.Items))
			}
			for i, it := range got.Items {
				if it.Method != "trigram" {
					t.Errorf("item %d method = %q, want trigram", i, it.Method)
				}
				if i > 0 && it.Score > got.Items[i-1].Score {
					t.Errorf("scores not descending at %d", i)
				}
			}
			if got.Items[0].Score <= 0 || !slices.Equal(got.Items[0].MatchedOn, []string{"acText"}) {
				t.Errorf("top = %+v", got.Items[0])
			}
		})
	}
}

func TestLibrary_AC4_searchValidatesTheBody(t *testing.T) {
	g := newRig(t)
	for _, c := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"acText":"   "}`, http.StatusUnprocessableEntity, "unprocessable"},
		{`{"areas":["a"]}`, http.StatusUnprocessableEntity, "unprocessable"},
		{`{"acText":"x","limit":101}`, http.StatusUnprocessableEntity, "unprocessable"},
		{`{"acText":"x","limit":-1}`, http.StatusUnprocessableEntity, "unprocessable"},
		{`{"acText":"x","bogus":1}`, http.StatusBadRequest, "bad_request"},
		{`not json`, http.StatusBadRequest, "bad_request"},
	} {
		wantError(t, g.do(http.MethodPost, "/v1/library/search", c.body, as(authtest.TokenT1QA), project(authtest.ProjectHOS)), c.status, c.code)
	}
}

func TestLibrary_AC4_searchIgnoresAProjectInTheBody(t *testing.T) {
	g := newRig(t)
	body := `{"acText":"loom","projectId":"p-loom"}`
	got := decode[searchPage](t, g.do(http.MethodPost, "/v1/library/search", body, as(authtest.TokenT1QA), project(authtest.ProjectHOS)), http.StatusOK)
	for _, it := range got.Items {
		if it.ID == loomID {
			t.Errorf("the body chose another project: %v", searchIDs(got.Items))
		}
	}
}

func TestLibrary_AC5_approveCandidateAuditsAndPublishes(t *testing.T) {
	g := newRig(t)
	rec := g.approverPost("/v1/library/"+ordersID+"/approve", `{"approval":"approved","reason":"reviewed by hand"}`)
	got := decode[libraryapi.Item](t, rec, http.StatusOK)
	if got.ID != ordersID || got.Approval != common.AssetApprovalApproved || !got.Reusable || got.LatestVersion != 1 {
		t.Fatalf("approved item = %+v", got)
	}
	rows := g.audit.all()
	if len(rows) != 1 || rows[0].Actor != "u-appr" || rows[0].Action != "library.asset.approve" || rows[0].ProjectID != authtest.ProjectHOS {
		t.Fatalf("audit rows = %+v", rows)
	}
	if rows[0].Payload["reason"] != "reviewed by hand" || rows[0].Payload["from"] != "candidate" || rows[0].Payload["to"] != "approved" {
		t.Errorf("audit payload = %v", rows[0].Payload)
	}
	events := g.bus.EventsOfType(bus.TypeAssetApproved)
	if len(events) != 1 {
		t.Fatalf("%d asset.approved events", len(events))
	}
	data := events[0].Data
	if data["assetId"] != ordersID || data["approval"] != "approved" || data["actor"] != "u-appr" || data["projectId"] != authtest.ProjectHOS {
		t.Errorf("event data = %v", data)
	}
	// the decision is stored: the list shows it
	list := decode[page](t, g.qaGet("/v1/library?status=approved&skill=gotest-unit"), http.StatusOK)
	if !slices.Contains(ids(list.Items), ordersID) {
		t.Errorf("approved list = %v", ids(list.Items))
	}
}

func TestLibrary_AC5_retireAndReinstateNeedAReason(t *testing.T) {
	g := newRig(t)
	path := "/v1/library/" + ordersID + "/approve"
	wantError(t, g.approverPost(path, `{"approval":"retired"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantError(t, g.approverPost(path, `{"approval":"retired","reason":"  "}`), http.StatusUnprocessableEntity, "unprocessable")

	retired := decode[libraryapi.Item](t, g.approverPost(path, `{"approval":"retired","reason":"flaky in CI"}`), http.StatusOK)
	if retired.Approval != common.AssetApprovalRetired || retired.Reusable {
		t.Fatalf("retired item = %+v", retired)
	}
	wantError(t, g.approverPost(path, `{"approval":"approved"}`), http.StatusConflict, "conflict")
	wantError(t, g.approverPost(path, `{"approval":"candidate"}`), http.StatusUnprocessableEntity, "unprocessable")

	back := decode[libraryapi.Item](t, g.approverPost(path, `{"approval":"candidate","reason":"fixed upstream"}`), http.StatusOK)
	if back.Approval != common.AssetApprovalCandidate || !back.Reusable {
		t.Fatalf("reinstated item = %+v", back)
	}
	var actions []string
	for _, r := range g.audit.all() {
		actions = append(actions, r.Action)
	}
	if want := []string{"library.asset.retire", "library.asset.reinstate"}; !slices.Equal(actions, want) {
		t.Errorf("audit actions = %v, want %v", actions, want)
	}
	if n := len(g.bus.EventsOfType(bus.TypeAssetApproved)); n != 2 {
		t.Errorf("%d asset.approved events, want 2", n)
	}
}

func TestLibrary_AC5_approveRejectsABadBody(t *testing.T) {
	g := newRig(t)
	path := "/v1/library/" + ordersID + "/approve"
	wantError(t, g.approverPost(path, `{"approval":"promoted"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantError(t, g.approverPost(path, `{"reason":"x"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantError(t, g.approverPost(path, `{"approval":"approved","extra":true}`), http.StatusBadRequest, "bad_request")
	wantError(t, g.approverPost(path, ``), http.StatusBadRequest, "bad_request")
	// a candidate cannot be reinstated: it was never retired
	wantError(t, g.approverPost(path, `{"approval":"candidate","reason":"x"}`), http.StatusConflict, "conflict")
	if len(g.audit.all()) != 0 {
		t.Errorf("refused decisions were audited: %v", g.audit.all())
	}
}

func TestLibrary_AC5_approvingAnApprovedAssetChangesNothing(t *testing.T) {
	g := newRig(t)
	got := decode[libraryapi.Item](t, g.approverPost("/v1/library/"+seededID+"/approve", `{"approval":"approved"}`), http.StatusOK)
	if got.Approval != common.AssetApprovalApproved {
		t.Fatalf("item = %+v", got)
	}
	if len(g.audit.all()) != 0 || len(g.bus.Events()) != 0 {
		t.Errorf("a no-op decision left %d audit rows and %d events", len(g.audit.all()), len(g.bus.Events()))
	}
}

func TestLibrary_AC5_projectAdminAndTenantAdminMayDecide(t *testing.T) {
	g := newRig(t)
	rec := g.do(http.MethodPost, "/v1/library/"+ordersID+"/approve", `{"approval":"approved"}`, as(authtest.TokenT1Admin), project(authtest.ProjectHOS))
	if got := decode[libraryapi.Item](t, rec, http.StatusOK); got.Approval != common.AssetApprovalApproved {
		t.Errorf("item = %+v", got)
	}
	if rows := g.audit.all(); len(rows) != 1 || rows[0].Actor != "u-admin" {
		t.Errorf("audit rows = %+v", rows)
	}
}

func TestLibrary_AC5_everyRouteHasARoleRule(t *testing.T) {
	g := newRig(t)
	var routes []string
	err := chi.Walk(g.h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		rule, ok := auth.Routes.Lookup(method, route)
		if !ok {
			t.Errorf("%s %s has no line in auth.Routes", method, route)
		}
		if !rule.Project {
			t.Errorf("%s %s is not project scoped", method, route)
		}
		routes = append(routes, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET " + libraryapi.ListPath, "GET " + libraryapi.AssetPath, "POST " + libraryapi.SearchPath,
		"POST " + libraryapi.ApprovePath, "GET " + libraryapi.VersionsPath,
	}
	slices.Sort(routes)
	slices.Sort(want)
	if !slices.Equal(routes, want) {
		t.Errorf("routes = %v, want %v", routes, want)
	}
	if rule, _ := auth.Routes.Lookup(http.MethodPost, libraryapi.ApprovePath); !rule.Allows([]common.Role{common.RoleApprover}) ||
		!rule.Allows([]common.Role{common.RoleProjectAdmin}) || rule.Allows([]common.Role{common.RoleViewer}) {
		t.Errorf("approve roles = %v", rule.Roles)
	}
}

func TestLibrary_AC5_mountNeedsBothCollaborators(t *testing.T) {
	g := newRig(t)
	for name, cfg := range map[string]libraryapi.Config{
		"empty":     {},
		"no engine": {Store: g.store},
	} {
		r := chi.NewRouter()
		libraryapi.Mount(r, cfg)
		if len(r.Routes()) != 0 {
			t.Errorf("%s: mounted %d routes", name, len(r.Routes()))
		}
	}
}

func searchIDs(items []libraryapi.SearchItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}
