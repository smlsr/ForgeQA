package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// inlineContentLimit is what the contents API returns inline; larger files come
// back with encoding "none" and are fetched again as raw bytes.
const inlineContentLimit = 1 << 20

const mediaRaw = "application/vnd.github.raw+json"

type contentEntry struct {
	Type     string `json:"type"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

func contentsPath(a *Adapter, path string) string {
	p := strings.Trim(path, "/")
	if p == "" {
		return a.repoPath("/contents")
	}
	return a.repoPath("/contents/" + escapePath(p))
}

// ListFiles lists the entries directly under path at ref. A path that names a
// file lists that file.
func (a *Adapter) ListFiles(ctx context.Context, ref, path string) ([]common.RepoFile, error) {
	resp, err := a.call(ctx, request{method: http.MethodGet, path: contentsPath(a, path), query: refQuery(ref)})
	if err != nil {
		return nil, err
	}
	if err := statusError("list files", resp); err != nil {
		return nil, err
	}
	var entries []contentEntry
	if isJSONArray(resp.body) {
		if err := json.Unmarshal(resp.body, &entries); err != nil {
			return nil, fmt.Errorf("github: list files: decode: %w", err)
		}
	} else {
		var one contentEntry
		if err := json.Unmarshal(resp.body, &one); err != nil {
			return nil, fmt.Errorf("github: list files: decode: %w", err)
		}
		entries = []contentEntry{one}
	}
	out := make([]common.RepoFile, 0, len(entries))
	for _, e := range entries {
		out = append(out, common.RepoFile{Path: e.Path, Size: e.Size, IsDir: e.Type == "dir"})
	}
	return out, nil
}

// GetFile returns the bytes of path at ref. Files over 1 MiB are fetched raw.
func (a *Adapter) GetFile(ctx context.Context, ref, path string) ([]byte, error) {
	if strings.Trim(path, "/") == "" {
		return nil, fmt.Errorf("%w: GetFile needs a file path", ports.ErrInvalid)
	}
	resp, err := a.call(ctx, request{method: http.MethodGet, path: contentsPath(a, path), query: refQuery(ref)})
	if err != nil {
		return nil, err
	}
	if err := statusError("get file", resp); err != nil {
		return nil, err
	}
	if isJSONArray(resp.body) {
		return nil, fmt.Errorf("%w: %s is a directory", ports.ErrInvalid, path)
	}
	var e contentEntry
	if err := json.Unmarshal(resp.body, &e); err != nil {
		return nil, fmt.Errorf("github: get file: decode: %w", err)
	}
	if e.Type != "" && e.Type != "file" {
		return nil, fmt.Errorf("%w: %s is a %s, not a file", ports.ErrInvalid, path, e.Type)
	}
	if e.Encoding == "base64" && e.Size <= inlineContentLimit && (e.Content != "" || e.Size == 0) {
		b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(e.Content, "\n", ""))
		if err != nil {
			return nil, fmt.Errorf("github: get file: bad base64: %w", err)
		}
		return b, nil
	}
	return a.getRaw(ctx, path, ref)
}

func (a *Adapter) getRaw(ctx context.Context, path, ref string) ([]byte, error) {
	resp, err := a.call(ctx, request{method: http.MethodGet, path: contentsPath(a, path), query: refQuery(ref), accept: mediaRaw})
	if err != nil {
		return nil, err
	}
	if err := statusError("get raw file", resp); err != nil {
		return nil, err
	}
	return resp.body, nil
}

func refQuery(ref string) url.Values {
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	return q
}

func isJSONArray(b []byte) bool {
	for _, c := range b {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		}
		return c == '['
	}
	return false
}

const blameQuery = `query($owner:String!,$name:String!,$expression:String!,$path:String!){
  repository(owner:$owner,name:$name){
    object(expression:$expression){
      ... on Commit{ blame(path:$path){ ranges{ startingLine endingLine commit{ oid author{ name user{ login } } } } } }
    }
  }
}`

// Blame attributes each line of path at ref to a commit through GraphQL.
func (a *Adapter) Blame(ctx context.Context, ref, path string) ([]common.BlameLine, error) {
	if ref == "" {
		ref = "HEAD"
	}
	payload := map[string]any{
		"query": blameQuery,
		"variables": map[string]string{
			"owner": a.cfg.Owner, "name": a.cfg.Repo, "expression": ref, "path": strings.Trim(path, "/"),
		},
	}
	resp, err := a.call(ctx, request{method: http.MethodPost, absolute: a.graphQLURL(), body: payload})
	if err != nil {
		return nil, err
	}
	if err := statusError("blame", resp); err != nil {
		return nil, err
	}
	var out struct {
		Data struct {
			Repository *struct {
				Object *struct {
					Blame *struct {
						Ranges []struct {
							StartingLine int `json:"startingLine"`
							EndingLine   int `json:"endingLine"`
							Commit       struct {
								OID    string `json:"oid"`
								Author struct {
									Name string `json:"name"`
									User *struct {
										Login string `json:"login"`
									} `json:"user"`
								} `json:"author"`
							} `json:"commit"`
						} `json:"ranges"`
					} `json:"blame"`
				} `json:"object"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(resp.body, &out); err != nil {
		return nil, fmt.Errorf("github: blame: decode: %w", err)
	}
	if len(out.Errors) > 0 {
		e := out.Errors[0]
		if e.Type == "NOT_FOUND" || strings.Contains(e.Message, "Could not resolve") {
			return nil, fmt.Errorf("%w: blame %s@%s", ports.ErrNotFound, path, ref)
		}
		return nil, fmt.Errorf("github: blame: %s", truncate(e.Message, 200))
	}
	repo := out.Data.Repository
	if repo == nil || repo.Object == nil || repo.Object.Blame == nil {
		return nil, fmt.Errorf("%w: blame %s@%s", ports.ErrNotFound, path, ref)
	}
	var lines []common.BlameLine
	for _, r := range repo.Object.Blame.Ranges {
		author := r.Commit.Author.Name
		if u := r.Commit.Author.User; u != nil && u.Login != "" {
			author = u.Login
		}
		for l := r.StartingLine; l <= r.EndingLine; l++ {
			lines = append(lines, common.BlameLine{Line: l, Author: author, Commit: r.Commit.OID})
		}
	}
	return lines, nil
}

// Diff returns the unified patch and the rename-aware file list between base and head.
func (a *Adapter) Diff(ctx context.Context, base, head string) (common.DiffResult, error) {
	path := a.repoPath("/compare/" + escapePath(base) + "..." + escapePath(head))
	var cmp struct {
		Files []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
			Status           string `json:"status"`
		} `json:"files"`
	}
	if err := a.getJSON(ctx, "compare", path, url.Values{"per_page": {"100"}}, &cmp); err != nil {
		return common.DiffResult{}, err
	}
	resp, err := a.call(ctx, request{method: http.MethodGet, path: path, accept: "application/vnd.github.patch"})
	if err != nil {
		return common.DiffResult{}, err
	}
	if err := statusError("compare patch", resp); err != nil {
		return common.DiffResult{}, err
	}
	res := common.DiffResult{Patch: string(resp.body)}
	for _, f := range cmp.Files {
		res.Files = append(res.Files, common.ChangedFile{Path: f.Filename, OldPath: f.PreviousFilename, Status: changedStatus(f.Status)})
	}
	return res, nil
}

func changedStatus(s string) string {
	switch s {
	case "added":
		return "added"
	case "removed":
		return "deleted"
	case "renamed":
		return "renamed"
	}
	return "modified"
}

// Search runs a code search scoped to this repository's default branch. GitHub
// allows ten code searches a minute: a spent window is waited out when it
// reopens soon, and returned as ErrRateLimited otherwise.
func (a *Adapter) Search(ctx context.Context, query string) ([]common.RepoFile, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("%w: empty search query", ports.ErrInvalid)
	}
	q := url.Values{"q": {query + " repo:" + a.fullName()}, "per_page": {"100"}}
	resp, err := a.call(ctx, request{method: http.MethodGet, path: "/search/code", query: q, resource: resourceSearch})
	if err != nil {
		return nil, err
	}
	if err := statusError("search code", resp); err != nil {
		return nil, err
	}
	var out struct {
		Items []struct {
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.body, &out); err != nil {
		return nil, fmt.Errorf("github: search: decode: %w", err)
	}
	seen := map[string]bool{}
	files := []common.RepoFile{}
	for _, it := range out.Items {
		if !seen[it.Path] {
			seen[it.Path] = true
			files = append(files, common.RepoFile{Path: it.Path})
		}
	}
	return files, nil
}

// CreateBranch creates branch name at fromRef (a branch, tag or sha). A branch
// that exists is left as is.
func (a *Adapter) CreateBranch(ctx context.Context, name, fromRef string) error {
	if name == "" {
		return fmt.Errorf("%w: branch name is empty", ports.ErrInvalid)
	}
	existing, err := a.call(ctx, request{method: http.MethodGet, path: a.repoPath("/git/ref/heads/" + escapePath(name))})
	if err != nil {
		return err
	}
	if existing.status == http.StatusOK {
		return nil
	}
	if existing.status != http.StatusNotFound {
		return statusError("get branch", existing)
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	if err := a.getJSON(ctx, "resolve ref", a.repoPath("/commits/"+escapePath(fromRef)), nil, &commit); err != nil {
		return err
	}
	resp, err := a.call(ctx, request{method: http.MethodPost, path: a.repoPath("/git/refs"), body: map[string]string{"ref": "refs/heads/" + name, "sha": commit.SHA}})
	if err != nil {
		return err
	}
	if resp.status == http.StatusUnprocessableEntity && strings.Contains(string(resp.body), "already exists") {
		return nil
	}
	return statusError("create branch", resp)
}

// Probe authenticates and reads the repository.
func (a *Adapter) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	resp, err := a.call(ctx, request{method: http.MethodGet, path: a.repoPath("")})
	if err != nil {
		return common.ConnectorProbe{}, err
	}
	if err := statusError("read repository", resp); err != nil {
		return common.ConnectorProbe{OK: false, Detail: err.Error()}, nil
	}
	var repo struct {
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	}
	_ = json.Unmarshal(resp.body, &repo)
	return common.ConnectorProbe{OK: true, Detail: fmt.Sprintf("%s, default branch %s", repo.FullName, repo.DefaultBranch)}, nil
}
