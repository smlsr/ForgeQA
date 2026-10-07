package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// States SetStatus accepts beyond the four of ports.Scm. GitHub has a neutral
// conclusion for a verdict that is neither pass nor fail (RISK).
const (
	StateRisk    = "risk"
	StateNeutral = "neutral"
)

const (
	maxCheckSummary = 65000
	// maxStatusDescription is GitHub's limit for a commit status description.
	maxStatusDescription = 140
)

type checkSpec struct {
	status     string
	conclusion string
	title      string
}

func checkFor(state string) (checkSpec, error) {
	switch state {
	case "pending":
		return checkSpec{status: "in_progress", title: "forge-qa: running"}, nil
	case "success":
		return checkSpec{status: "completed", conclusion: "success", title: "forge-qa: pass"}, nil
	case "failure":
		return checkSpec{status: "completed", conclusion: "failure", title: "forge-qa: fail"}, nil
	case "error":
		return checkSpec{status: "completed", conclusion: "failure", title: "forge-qa: error"}, nil
	case StateRisk, StateNeutral:
		return checkSpec{status: "completed", conclusion: "neutral", title: "forge-qa: risk"}, nil
	}
	return checkSpec{}, fmt.Errorf("%w: unknown status state %q", ports.ErrInvalid, state)
}

// SetStatus publishes the verdict on sha as the check run name (default
// "forge-qa"): created on the first call, updated in place on the next call for
// the same sha. desc is the summary markdown and detailsURL the link to the run. state is
// pending, success, failure, error, or risk (conclusion neutral).
//
// A credential without the checks permission (403) falls back to a commit status
// with the same context; the first fallback logs checks_permission_missing.
func (a *Adapter) SetStatus(ctx context.Context, sha, name, state, detailsURL, desc string) error {
	if sha == "" {
		return fmt.Errorf("%w: SetStatus needs a commit sha", ports.ErrInvalid)
	}
	spec, err := checkFor(state)
	if err != nil {
		return err
	}
	if name == "" {
		name = CheckName
	}
	err = a.upsertCheckRun(ctx, sha, name, spec, detailsURL, desc)
	if !isStatus(err, http.StatusForbidden) {
		if err == nil {
			a.clearChecksWarning()
		}
		return err
	}
	a.warnChecksMissing(ctx)
	return a.setCommitStatus(ctx, sha, name, state, detailsURL, desc)
}

func (a *Adapter) upsertCheckRun(ctx context.Context, sha, name string, spec checkSpec, detailsURL, summary string) error {
	id, err := a.findCheckRun(ctx, sha, name)
	if err != nil {
		return err
	}
	if len(summary) > maxCheckSummary {
		summary = summary[:maxCheckSummary] + "\n…"
	}
	body := map[string]any{
		"name":   name,
		"status": spec.status,
		"output": map[string]string{"title": spec.title, "summary": summary},
	}
	if spec.conclusion != "" {
		body["conclusion"] = spec.conclusion
	}
	if detailsURL != "" {
		body["details_url"] = detailsURL
	}
	method, path := http.MethodPost, a.repoPath("/check-runs")
	if id != 0 {
		method, path = http.MethodPatch, a.repoPath("/check-runs/"+strconv.FormatInt(id, 10))
	} else {
		body["head_sha"] = sha
	}
	resp, err := a.call(ctx, request{method: method, path: path, body: body})
	if err != nil {
		return err
	}
	return statusError("write check run", resp)
}

// findCheckRun returns the id of the newest check run called name on sha that
// this App owns (any, for a token that is not an App), or 0.
func (a *Adapter) findCheckRun(ctx context.Context, sha, name string) (int64, error) {
	var out struct {
		CheckRuns []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			App  struct {
				ID int64 `json:"id"`
			} `json:"app"`
		} `json:"check_runs"`
	}
	q := url.Values{"check_name": {name}, "filter": {"latest"}, "per_page": {"100"}}
	if err := a.getJSON(ctx, "list check runs", a.repoPath("/commits/"+escapePath(sha)+"/check-runs"), q, &out); err != nil {
		return 0, err
	}
	for _, c := range out.CheckRuns {
		if c.Name != name {
			continue
		}
		if a.cfg.AppID != "" && strconv.FormatInt(c.App.ID, 10) != a.cfg.AppID {
			continue
		}
		return c.ID, nil
	}
	return 0, nil
}

func (a *Adapter) setCommitStatus(ctx context.Context, sha, checkContext, state, targetURL, desc string) error {
	apiState := state
	description := firstLine(desc)
	if state == StateRisk || state == StateNeutral {
		// A neutral check does not block a merge either, so the status passes and
		// the description carries the risk.
		apiState = "success"
		description = "RISK: " + description
	}
	body := map[string]string{
		"state":       apiState,
		"context":     checkContext,
		"description": truncate(description, maxStatusDescription),
	}
	if targetURL != "" {
		body["target_url"] = targetURL
	}
	resp, err := a.call(ctx, request{method: http.MethodPost, path: a.repoPath("/statuses/" + escapePath(sha)), body: body})
	if err != nil {
		return err
	}
	return statusError("write commit status", resp)
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#*- "))
		if l != "" {
			return l
		}
	}
	return ""
}

func (a *Adapter) warnChecksMissing(ctx context.Context) {
	key := "checks:" + a.authKey + ":" + a.fullName()
	a.shared.mu.Lock()
	first := !a.shared.warned[key]
	a.shared.warned[key] = true
	a.shared.mu.Unlock()
	if first {
		lg := log.FromCtx(ctx)
		lg.Warn().Str("repo", a.fullName()).Str("auth", a.cfg.Auth).Msg("checks_permission_missing")
	}
}

func (a *Adapter) clearChecksWarning() {
	key := "checks:" + a.authKey + ":" + a.fullName()
	a.shared.mu.Lock()
	delete(a.shared.warned, key)
	a.shared.mu.Unlock()
}
