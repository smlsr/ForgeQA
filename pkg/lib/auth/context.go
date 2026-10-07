package auth

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

type ctxKey int

const (
	claimsKey ctxKey = iota
	projectKey
)

// WithClaims returns ctx carrying claims. Bearer calls it; tests use it to
// reach a handler without a token.
func WithClaims(ctx context.Context, claims common.Claims) context.Context {
	return context.WithValue(ctx, claimsKey, claims)
}

// ClaimsFrom returns the claims Bearer stored on ctx.
func ClaimsFrom(ctx context.Context) (common.Claims, bool) {
	claims, ok := ctx.Value(claimsKey).(common.Claims)
	return claims, ok
}

// WithProject returns ctx carrying the project id Project verified.
func WithProject(ctx context.Context, projectID string) context.Context {
	return context.WithValue(ctx, projectKey, projectID)
}

// ProjectFrom returns the project id Project verified for this request, or ""
// on a route that is not project scoped.
func ProjectFrom(ctx context.Context) string {
	id, _ := ctx.Value(projectKey).(string)
	return id
}
