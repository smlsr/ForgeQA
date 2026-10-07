package projects

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

func (h *handlers) create(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	var in projects.CreateInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	p, err := h.svc.Create(r.Context(), claims, in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", PathProjects+"/"+p.ID)
	return httpx.WriteJSON(w, http.StatusCreated, p)
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, next, err := h.svc.List(r.Context(), claims, projects.Page{Limit: limit, Cursor: cursor})
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	p, err := h.svc.Get(r.Context(), claims, chi.URLParam(r, "projectId"))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	var in projects.UpdateInput
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	p, err := h.svc.Update(r.Context(), claims, chi.URLParam(r, "projectId"), in)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *handlers) archive(w http.ResponseWriter, r *http.Request) error {
	claims, err := claimsOf(r)
	if err != nil {
		return err
	}
	p, err := h.svc.Archive(r.Context(), claims, chi.URLParam(r, "projectId"))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, p)
}
