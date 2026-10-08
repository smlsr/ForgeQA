package s03impact

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const maxSpecBytes = 5 << 20

var (
	reSpecName = regexp.MustCompile(`(?i)^(openapi|swagger)\.(ya?ml|json)$`)
	reSpecKey  = regexp.MustCompile(`(?m)^\s*"?(openapi|swagger)"?\s*:`)
	reSpecExt  = regexp.MustCompile(`(?i)\.(ya?ml|json)$`)
)

var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, ".venv": true, "venv": true}

// apiResult is what the OpenAPI step found.
type apiResult struct {
	Ops      []common.APIOperationChange
	Breaking bool
	// Tags are the OpenAPI tags of the touched operations.
	Tags     []string
	Specs    []string
	Warnings []string
}

// discoverSpecs lists the OpenAPI documents of the head tree: openapi.* and
// swagger.* anywhere, any yaml or json under an api directory, and the files
// named in the project configuration. A candidate must carry an openapi or
// swagger key.
func discoverSpecs(head fs.FS, configured []string) []string {
	cand := map[string]bool{}
	for _, c := range configured {
		if !isURL(c) {
			cand[strings.TrimPrefix(c, "./")] = true
		}
	}
	_ = fs.WalkDir(head, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name != "." && skipDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		inAPI := false
		for _, seg := range strings.Split(path.Dir(name), "/") {
			if strings.EqualFold(seg, "api") {
				inAPI = true
			}
		}
		if reSpecName.MatchString(d.Name()) || (inAPI && reSpecExt.MatchString(d.Name())) {
			cand[name] = true
		}
		return nil
	})
	var out []string
	for p := range cand {
		if data, err := readSmall(head, p); err == nil && reSpecKey.Match(data) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func readSmall(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, maxSpecBytes))
}

func isURL(s string) bool { return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") }

// FetchFunc downloads a live OpenAPI document.
type FetchFunc func(ctx context.Context, url string) ([]byte, error)

// HTTPFetch is the default [FetchFunc]: a GET with a 10 second limit.
func HTTPFetch(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxSpecBytes))
}

// apiImpact diffs every changed OpenAPI document against the merge base and
// collects the tags of the operations the ticket names.
func (s *Stage) apiImpact(ctx context.Context, project *common.ProjectConfig, ws Workspace, patches map[string]*FilePatch, seeds Seeds, live [][]byte) apiResult {
	var res apiResult
	var configured []string
	if project != nil {
		configured = project.OpenAPI
	}
	specs := discoverSpecs(ws.Head, configured)
	res.Specs = specs
	differ := s.differ(ctx)
	tagSet := map[string]bool{}
	seen := map[string]bool{}

	if ws.DiffAvailable && ws.BaseFile != nil {
		for _, sp := range specs {
			p, changed := patches[sp]
			if !changed {
				continue
			}
			head, err := readSmall(ws.Head, sp)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("read %s: %v", sp, err))
				continue
			}
			var base []byte
			if p.Status != "A" {
				basePath := sp
				if p.OldPath != "" {
					basePath = p.OldPath
				}
				base, _ = ws.BaseFile(basePath)
			}
			changes, err := s.diffOne(ctx, differ, base, head)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("diff %s: %v", sp, err))
				continue
			}
			for _, c := range changes {
				k := c.Method + " " + c.Path
				if seen[k] {
					continue
				}
				seen[k] = true
				res.Ops = append(res.Ops, c.toAPIChange())
				if c.Change == ChangeBreaking || c.Change == ChangeRemoved {
					res.Breaking = true
				}
				for _, t := range opTags(head, c.Method, c.Path) {
					tagSet[t] = true
				}
				for _, t := range opTags(base, c.Method, c.Path) {
					tagSet[t] = true
				}
			}
		}
		for p, fp := range patches {
			if fp.Status != "D" || !isSpecPath(p, configured) {
				continue
			}
			base, ok := ws.BaseFile(p)
			if !ok || !reSpecKey.Match(base) {
				continue
			}
			changes, err := s.diffOne(ctx, differ, base, nil)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("diff %s: %v", p, err))
				continue
			}
			for _, c := range changes {
				res.Ops = append(res.Ops, c.toAPIChange())
				res.Breaking = true
			}
		}
	}

	docs := append([][]byte(nil), live...)
	for _, sp := range specs {
		if data, err := readSmall(ws.Head, sp); err == nil {
			docs = append(docs, data)
		}
	}
	for _, ep := range seeds.Endpoints {
		method, p := splitEndpoint(ep)
		for _, data := range docs {
			for _, t := range opTagsMatching(data, method, p) {
				tagSet[t] = true
			}
		}
	}
	for t := range tagSet {
		res.Tags = append(res.Tags, t)
	}
	sort.Strings(res.Tags)
	sort.Slice(res.Ops, func(i, j int) bool {
		if res.Ops[i].Path != res.Ops[j].Path {
			return res.Ops[i].Path < res.Ops[j].Path
		}
		return res.Ops[i].Method < res.Ops[j].Method
	})
	return res
}

func isSpecPath(p string, configured []string) bool {
	if reSpecName.MatchString(path.Base(p)) {
		return true
	}
	for _, c := range configured {
		if strings.TrimPrefix(c, "./") == p {
			return true
		}
	}
	for _, seg := range strings.Split(path.Dir(p), "/") {
		if strings.EqualFold(seg, "api") && reSpecExt.MatchString(p) {
			return true
		}
	}
	return false
}

// diffOne compares one document. A missing base means every head operation is
// added; a missing head means every base operation is removed.
func (s *Stage) diffOne(ctx context.Context, d APIDiffer, base, head []byte) ([]OpChange, error) {
	empty := []byte("openapi: 3.0.0\npaths: {}\n")
	if len(base) == 0 {
		base = empty
	}
	if len(head) == 0 {
		head = empty
	}
	return d.Diff(ctx, base, head)
}

// differ is the configured differ, else oasdiff when the binary runs, else the built-in one.
func (s *Stage) differ(ctx context.Context) APIDiffer {
	if s.opts.APIDiffer != nil {
		return s.opts.APIDiffer
	}
	cli := OasdiffCLI{Bin: s.opts.OasdiffBin, Runner: s.opts.Runner}
	if cli.Available(ctx) {
		return cli
	}
	return BuiltinDiffer{}
}

func splitEndpoint(ep string) (method, p string) {
	if m, rest, ok := strings.Cut(ep, " "); ok {
		return strings.ToUpper(m), rest
	}
	return "", ep
}

var rePathParam = regexp.MustCompile(`[{:]\w+}?`)

func normalizePath(p string) string { return rePathParam.ReplaceAllString(p, "{}") }

// opTagsMatching returns the tags of every operation whose path matches p
// (parameter names ignored) and, when method is set, whose method matches.
func opTagsMatching(raw []byte, method, p string) []string {
	d, err := parseSpec(raw)
	if err != nil {
		return nil
	}
	var tags []string
	for k, op := range d.operations() {
		m, sp, _ := strings.Cut(k, " ")
		if (method == "" || m == method) && normalizePath(sp) == normalizePath(p) {
			for _, t := range asSlice(op["tags"]) {
				if s, ok := t.(string); ok {
					tags = append(tags, s)
				}
			}
		}
	}
	return tags
}
