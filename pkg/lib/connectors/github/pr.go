package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Review is one review of a pull request.
type Review struct {
	ID    int64
	User  string
	State string
	Body  string
	SHA   string
}

// Comment is one issue comment of a pull request.
type Comment struct {
	ID   int64
	User string
	Body string
}

func decode(b []byte, v any) error {
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("github: decode response: %w", err)
	}
	return nil
}

// PRFiles lists the paths a pull request changes.
func (a *Adapter) PRFiles(ctx context.Context, id string) ([]common.ChangedFile, error) {
	n, err := prNumber(id)
	if err != nil {
		return nil, err
	}
	var out []common.ChangedFile
	err = a.pages(ctx, request{method: http.MethodGet, path: a.repoPath("/pulls/" + strconv.Itoa(n) + "/files")}, func(b []byte) (bool, error) {
		var page []apiFile
		if err := decode(b, &page); err != nil {
			return true, err
		}
		for _, f := range page {
			out = append(out, changedFile(f))
		}
		return false, nil
	})
	if err != nil {
		return nil, fmt.Errorf("github: files of pull request %s: %w", id, err)
	}
	return out, nil
}

// PRReviews lists the reviews of a pull request, oldest first.
func (a *Adapter) PRReviews(ctx context.Context, id string) ([]Review, error) {
	n, err := prNumber(id)
	if err != nil {
		return nil, err
	}
	var out []Review
	err = a.pages(ctx, request{method: http.MethodGet, path: a.repoPath("/pulls/" + strconv.Itoa(n) + "/reviews")}, func(b []byte) (bool, error) {
		var page []struct {
			ID     int64  `json:"id"`
			State  string `json:"state"`
			Body   string `json:"body"`
			Commit string `json:"commit_id"`
			User   struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := decode(b, &page); err != nil {
			return true, err
		}
		for _, r := range page {
			out = append(out, Review{ID: r.ID, User: r.User.Login, State: r.State, Body: r.Body, SHA: r.Commit})
		}
		return false, nil
	})
	if err != nil {
		return nil, fmt.Errorf("github: reviews of pull request %s: %w", id, err)
	}
	return out, nil
}

// PRComments lists the issue comments of a pull request, oldest first.
func (a *Adapter) PRComments(ctx context.Context, id string) ([]Comment, error) {
	n, err := prNumber(id)
	if err != nil {
		return nil, err
	}
	var out []Comment
	err = a.pages(ctx, request{method: http.MethodGet, path: a.repoPath("/issues/" + strconv.Itoa(n) + "/comments")}, func(b []byte) (bool, error) {
		var page []apiComment
		if err := decode(b, &page); err != nil {
			return true, err
		}
		for _, c := range page {
			out = append(out, Comment{ID: c.ID, User: c.User.Login, Body: c.Body})
		}
		return false, nil
	})
	if err != nil {
		return nil, fmt.Errorf("github: comments of pull request %s: %w", id, err)
	}
	return out, nil
}
