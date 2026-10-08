package openapi

import (
	_ "embed" // embeds the generated document and the pending list
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
)

// Paths served by Mount.
const (
	SpecPath = "/openapi.json"
	DocsPath = "/docs"
)

//go:embed openapi_gen.json
var generated []byte

// Generated returns the embedded merged document.
func Generated() []byte { return generated }

var (
	parseOnce sync.Once
	parsed    map[string]any
	parseErr  error
)

func document() (map[string]any, error) {
	parseOnce.Do(func() { parseErr = json.Unmarshal(generated, &parsed) })
	return parsed, parseErr
}

// MountPublic registers GET /openapi.json and GET /docs on r. Both answer
// without a token: the console, the CLI and partners read them before they
// have one.
func MountPublic(r chi.Router) {
	r.Get(SpecPath, serveSpec)
	r.Get(DocsPath, serveDocs)
}

// serveSpec answers with the merged document. Its servers entry is the origin
// the caller used, so "try it" calls go back to the same host.
func serveSpec(w http.ResponseWriter, req *http.Request) {
	doc, err := document()
	if err != nil {
		http.Error(w, `{"code":"internal","message":"openapi document is not readable"}`, http.StatusInternalServerError)
		return
	}
	out := make(map[string]any, len(doc))
	for k, v := range doc {
		out[k] = v
	}
	if origin := requestOrigin(req); origin != "" {
		out["servers"] = []any{map[string]any{"url": origin}}
	}
	body, err := json.Marshal(out)
	if err != nil {
		http.Error(w, `{"code":"internal","message":"openapi document is not encodable"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(body)
}

// requestOrigin is scheme://host of the request, or "" when the Host header is
// not a plain host[:port]. Only X-Forwarded-Proto is trusted for the scheme.
func requestOrigin(req *http.Request) string {
	host := req.Host
	if host == "" || strings.ContainsAny(host, " /\\?#@\r\n\t") {
		return ""
	}
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	}
	if fwd := strings.ToLower(strings.TrimSpace(strings.Split(req.Header.Get("X-Forwarded-Proto"), ",")[0])); fwd == "https" || fwd == "http" {
		scheme = fwd
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

const docsPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>FORGE-QA API reference</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
</head>
<body>
<redoc spec-url="/openapi.json"></redoc>
<script src="https://cdn.redoc.ly/redoc/v2.1.5/bundles/redoc.standalone.js"></script>
</body>
</html>
`

func serveDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(docsPage))
}
