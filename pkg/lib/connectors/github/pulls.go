package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	// maxPages bounds every paginated walk (100 items a page).
	maxPages = 20
	// markerFormat is the HTML comment that tags a comment the connector owns.
	markerFormat = "<!-- forge-qa:%s -->"
	// maxCommentBody is GitHub's comment size limit.
	maxCommentBody = 65536
)

type prPayload struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	State     string    `json:"state"`
	HTMLURL   string    `json:"html_url"`
	Merged    bool      `json:"merged"`
	MergedAt  *string   `json:"merged_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Head      struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

func (p prPayload) pr() common.PullRequest {
	state := p.State
	if state == "closed" && (p.Merged || p.MergedAt != nil) {
		state = "merged"
	}
	return common.PullRequest{
		ID: strconv.Itoa(p.Number), Title: p.Title, Head: p.Head.Ref, Base: p.Base.Ref,
		HeadSHA: p.Head.SHA, URL: p.HTMLURL, State: state,
	}
}

// Review is one pull request review.
type Review struct {
	ID    string `json:"id"`
	User  string `json:"user"`
	State string `json:"state"`
}

// Comment is one pull request conversation comment.
type Comment struct {
	ID        string    `json:"id"`
	User      string    `json:"user"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// PRDetails is a pull request with its description, files, reviews and comments.
type PRDetails struct {
	PullRequest common.PullRequest
	Body        string
	Files       []common.ChangedFile
	Reviews     []Review
	Comments    []Comment
}

func prNumber(id string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(id))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w: pull request %q", ports.ErrNotFound, id)
	}
	return n, nil
}

// ListPRs lists open pull requests.
func (a *Adapter) ListPRs(ctx context.Context) ([]common.PullRequest, error) {
	prs := []common.PullRequest{}
	err := a.pages(ctx, "list pull requests", a.repoPath("/pulls"), url.Values{"state": {"open"}}, maxPages, func(raw json.RawMessage) (bool, error) {
		var p prPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return true, fmt.Errorf("github: list pull requests: decode: %w", err)
		}
		prs = append(prs, p.pr())
		return false, nil
	})
	return prs, err
}

func (a *Adapter) getPR(ctx context.Context, id string) (prPayload, error) {
	n, err := prNumber(id)
	if err != nil {
		return prPayload{}, err
	}
	var p prPayload
	err = a.getJSON(ctx, "get pull request", a.repoPath("/pulls/"+strconv.Itoa(n)), nil, &p)
	return p, err
}

// GetPR reads one pull request. An unknown id returns ports.ErrNotFound.
func (a *Adapter) GetPR(ctx context.Context, id string) (common.PullRequest, error) {
	p, err := a.getPR(ctx, id)
	if err != nil {
		return common.PullRequest{}, err
	}
	return p.pr(), nil
}

// GetPRDetails reads a pull request together with its description, changed
// files, reviews and conversation comments.
func (a *Adapter) GetPRDetails(ctx context.Context, id string) (PRDetails, error) {
	p, err := a.getPR(ctx, id)
	if err != nil {
		return PRDetails{}, err
	}
	d := PRDetails{PullRequest: p.pr(), Body: p.Body}
	base := a.repoPath("/pulls/" + strconv.Itoa(p.Number))
	err = a.pages(ctx, "list pull request files", base+"/files", nil, maxPages, func(raw json.RawMessage) (bool, error) {
		var f struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
			Status           string `json:"status"`
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			return true, err
		}
		d.Files = append(d.Files, common.ChangedFile{Path: f.Filename, OldPath: f.PreviousFilename, Status: changedStatus(f.Status)})
		return false, nil
	})
	if err != nil {
		return PRDetails{}, err
	}
	err = a.pages(ctx, "list pull request reviews", base+"/reviews", nil, maxPages, func(raw json.RawMessage) (bool, error) {
		var r struct {
			ID   int64 `json:"id"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
			State string `json:"state"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return true, err
		}
		d.Reviews = append(d.Reviews, Review{ID: strconv.FormatInt(r.ID, 10), User: r.User.Login, State: r.State})
		return false, nil
	})
	if err != nil {
		return PRDetails{}, err
	}
	err = a.eachIssueComment(ctx, p.Number, func(c issueComment) bool {
		d.Comments = append(d.Comments, Comment{ID: strconv.FormatInt(c.ID, 10), User: c.User.Login, Body: c.Body, CreatedAt: c.CreatedAt})
		return false
	})
	return d, err
}

type issueComment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	IssueURL  string    `json:"issue_url"`
}

func (a *Adapter) eachIssueComment(ctx context.Context, number int, fn func(issueComment) (stop bool)) error {
	path := a.repoPath("/issues/" + strconv.Itoa(number) + "/comments")
	return a.pages(ctx, "list comments", path, nil, maxPages, func(raw json.RawMessage) (bool, error) {
		var c issueComment
		if err := json.Unmarshal(raw, &c); err != nil {
			return true, fmt.Errorf("github: list comments: decode: %w", err)
		}
		return fn(c), nil
	})
}

// UpsertPRComment writes body as the conversation comment tagged marker. The
// comment starts with a hidden HTML marker; a second call with the same marker
// edits that comment in place.
func (a *Adapter) UpsertPRComment(ctx context.Context, prID, marker, body string) (string, error) {
	n, err := prNumber(prID)
	if err != nil {
		return "", err
	}
	if marker == "" {
		return "", fmt.Errorf("%w: comment marker is empty", ports.ErrInvalid)
	}
	tag := fmt.Sprintf(markerFormat, marker)
	text := tag + "\n" + body
	if len(text) > maxCommentBody {
		text = text[:maxCommentBody-len("\n…")] + "\n…"
	}
	var existing int64
	err = a.eachIssueComment(ctx, n, func(c issueComment) bool {
		if strings.HasPrefix(c.Body, tag) {
			existing = c.ID
			return true
		}
		return false
	})
	if err != nil {
		return "", err
	}
	method, path := http.MethodPost, a.repoPath("/issues/"+strconv.Itoa(n)+"/comments")
	if existing != 0 {
		method, path = http.MethodPatch, a.repoPath("/issues/comments/"+strconv.FormatInt(existing, 10))
	}
	resp, err := a.call(ctx, request{method: method, path: path, body: map[string]string{"body": text}})
	if err != nil {
		return "", err
	}
	if err := statusError("upsert comment", resp); err != nil {
		return "", err
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.body, &out); err != nil || out.ID == 0 {
		return "", fmt.Errorf("github: upsert comment: response has no id")
	}
	return strconv.FormatInt(out.ID, 10), nil
}

// OpenPR opens a pull request from head into base, or returns the open one for
// the same pair.
func (a *Adapter) OpenPR(ctx context.Context, head, base, title, body string) (common.PullRequest, error) {
	if head == "" || base == "" {
		return common.PullRequest{}, fmt.Errorf("%w: OpenPR needs head and base", ports.ErrInvalid)
	}
	if pr, ok, err := a.findOpenPR(ctx, head, base); err != nil || ok {
		return pr, err
	}
	resp, err := a.call(ctx, request{method: http.MethodPost, path: a.repoPath("/pulls"), body: map[string]string{"title": title, "head": head, "base": base, "body": body}})
	if err != nil {
		return common.PullRequest{}, err
	}
	if resp.status == http.StatusUnprocessableEntity && strings.Contains(string(resp.body), "already exists") {
		if pr, ok, err := a.findOpenPR(ctx, head, base); err != nil || ok {
			return pr, err
		}
	}
	if err := statusError("open pull request", resp); err != nil {
		return common.PullRequest{}, err
	}
	var p prPayload
	if err := json.Unmarshal(resp.body, &p); err != nil {
		return common.PullRequest{}, fmt.Errorf("github: open pull request: decode: %w", err)
	}
	return p.pr(), nil
}

func (a *Adapter) findOpenPR(ctx context.Context, head, base string) (common.PullRequest, bool, error) {
	var list []prPayload
	q := url.Values{"state": {"open"}, "head": {a.cfg.Owner + ":" + head}, "base": {base}, "per_page": {"1"}}
	if err := a.getJSON(ctx, "find pull request", a.repoPath("/pulls"), q, &list); err != nil {
		return common.PullRequest{}, false, err
	}
	if len(list) == 0 {
		return common.PullRequest{}, false, nil
	}
	return list[0].pr(), true, nil
}
