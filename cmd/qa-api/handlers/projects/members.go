package projects

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

type memberBody struct {
	Subject string `json:"subject"`
	Role    string `json:"role"`
}

func (h *handlers) listMembers(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, next, err := h.svc.ListMembers(r.Context(), claims, chi.URLParam(r, "projectId"), projects.Page{Limit: limit, Cursor: cursor})
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h *handlers) addMember(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	var in memberBody
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	m, err := h.svc.AddMember(r.Context(), claims, chi.URLParam(r, "projectId"), in.Subject, in.Role)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusCreated, m)
}

func (h *handlers) removeMember(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	if err := h.svc.RemoveMember(r.Context(), claims, chi.URLParam(r, "projectId"), chi.URLParam(r, "subject")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
