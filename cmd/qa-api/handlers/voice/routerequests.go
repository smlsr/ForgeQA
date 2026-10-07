package voice

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const maxReasonLen = 2000

// RouteRequest asks the dev team for a twoway route or flag the catalog lacks.
type RouteRequest struct {
	Dest      string   `json:"dest"`
	Features  []string `json:"features"`
	Flags     []string `json:"flags"`
	Languages []string `json:"languages"`
	Reason    string   `json:"reason"`
}

type routeRequestPayload struct {
	RouteRequest
	Markdown string `json:"markdown"`
}

type routeRequestResponse struct {
	ApprovalID string `json:"approvalId"`
	Kind       string `json:"kind"`
	State      string `json:"state"`
	Markdown   string `json:"markdown"`
}

// createRouteRequest opens a pending route_request approval whose payload holds
// the request and its markdown rendering for the dev team.
func (h *handlers) createRouteRequest(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	project := h.cfg.Project(ctx)
	var in RouteRequest
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	in = normalizeRequest(in)
	switch {
	case !destRe.MatchString(in.Dest):
		return apiErr(http.StatusUnprocessableEntity, CodeInvalidRequest, "dest must be letters, digits, dot, dash or underscore")
	case len(in.Features)+len(in.Flags)+len(in.Languages) == 0:
		return apiErr(http.StatusUnprocessableEntity, CodeInvalidRequest, "name at least one feature, flag or language")
	case len(in.Reason) > maxReasonLen:
		return apiErr(http.StatusUnprocessableEntity, CodeInvalidRequest, fmt.Sprintf("reason is longer than %d characters", maxReasonLen))
	}
	if h.cfg.Approvals == nil {
		return notImplemented("route requests")
	}

	existing, err := h.store.GetRoute(ctx, project, in.Dest)
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		return err
	}
	known := err == nil

	by := ""
	if c, ok := h.cfg.Claims(ctx); ok {
		by = c.Subject
	}
	md := RenderRouteRequest(in, known, existing, by)
	payload, err := json.Marshal(routeRequestPayload{RouteRequest: in, Markdown: md})
	if err != nil {
		return fmt.Errorf("encode route request: %w", err)
	}
	ap, err := h.cfg.Approvals.Request(ctx, common.ApprovalRequest{
		ProjectID: project, Kind: common.ApprovalKindRouteRequest, Subject: in.Dest, Payload: payload, RequestedBy: by,
	})
	if err != nil {
		return fmt.Errorf("open route request approval: %w", err)
	}
	return httpx.WriteJSON(w, http.StatusCreated, routeRequestResponse{
		ApprovalID: ap.ID, Kind: string(ap.Kind), State: string(ap.State), Markdown: md,
	})
}

func normalizeRequest(in RouteRequest) RouteRequest {
	in.Dest = strings.TrimSpace(in.Dest)
	in.Features = nonEmpty(in.Features)
	in.Flags = nonEmpty(in.Flags)
	in.Languages = nonEmpty(in.Languages)
	in.Reason = strings.TrimSpace(in.Reason)
	return in
}

func nonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// RenderRouteRequest renders the request for the dev team as markdown. known
// says the catalog already has the dest, and existing is that route: the
// request then lists only what it lacks. Free text is flattened to one line
// without backticks so a request cannot break out of the page.
func RenderRouteRequest(req RouteRequest, known bool, existing Route, requestedBy string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Voice route request: `%s`\n\n", mdText(req.Dest))
	if known {
		b.WriteString("The route is in the catalog; the request adds what it lacks.\n\n")
	} else {
		b.WriteString("The route is not in the catalog.\n\n")
	}
	list := func(label string, want, have []string) {
		missing := want
		if known {
			missing = missing[:0:0]
			for _, v := range want {
				if !slices.Contains(have, v) {
					missing = append(missing, v)
				}
			}
		}
		if len(missing) == 0 {
			return
		}
		fmt.Fprintf(&b, "- %s: %s\n", label, codeList(missing))
	}
	list("Features", req.Features, existing.Features)
	list("Languages", req.Languages, existing.Languages)
	if len(req.Flags) > 0 {
		fmt.Fprintf(&b, "- Flags: %s\n", codeList(req.Flags))
	}
	if req.Reason != "" {
		fmt.Fprintf(&b, "- Reason: %s\n", mdText(req.Reason))
	}
	if requestedBy != "" {
		fmt.Fprintf(&b, "- Requested by: `%s`\n", mdText(requestedBy))
	}
	return b.String()
}

func codeList(in []string) string {
	parts := make([]string, len(in))
	for i, s := range in {
		parts[i] = "`" + mdText(s) + "`"
	}
	return strings.Join(parts, ", ")
}

func mdText(s string) string {
	s = strings.NewReplacer("`", "'", "\r", " ", "\n", " ").Replace(s)
	return strings.TrimSpace(s)
}
