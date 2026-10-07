package projects

import (
	"net/http"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// audit answers GET /v1/audit. A request that names a project (X-Forge-Project,
// already checked by auth.Project) sees that project's rows. Otherwise
// tenant_admin and platform_admin see the whole tenant and any other caller sees
// the rows of the projects they belong to.
func (h *handlers) audit(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	f := audit.Filter{
		Actor:     q.Get("actor"),
		Action:    q.Get("action"),
		ProjectID: auth.ProjectFrom(r.Context()),
		Limit:     limit,
		Cursor:    cursor,
	}
	if f.From, err = parseTime(q.Get("from"), "from"); err != nil {
		return err
	}
	if f.To, err = parseTime(q.Get("to"), "to"); err != nil {
		return err
	}
	switch {
	case f.ProjectID != "":
	case claims.HasRole(common.RoleTenantAdmin) || claims.HasRole(common.RolePlatformAdmin):
		f.TenantWide = true
	default:
		if f.ProjectIDs, err = h.svc.AccessibleProjectIDs(r.Context(), claims); err != nil {
			return err
		}
	}
	items, next, err := audit.List(r.Context(), h.db, claims, f)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func parseTime(raw, name string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, httpx.BadRequest(name + " must be an RFC 3339 time")
	}
	return t, nil
}
