package httpx

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Recoverer turns a panic in a handler into a 500 {"code":"internal",...}
// whose message names the request id and nothing else. The panic value and the
// stack go to the log at error level, with the fields of the request logger on
// the context, and never to the client. http.ErrAbortHandler is passed on, as
// net/http expects.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler { //nolint:errorlint // net/http compares the sentinel by identity
				panic(rec)
			}
			l := log.FromCtx(r.Context())
			l.Error().Str("panic", fmt.Sprint(rec)).Str("stack", string(debug.Stack())).Msg("panic_recovered")
			reqID := log.ReqFields(r.Context()).ReqID
			msg := "internal error"
			if reqID != "" {
				msg += " (req_id " + reqID + ")"
			}
			WriteError(w, http.StatusInternalServerError, CodeInternal, msg)
		}()
		next.ServeHTTP(w, r)
	})
}
