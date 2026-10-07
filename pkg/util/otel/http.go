package otel

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	spanHTTPServer = "http.server"
	routeUnmatched = "unmatched"
)

// HTTPMiddleware returns Chi middleware that gives every request a fresh span
// budget and one http.server span of module. The span carries http.route as
// the Chi route template (for example /v1/runs/{id}); a request that matched
// no route gets "unmatched", never the raw path. A trace context in the
// request headers is continued. The middleware also counts the request in
// forgeqa_http_requests_total and times it in forgeqa_http_request_ms, whether
// or not spans are enabled for module.
func HTTPMiddleware(module string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			ctx, span := startSpan(WithBudget(ctx), module, spanHTTPServer, trace.SpanKindServer, nil)
			defer span.End()

			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r.WithContext(ctx))

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			route := routeTemplate(r)
			span.SetAttributes(attribute.String(AttrHTTPRoute, route))
			if status >= http.StatusInternalServerError {
				span.SetStatus(codes.Error, "http_"+strconv.Itoa(status))
				span.SetAttributes(attribute.String(AttrErrorCode, "http_"+strconv.Itoa(status)))
			}
			Counter("forgeqa_http_requests_total").Add(ctx, 1, Labels{"http.route": route, "status_class": strconv.Itoa(status/100) + "xx"})
			Histogram("forgeqa_http_request_ms").Record(ctx, float64(time.Since(start).Microseconds())/1000, Labels{"http.route": route})
		})
	}
}

func routeTemplate(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if p := rc.RoutePattern(); p != "" {
			return p
		}
	}
	return routeUnmatched
}
