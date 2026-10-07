package openapi

import (
	"bufio"
	_ "embed" // embeds unmounted.txt
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/api/openapi/merge"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

// Coverage is what Check compares.
type Coverage struct {
	// Routers are the Chi routers whose registered routes must be documented.
	Routers []chi.Routes
	// Doc is the merged OpenAPI document.
	Doc map[string]any
	// Rules is the role table (auth.Routes).
	Rules auth.Rules
	// Unmounted lists "METHOD /path" operations that the OpenAPI files describe
	// and no handler implements yet.
	Unmounted []string
}

var paramRe = regexp.MustCompile(`\{[^}]*\}`)

// key normalises a route so that {projectId} and {id} compare equal.
func key(method, pattern string) string {
	pattern = strings.TrimSuffix(pattern, "/")
	if pattern == "" {
		pattern = "/"
	}
	return strings.ToUpper(method) + " " + paramRe.ReplaceAllString(pattern, "{}")
}

// Check returns one line per offender, sorted, empty when everything agrees:
//
//   - a registered route that the OpenAPI document does not describe;
//   - a registered /v1 route without a line in the role table;
//   - a line of the role table that the OpenAPI document does not describe;
//   - an OpenAPI operation that is neither registered, nor in the role table,
//     nor listed as unmounted;
//   - an unmounted entry that is registered, has a role line or is not in the
//     OpenAPI document any more.
func Check(c Coverage) []string {
	documented := map[string]bool{}
	for _, op := range merge.Operations(c.Doc) {
		documented[key(op.Method, op.Path)] = true
	}

	registered := map[string]string{}
	for _, r := range c.Routers {
		_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			registered[key(method, route)] = strings.ToUpper(method) + " " + strings.TrimSuffix(route, "/")
			return nil
		})
	}
	ruled := map[string]string{}
	for _, rule := range c.Rules {
		ruled[key(rule.Method, rule.Pattern)] = rule.Method + " " + rule.Pattern
	}
	unmounted := map[string]string{}
	for _, entry := range c.Unmounted {
		method, path, _ := strings.Cut(entry, " ")
		unmounted[key(method, path)] = entry
	}

	var out []string
	for k, name := range registered {
		if !documented[k] {
			out = append(out, fmt.Sprintf("%s: registered but missing from the merged OpenAPI document", name))
		}
		if _, path, _ := strings.Cut(k, " "); strings.HasPrefix(path, "/v1/") {
			if _, ok := ruled[k]; !ok {
				out = append(out, fmt.Sprintf("%s: registered but missing from pkg/lib/auth/routes.go", name))
			}
		}
	}
	for k, name := range ruled {
		if !documented[k] {
			out = append(out, fmt.Sprintf("%s: in pkg/lib/auth/routes.go but missing from the merged OpenAPI document", name))
		}
	}
	for _, op := range merge.Operations(c.Doc) {
		k := key(op.Method, op.Path)
		_, isRegistered := registered[k]
		_, isRuled := ruled[k]
		_, isUnmounted := unmounted[k]
		name := op.Method + " " + op.Path
		switch {
		case isUnmounted && (isRegistered || isRuled):
			out = append(out, fmt.Sprintf("%s: listed in unmounted.txt but implemented; remove the line", name))
		case !isUnmounted && !isRegistered && !isRuled:
			out = append(out, fmt.Sprintf("%s: in the OpenAPI document but not registered on the router", name))
		}
	}
	for k, entry := range unmounted {
		if !documented[k] {
			out = append(out, fmt.Sprintf("%s: listed in unmounted.txt but not in the OpenAPI document; remove the line", entry))
		}
	}
	sort.Strings(out)
	return out
}

//go:embed unmounted.txt
var unmountedFile string

// Unmounted returns the operations listed in unmounted.txt: the OpenAPI files
// describe them, no handler implements them yet. The ticket that mounts a
// route removes its line.
func Unmounted() []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(unmountedFile))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}
