package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func router(store Store) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/orders/{id}", func(w http.ResponseWriter, req *http.Request) {
		o, found, err := store.Get(req.Context(), chi.URLParam(req, "id"))
		switch {
		case err != nil:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "internal", "message": "store failed"})
		case !found:
			writeJSON(w, http.StatusNotFound, map[string]string{"code": "not_found", "message": "order not found"})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"id": o.ID, "item": o.Item, "cents": o.Cents, "totalCents": o.TotalCents})
		}
	})
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
