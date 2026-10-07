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

const (
	maxCheckSummary = 65000
	maxStatusDesc   = 140
)

// CheckInput is one publication of the forge-qa result on a commit.
type CheckInput struct {
	// SHA is the head commit of the pull request.
	SHA string
	// Name is the check run name and status context; empty means "forge-qa".
	Name string
	// State is pending, success, failure, error, or neutral (alias risk) for a
	// RISK verdict.
	State string
	// Title is the one-line headline of the check run.
	Title string
	// Summary is the markdown shown on the check run.
	Summary string
	// URL links to the run in the console.
	URL string
}

type checkShape struct {
	status     string
	conclusion string
	statusAPI  string
}

func shapeOf(state string) (checkShape, bool) {
	switch strings.ToLower(state) {
	case "pending":
		return checkShape{status: "in_progress", statusAPI: "pending"}, true
	case "success":
		return checkShape{status: "completed", conclusion: "success", statusAPI: "success"}, true
	case "failure":
		return checkShape{status: "completed", conclusion: "failure", statusAPI: "failure"}, true
	case "error":
		return checkShape{status: "completed", conclusion: "failure", statusAPI: "error"}, true
	case "neutral", "risk":
		return checkShape{status: "completed", conclusion: "neutral", statusAPI: "success"}, true
	}
	return checkShape{}, false
}

// SetStatus publishes the forge-qa result on sha as a check run (see SetCheck).
// state is pending, success, failure or error, or neutral for a RISK verdict;
// desc becomes the check summary.
func (a *Adapter) SetStatus(ctx context.Context, sha, name, state, url, desc string) error {
	return a.SetCheck(ctx, CheckInput{SHA: sha, Name: name, State: state, URL: url, Summary: desc})
}

// SetCheck creates the check run named forge-qa on the commit, or updates the one
// that exists for it, so a second call for the same sha reuses the same check
// run id. When the credential may not write checks (403) it publishes a commit
// status with the same context instead and logs checks_permission_missing once.
func (a *Adapter) SetCheck(ctx context.Context, in CheckInput) error {
	if in.Name == "" {
		in.Name = CheckName
	}
	if in.SHA == "" {
		return fmt.Errorf("%w: a commit sha is required", ports.ErrInvalid)
	}
	shape, ok := shapeOf(in.State)
	if !ok {
		return fmt.Errorf("%w: unknown status state %q", ports.ErrInvalid, in.State)
	}
	if !a.checksMissing.Load() {
		err := a.upsertCheckRun(ctx, in, shape)
		if !isStatus(err, http.StatusForbidden) {
			return err
		}
		if a.checksMissing.CompareAndSwap(false, true) {
			lg := log.FromCtx(ctx)
			lg.Warn().Str("fallback", "commit_status").Msg("checks_permission_missing")
		}
	}
	return a.commitStatus(ctx, in, shape)
}

func (a *Adapter) upsertCheckRun(ctx context.Context, in CheckInput, shape checkShape) error {
	var list struct {
		Runs []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"check_runs"`
	}
	listReq := request{
		method: http.MethodGet,
		path:   a.repoPath("/commits/" + escapePath(in.SHA) + "/check-runs"),
		query:  url.Values{"check_name": {in.Name}, "per_page": {"100"}},
	}
	if _, err := a.call(ctx, listReq, &list); err != nil {
		return fmt.Errorf("github: list check runs of %s: %w", shortSHA(in.SHA), err)
	}
	title := in.Title
	if title == "" {
		title = in.Name + ": " + strings.ToLower(in.State)
	}
	summary := in.Summary
	if len(summary) > maxCheckSummary {
		summary = summary[:maxCheckSummary]
	}
	body := map[string]any{
		"name":   in.Name,
		"status": shape.status,
		"output": map[string]string{"title": title, "summary": summary},
	}
	if shape.conclusion != "" {
		body["conclusion"] = shape.conclusion
	}
	if in.URL != "" {
		body["details_url"] = in.URL
	}
	for _, r := range list.Runs {
		if r.Name != in.Name {
			continue
		}
		path := a.repoPath("/check-runs/" + strconv.FormatInt(r.ID, 10))
		if _, err := a.call(ctx, request{method: http.MethodPatch, path: path, body: body}, nil); err != nil {
			return fmt.Errorf("github: update check run %d: %w", r.ID, err)
		}
		return nil
	}
	body["head_sha"] = in.SHA
	if _, err := a.call(ctx, request{method: http.MethodPost, path: a.repoPath("/check-runs"), body: body}, nil); err != nil {
		return fmt.Errorf("github: create check run on %s: %w", shortSHA(in.SHA), err)
	}
	return nil
}

func (a *Adapter) commitStatus(ctx context.Context, in CheckInput, shape checkShape) error {
	desc := in.Summary
	if desc == "" {
		desc = in.Title
	}
	if shape.conclusion == "neutral" {
		desc = "RISK: " + desc
	}
	if r := []rune(desc); len(r) > maxStatusDesc {
		desc = string(r[:maxStatusDesc])
	}
	body := map[string]string{"state": shape.statusAPI, "context": in.Name, "description": desc}
	if in.URL != "" {
		body["target_url"] = in.URL
	}
	if _, err := a.call(ctx, request{method: http.MethodPost, path: a.repoPath("/statuses/" + escapePath(in.SHA)), body: body}, nil); err != nil {
		return fmt.Errorf("github: commit status on %s: %w", shortSHA(in.SHA), err)
	}
	return nil
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
