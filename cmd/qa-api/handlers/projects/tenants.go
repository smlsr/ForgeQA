package projects

import (
	"net/http"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

func (h *handlers) listTenants(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	items, err := h.svc.ListTenants(r.Context(), claims)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, ""))
}

func (h *handlers) createTenant(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	var in projects.TenantInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	t, err := h.svc.CreateTenant(r.Context(), claims, in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", PathTenants+"/"+t.ID)
	return httpx.WriteJSON(w, http.StatusCreated, t)
}
