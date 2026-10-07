package projects

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestProjects_AC6_MountWithoutADatabaseRegistersNothing(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, Config{})
	for _, path := range []string{PathProjects, "/v1/projects/p-hos", PathTenants, PathAudit} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 with no database", path, rec.Code)
		}
	}
}
