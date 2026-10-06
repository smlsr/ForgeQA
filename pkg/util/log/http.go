package log

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// HeaderRequestID carries the request id in and out of the service.
const HeaderRequestID = "X-Request-ID"

const maxRequestIDLen = 64

// RequestLogger returns Chi-compatible middleware. For each request it takes
// req_id from the X-Request-ID header (or makes a ULID when the header is
// missing or not a short printable token), echoes it in the response, puts a
// logger carrying service, module and req_id into the request context, and
// writes one access line when the handler returns: method, path (no query
// string, which can carry tokens), status, bytes and duration_ms. Handlers
// add tenant_id and project_id later with WithReq.
func RequestLogger(l zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqID := r.Header.Get(HeaderRequestID)
			if !validRequestID(reqID) {
				reqID = ids.New()
			}
			w.Header().Set(HeaderRequestID, reqID)
			ctx := WithReq(WithCtx(r.Context(), l), reqID, "", "", "", "")
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r.WithContext(ctx))
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			lg := FromCtx(ctx)
			ev := lg.Info()
			if status >= http.StatusInternalServerError {
				ev = lg.Error()
			}
			ev.Str("method", r.Method).
				Str("path", r.URL.Path).
				Int("status", status).
				Int("bytes", ww.BytesWritten()).
				Dur("duration_ms", time.Since(start)).
				Msg("request")
		})
	}
}

func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}
