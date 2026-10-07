package projects

import (
	"net/http"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

// tenantIdempotency gives POST /v1/projects the replay behaviour of
// auth.Idempotency. That middleware scopes its store by project, and a project
// does not exist yet when one is created, so the tenant stands in for it while
// the middleware runs; the handler behind it sees the original request with no
// project.
func tenantIdempotency(store auth.IdempotencyStore) func(http.Handler) http.Handler {
	idem := auth.Idempotency(store)
	return func(next http.Handler) http.Handler {
		inner := idem(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithProject(r.Context(), "")))
		}))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := auth.ClaimsFrom(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			inner.ServeHTTP(w, r.WithContext(auth.WithProject(r.Context(), "tenant:"+claims.TenantID)))
		})
	}
}
