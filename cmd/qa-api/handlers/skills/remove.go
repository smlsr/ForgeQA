package skills

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

type referencedBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Counts  Refs   `json:"counts"`
}

// remove answers DELETE /v1/skills/{skillKey}. Only imported or learned skills
// can be deleted, and only while no run case, test asset or project pin
// references them. A bundled skill is 409 bundled: deprecate it instead.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	key := chi.URLParam(r, "skillKey")
	rows, err := s.Store.CatalogRows(r.Context(), projectID, key)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return httpx.NotFound("skill not found")
	}
	owner := rows[0].ProjectID
	for _, row := range rows {
		if row.Origin == OriginBundled {
			return respond(w, http.StatusConflict, conflictBody{Code: CodeBundled, Message: "bundled skills cannot be deleted; deprecate with PATCH maturity"})
		}
		if row.ProjectID != owner {
			owner = ""
		}
	}
	if owner == "" && !isPlatformAdmin(r) {
		return httpx.Forbidden("platform_admin role required to delete a platform skill")
	}
	refs, err := s.Store.References(r.Context(), key)
	if err != nil {
		return err
	}
	if refs.Total() > 0 {
		return respond(w, http.StatusConflict, referencedBody{Code: CodeReferenced, Message: "skill " + key + " is still referenced", Counts: refs})
	}
	if err := s.Store.DeleteImported(r.Context(), owner, key); err != nil {
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound("skill not found")
		}
		return err
	}
	latestRow, _ := latest(rows)
	if err := s.publish(r, projectID, key, ActionDelete, latestRow.Version); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
