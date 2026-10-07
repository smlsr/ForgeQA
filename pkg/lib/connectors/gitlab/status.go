package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const maxStatusDescription = 255

var shaPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)

var transitionFrom = regexp.MustCompile(`from :([a-z_]+)`)

// statusState maps the state a caller passes to a GitLab commit status. The port
// states and GitLab's own names are accepted, and so are the verdict names:
// pass is success, fail is failed and risk is canceled.
func statusState(state string) (string, bool) {
	switch strings.ToLower(state) {
	case "pending":
		return "pending", true
	case "running":
		return "running", true
	case "success", "pass":
		return "success", true
	case "failure", "failed", "fail":
		return "failed", true
	case "error", "canceled", "cancelled", "risk":
		return "canceled", true
	}
	return "", false
}

// SetStatus publishes a commit status on sha. GitLab states are pending,
// running, success, failed and canceled; see statusState for what maps to them.
// name defaults to forge-qa and url is the console link shown as the target.
// GitLab refuses a status moving between two terminal states with a 400: a
// repeat of the state already set succeeds, any other move is ErrConflict.
func (a *Adapter) SetStatus(ctx context.Context, sha, name, state, url, desc string) error {
	if !shaPattern.MatchString(sha) {
		return fmt.Errorf("%w: commit sha %q", ports.ErrInvalid, sha)
	}
	glState, ok := statusState(state)
	if !ok {
		return fmt.Errorf("%w: status state %q", ports.ErrInvalid, state)
	}
	if name == "" {
		name = StatusName
	}
	body := map[string]string{"state": glState, "name": name}
	if url != "" {
		body["target_url"] = url
	}
	if desc != "" {
		body["description"] = truncateRunes(desc, maxStatusDescription)
	}
	_, err := a.call(ctx, "set commit status", http.MethodPost, a.projectURL("/statuses/"+sha, nil), body, nil)
	if ae, isAPI := asAPIError(err); isAPI && ae.status == http.StatusBadRequest {
		if m := transitionFrom.FindStringSubmatch(ae.msg); m != nil && strings.Contains(ae.msg, "Cannot transition status") {
			if m[1] == glState {
				return nil
			}
			return fmt.Errorf("%w: commit status %s is already %s", ports.ErrConflict, name, m[1])
		}
	}
	return err
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

// Probe reads the project with the token: a 2xx proves the token and the path.
func (a *Adapter) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	var p struct {
		PathWithNamespace string `json:"path_with_namespace"`
		DefaultBranch     string `json:"default_branch"`
	}
	_, err := a.call(ctx, "probe", http.MethodGet, a.projectURL("", nil), nil, &p)
	if ae, ok := asAPIError(err); ok {
		switch ae.status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return common.ConnectorProbe{Detail: fmt.Sprintf("authentication failed (http %d)", ae.status)}, nil
		case http.StatusNotFound:
			return common.ConnectorProbe{Detail: "project not found, or the token cannot see it"}, nil
		}
	}
	if err != nil {
		return common.ConnectorProbe{}, err
	}
	detail := "project " + p.PathWithNamespace
	if p.DefaultBranch != "" {
		detail += ", default branch " + p.DefaultBranch
	}
	return common.ConnectorProbe{OK: true, Detail: detail}, nil
}
