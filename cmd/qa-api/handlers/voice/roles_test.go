package voice

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// TestVoice_RolesFollowTheRouteTable mounts the routes behind auth.Require and
// the table in pkg/lib/auth/routes.go: readers read, qa writes scenarios and
// asks for routes, approvers promote, project admins edit the catalog.
func TestVoice_RolesFollowTheRouteTable(t *testing.T) {
	skills := fakes.NewSkills().Enable(testProject, common.SkillManifest{Key: SkillKey})
	var role common.Role
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := auth.WithClaims(req.Context(), common.Claims{TenantID: "t1", Subject: "u", Roles: []common.Role{role}})
			next.ServeHTTP(w, req.WithContext(auth.WithProject(ctx, testProject)))
		})
	})
	r.Group(func(g chi.Router) {
		g.Use(auth.Require(auth.Routes, nil))
		Mount(g, Config{Claims: auth.ClaimsFrom, Skills: skills, SeedFile: seedPath})
	})

	writes := []routeCall{
		{"POST", "/v1/voice/scenarios"}, {"PUT", "/v1/voice/scenarios/s1"}, {"DELETE", "/v1/voice/scenarios/s1"},
		{"POST", "/v1/voice/scenarios/s1/compile"}, {"POST", "/v1/voice/scenarios/s1/run"}, {"POST", "/v1/voice/route-requests"},
	}
	reads := []routeCall{
		{"GET", "/v1/voice/scenarios"}, {"GET", "/v1/voice/scenarios/s1"}, {"GET", "/v1/voice/scenarios/s1/replay"},
		{"GET", "/v1/voice/routes"}, {"GET", "/v1/voice/artifact-sources"},
	}
	approve := []routeCall{{"POST", "/v1/voice/scenarios/s1/promote"}}
	admin := []routeCall{{"POST", "/v1/voice/routes"}, {"PUT", "/v1/voice/routes/12345"}, {"POST", "/v1/voice/artifact-sources"}}

	allowed := map[common.Role][][]routeCall{
		common.RoleViewer:       {reads},
		common.RoleQa:           {reads, writes},
		common.RoleApprover:     {reads, approve},
		common.RoleProjectAdmin: {reads, writes, approve, admin},
	}
	if n := len(reads) + len(writes) + len(approve) + len(admin); n != len(everyRoute) {
		t.Fatalf("the table names %d routes, the package has %d", n, len(everyRoute))
	}
	for role = range allowed {
		for _, rc := range everyRoute {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(rc.method, rc.path, strings.NewReader("{}")))
			denied := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), `"forbidden"`)
			want := true
			for _, set := range allowed[role] {
				for _, a := range set {
					if a == rc {
						want = false
					}
				}
			}
			if denied != want {
				t.Errorf("%s %s %s: denied=%v want %v (%d %s)", role, rc.method, rc.path, denied, want, rec.Code, rec.Body)
			}
		}
	}
}
