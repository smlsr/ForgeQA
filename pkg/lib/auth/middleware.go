package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// HeaderProject names the project of a request that has no {projectId} in its path.
const HeaderProject = "X-Forge-Project"

// EventDenied is the log event written for every 401, 403 and 404 the
// middleware answers.
const EventDenied = "auth.denied"

// Reasons recorded in the auth.denied log line and in the audit payload.
const (
	reasonMissing      = "missing_token"
	reasonMalformed    = "malformed_token"
	reasonExpired      = "expired_token"
	reasonNoTenant     = "no_tenant"
	reasonUnpackFailed = "unpack_failed"
	reasonNoClaims     = "no_claims"
	reasonProjectGone  = "project_not_found"
	reasonProjectDeny  = "project_not_allowed"
	reasonProjectNeed  = "project_required"
	reasonProjectMix   = "project_mismatch"
	reasonRole         = "role_not_allowed"
	reasonNoRule       = "route_without_rule"
)

// Bearer authenticates the request. It reads "Authorization: Bearer <token>",
// calls u.UnpackToken, and stores the claims on the context (ClaimsFrom). A
// missing or malformed header, an expired token and a token without a tenant
// are 401 {"code":"unauthorized"}; so is any other Unpacker failure, which is
// also logged at error level without the token.
func Bearer(u Unpacker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, msg, reason := bearerToken(r)
			if token == "" {
				refuse(w, r, nil, httpx.Unauthorized(msg), reason, nil, nil)
				return
			}
			claims, err := u.UnpackToken(token)
			if err == nil && claims.TenantID == "" {
				err = ErrNoTenant
			}
			if err != nil {
				msg, reason = unpackFailure(r.Context(), err)
				refuse(w, r, nil, httpx.Unauthorized(msg), reason, nil, nil)
				return
			}
			ctx := WithClaims(r.Context(), claims)
			ctx = log.WithReq(ctx, "", claims.TenantID, "", "", "")
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(r *http.Request) (token, msg, reason string) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return "", "missing bearer token", reasonMissing
	}
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", "malformed authorization header", reasonMalformed
	}
	return parts[1], "", ""
}

func unpackFailure(ctx context.Context, err error) (msg, reason string) {
	switch {
	case errors.Is(err, ErrExpired):
		return "token expired", reasonExpired
	case errors.Is(err, ErrNoTenant):
		return "token has no tenant", reasonNoTenant
	case errors.Is(err, ErrMalformed):
		return "invalid token", reasonMalformed
	}
	l := log.FromCtx(ctx)
	l.Error().Err(err).Msg("unpack_token_failed")
	return "invalid token", reasonUnpackFailed
}

// Project resolves the project of the request from the {projectId} path
// parameter or the X-Forge-Project header (both present must agree), checks
// that the caller may act in it, and stores it on the context (ProjectFrom).
//
// The project is looked up first, so a project that does not exist and a
// project of another tenant (or sub-tenant) are the same 404 {"code":"not_found"}
// with a message that names nothing. Within the caller's tenant, access is
// granted to tenant_admin and platform_admin, to a token that lists the
// project, and to a subject with a qa_project_members row; anyone else gets
// 403 {"code":"forbidden"}, which is audited. A request with no project passes
// through unless the route's rule sets Project, which makes it a 400.
func Project(dir Directory, rules Rules, aud Auditor) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFrom(r.Context())
			if !ok {
				refuse(w, r, nil, httpx.Unauthorized("authentication required"), reasonNoClaims, nil, nil)
				return
			}
			projectID, mismatch := requestedProject(r)
			rule, _ := rules.Lookup(r.Method, routePattern(r))
			switch {
			case mismatch:
				refuse(w, r, &claims, httpx.BadRequest("path and header name different projects"), reasonProjectMix, nil, nil)
				return
			case projectID == "" && rule.Project:
				refuse(w, r, &claims, httpx.BadRequest("a project is required: use the projectId path parameter or the X-Forge-Project header"), reasonProjectNeed, nil, nil)
				return
			case projectID == "":
				next.ServeHTTP(w, r)
				return
			}

			status, err := authorizeProject(r.Context(), dir, claims, projectID)
			switch {
			case err != nil:
				l := log.FromCtx(r.Context())
				l.Error().Err(err).Msg("project_check_failed")
				httpx.WriteError(w, http.StatusInternalServerError, httpx.CodeInternal, "internal error")
				return
			case status == http.StatusNotFound:
				refuse(w, r, &claims, httpx.NotFound("project not found"), reasonProjectGone, nil, nil)
				return
			case status == http.StatusForbidden:
				ev := denial(r, claims, projectID, reasonProjectDeny)
				refuse(w, r, &claims, httpx.Forbidden("the token does not grant this project"), reasonProjectDeny, aud, &ev)
				return
			}
			ctx := WithProject(r.Context(), projectID)
			ctx = log.WithReq(ctx, "", "", projectID, "", "")
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func requestedProject(r *http.Request) (id string, mismatch bool) {
	path := chi.URLParam(r, "projectId")
	header := strings.TrimSpace(r.Header.Get(HeaderProject))
	if path != "" && header != "" && path != header {
		return "", true
	}
	if path != "" {
		return path, false
	}
	return header, false
}

// authorizeProject returns 0 when claims may act in projectID, 404 when the
// project is not visible to the caller's tenant, and 403 when it is visible
// but not granted.
func authorizeProject(ctx context.Context, dir Directory, claims common.Claims, projectID string) (int, error) {
	info, found, err := dir.LookupProject(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if !found || info.TenantID != claims.TenantID ||
		(claims.SubTenantID != "" && info.SubtenantID != "" && info.SubtenantID != claims.SubTenantID) {
		return http.StatusNotFound, nil
	}
	if claims.HasRole(common.RoleTenantAdmin) || claims.HasRole(common.RolePlatformAdmin) ||
		slices.Contains(claims.ProjectIDs, projectID) {
		return 0, nil
	}
	member, err := dir.IsMember(ctx, claims, projectID)
	if err != nil {
		return 0, err
	}
	if member {
		return 0, nil
	}
	return http.StatusForbidden, nil
}

// Require applies the role allow-list of the route. It must run inside a Chi
// group or With, after routing, because the rule is found by the registered
// route pattern. A caller whose roles share nothing with the rule gets 403
// {"code":"forbidden"}; the denial is logged and audited. A route with no
// rule is refused the same way, so a forgotten line fails closed.
func Require(rules Rules, aud Auditor) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFrom(r.Context())
			if !ok {
				refuse(w, r, nil, httpx.Unauthorized("authentication required"), reasonNoClaims, nil, nil)
				return
			}
			rule, found := rules.Lookup(r.Method, routePattern(r))
			if found && rule.Allows(claims.Roles) {
				next.ServeHTTP(w, r)
				return
			}
			reason := reasonRole
			if !found {
				reason = reasonNoRule
			}
			ev := denial(r, claims, ProjectFrom(r.Context()), reason)
			ev.Payload["required"] = rolesToStrings(rule.Roles)
			refuse(w, r, &claims, httpx.Forbidden("your role may not call this route"), reason, aud, &ev)
		})
	}
}

func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

func denial(r *http.Request, claims common.Claims, projectID, reason string) AuditEvent {
	route := routePattern(r)
	return AuditEvent{
		TenantID:    claims.TenantID,
		SubTenantID: claims.SubTenantID,
		ProjectID:   projectID,
		Actor:       claims.Subject,
		Action:      ActionDenied,
		Payload: map[string]any{
			"action": r.Method + " " + route,
			"method": r.Method,
			"route":  route,
			"reason": reason,
			"roles":  rolesToStrings(claims.Roles),
		},
	}
}

func rolesToStrings(roles []common.Role) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		out[i] = string(r)
	}
	return out
}

// refuse logs the denial, audits it when ev is set, and writes the error body.
// A failing auditor is logged and does not change the answer.
func refuse(w http.ResponseWriter, r *http.Request, claims *common.Claims, he *httpx.Error, reason string, aud Auditor, ev *AuditEvent) {
	route := routePattern(r)
	if route == "" {
		route = r.URL.Path
	}
	subject := ""
	if claims != nil {
		subject = claims.Subject
	}
	l := log.FromCtx(r.Context())
	l.Warn().Str("reason", reason).Str("route", route).Str("subject", subject).Msg(EventDenied)
	if aud != nil && ev != nil {
		if err := aud.Record(r.Context(), *ev); err != nil {
			l.Error().Err(err).Str("reason", reason).Msg("audit_record_failed")
		}
	}
	if he.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	httpx.WriteError(w, he.Status, he.Code, he.Message)
}
