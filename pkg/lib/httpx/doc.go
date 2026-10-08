// Package httpx holds the HTTP helpers every qa-api handler uses: the error
// body {"code","message"}, JSON responses, list pagination, request body
// decoding that ignores tenant and project fields, and the outermost
// middleware (Recoverer, CORS).
//
// A handler is written as an httpx.HandlerFunc that returns an error:
//
//	httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
//		run, err := store.Get(r.Context(), chi.URLParam(r, "id"))
//		if err != nil {
//			return httpx.NotFound("run not found")
//		}
//		return httpx.WriteJSON(w, http.StatusOK, run)
//	})
//
// An *Error is written as is; any other error becomes a generic 500 "internal"
// whose message never carries the cause. Authentication and authorization
// live in pkg/lib/auth, which uses this package for its error bodies.
package httpx
