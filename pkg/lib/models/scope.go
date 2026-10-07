package models

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Scope is what a call is for. The ledger row and the route lookup need a
// project, and common.ModelRequest carries none, so the stage puts it on the
// context with WithScope. Empty fields fall back to the request-scoped log
// fields (pkg/util/log WithReq).
type Scope struct {
	ProjectID string
	RunID     string
	TicketRef string
	PRRef     string
	SkillKey  string
}

type scopeKey struct{}

// WithScope returns ctx carrying s.
func WithScope(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, s)
}

// ScopeFrom returns the scope on ctx, completed from the log fields.
func ScopeFrom(ctx context.Context) Scope {
	s, _ := ctx.Value(scopeKey{}).(Scope)
	f := log.ReqFields(ctx)
	if s.ProjectID == "" {
		s.ProjectID = f.ProjectID
	}
	if s.RunID == "" {
		s.RunID = f.RunID
	}
	return s
}
