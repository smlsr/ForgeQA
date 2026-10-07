package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	// maxRateWait is the longest the adapter sleeps for a rate limit before it
	// gives the error back to the caller.
	maxRateWait    = time.Minute
	maxSearchPages = 5
)

func markerTag(marker string) string {
	return "<!-- forge-qa:" + strings.ReplaceAll(marker, "-->", "--&gt;") + " -->"
}

type apiComment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

// UpsertPRComment writes body as the issue comment of the pull request tagged
// with marker and returns its id. The same marker updates the comment in place;
// an identical body is not written again.
func (a *Adapter) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	n, err := prNumber(prID)
	if err != nil {
		return "", err
	}
	tag := markerTag(marker)
	var found *apiComment
	err = a.pages(ctx, request{method: http.MethodGet, path: a.repoPath("/issues/" + strconv.Itoa(n) + "/comments")}, func(b []byte) (bool, error) {
		var page []apiComment
		if err := decode(b, &page); err != nil {
			return true, err
		}
		for i := range page {
			if strings.Contains(page[i].Body, tag) {
				found = &page[i]
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		return "", fmt.Errorf("github: list comments of pull request %s: %w", prID, err)
	}
	full := tag + "\n" + body
	if found != nil {
		if found.Body == full {
			return strconv.FormatInt(found.ID, 10), nil
		}
		path := a.repoPath("/issues/comments/" + strconv.FormatInt(found.ID, 10))
		if _, err := a.call(ctx, request{method: http.MethodPatch, path: path, body: map[string]string{"body": full}}, nil); err != nil {
			return "", fmt.Errorf("github: update comment %d: %w", found.ID, err)
		}
		return strconv.FormatInt(found.ID, 10), nil
	}
	var created apiComment
	path := a.repoPath("/issues/" + strconv.Itoa(n) + "/comments")
	if _, err := a.call(ctx, request{method: http.MethodPost, path: path, body: map[string]string{"body": full}}, &created); err != nil {
		return "", fmt.Errorf("github: comment on pull request %s: %w", prID, err)
	}
	return strconv.FormatInt(created.ID, 10), nil
}

// CreateBranch creates branch name at fromRef. An existing branch is left as is.
func (a *Adapter) CreateBranch(ctx context.Context, name, fromRef string) error {
	if name == "" || fromRef == "" {
		return fmt.Errorf("%w: branch name and source ref are required", ports.ErrInvalid)
	}
	resp, err := a.send(ctx, request{method: http.MethodGet, path: a.repoPath("/commits/" + escapePath(fromRef)), accept: acceptSHA})
	if err != nil {
		return err
	}
	if resp.status == http.StatusNotFound || (resp.status == http.StatusUnprocessableEntity && strings.Contains(string(resp.body), "No commit found")) {
		return fmt.Errorf("%w: ref %q", ports.ErrNotFound, fromRef)
	}
	if err := resp.err(); err != nil {
		return fmt.Errorf("github: resolve %q: %w", fromRef, err)
	}
	sha := strings.TrimSpace(string(resp.body))
	body := map[string]string{"ref": "refs/heads/" + name, "sha": sha}
	create, err := a.send(ctx, request{method: http.MethodPost, path: a.repoPath("/git/refs"), body: body})
	if err != nil {
		return err
	}
	if create.status == http.StatusUnprocessableEntity && strings.Contains(apiMessage(create.body), "Reference already exists") {
		return nil
	}
	if err := create.err(); err != nil {
		return fmt.Errorf("github: create branch %q: %w", name, err)
	}
	return nil
}

// OpenPR opens a pull request from head into base, or returns the open one for
// the same pair.
func (a *Adapter) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	existing := func() (common.PullRequest, bool, error) {
		prs, err := a.listPRs(ctx, url.Values{"state": {"open"}, "head": {a.cfg.Owner + ":" + head}, "base": {base}})
		if err != nil || len(prs) == 0 {
			return common.PullRequest{}, false, err
		}
		return prs[0], true, nil
	}
	if pr, ok, err := existing(); err != nil || ok {
		return pr, err
	}
	resp, err := a.send(ctx, request{method: http.MethodPost, path: a.repoPath("/pulls"), body: map[string]string{"title": title, "head": head, "base": base, "body": body}})
	if err != nil {
		return common.PullRequest{}, err
	}
	if resp.status == http.StatusUnprocessableEntity && strings.Contains(apiMessage(resp.body), "already exists") {
		if pr, ok, err := existing(); err != nil || ok {
			return pr, err
		}
	}
	if err := resp.err(); err != nil {
		return common.PullRequest{}, fmt.Errorf("github: open pull request %q into %q: %w", head, base, err)
	}
	var p apiPR
	if err := decode(resp.body, &p); err != nil {
		return common.PullRequest{}, err
	}
	return p.toPR(), nil
}

// Search searches file content in the default branch with the code search API.
// Code search has its own small budget: when it is spent the call waits for the
// reset (up to one minute) and otherwise returns a *RateLimitError.
func (a *Adapter) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	q := strings.TrimSpace(query) + " repo:" + a.cfg.Owner + "/" + a.cfg.Repo
	retried := false
	for {
		if err := a.awaitBudget(ctx, "code_search"); err != nil {
			return nil, err
		}
		files, err := a.searchOnce(ctx, q)
		var rl *RateLimitError
		if !asRateLimit(err, &rl) || retried {
			return files, err
		}
		retried = true
		if err := a.sleepFor(ctx, rl, rl.Resource); err != nil {
			return nil, err
		}
	}
}

func (a *Adapter) searchOnce(ctx context.Context, q string) ([]common.RepoFile, error) {
	var out []common.RepoFile
	seen := map[string]bool{}
	pages := 0
	err := a.pages(ctx, request{method: http.MethodGet, path: "/search/code", query: url.Values{"q": {q}}}, func(b []byte) (bool, error) {
		var page struct {
			Items []struct {
				Path string `json:"path"`
			} `json:"items"`
		}
		if err := decode(b, &page); err != nil {
			return true, err
		}
		for _, it := range page.Items {
			if !seen[it.Path] {
				seen[it.Path] = true
				out = append(out, common.RepoFile{Path: it.Path})
			}
		}
		pages++
		return pages >= maxSearchPages, nil
	})
	if err != nil {
		return nil, fmt.Errorf("github: search: %w", err)
	}
	return out, nil
}

// awaitBudget sleeps until a resource with no calls left resets.
func (a *Adapter) awaitBudget(ctx context.Context, resource string) error {
	s, ok := a.limit(resource)
	if !ok || s.remaining > 0 {
		return nil
	}
	wait := s.reset.Sub(a.clock.Now())
	if wait <= 0 {
		return nil
	}
	return a.sleepFor(ctx, &RateLimitError{Resource: resource, ResetAt: s.reset}, resource)
}

// sleepFor waits out a rate limit if it ends within maxRateWait.
func (a *Adapter) sleepFor(ctx context.Context, rl *RateLimitError, resource string) error {
	wait := rl.Retry
	if wait == 0 && !rl.ResetAt.IsZero() {
		wait = rl.ResetAt.Sub(a.clock.Now()) + time.Second
	}
	if wait <= 0 {
		wait = time.Second
	}
	if wait > maxRateWait {
		return rl
	}
	lg := log.FromCtx(ctx)
	lg.Warn().Str("resource", resource).Dur("wait", wait).Msg("github_rate_limit_wait")
	return a.clock.Sleep(ctx, wait)
}

func asRateLimit(err error, target **RateLimitError) bool { return errors.As(err, target) }
