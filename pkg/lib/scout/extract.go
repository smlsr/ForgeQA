package scout

import (
	"context"
	"strings"
)

// repoResult is what one repository contributes before the repositories are merged.
type repoResult struct {
	repoName     string
	prefix       string
	rep          Report
	units        []*unit
	make         map[string][]string
	defaultTests []string
	tags         []string
	areas        []string
	seeds        []string
	purpose      string
	listed       int
}

// pfx prefixes a repository path with the repository name when several
// repositories are scanned.
func (r *repoResult) pfx(p string) string { return r.prefix + p }

func (r *repoResult) repoLabel() string {
	if r.prefix == "" {
		return ""
	}
	return r.repoName
}

// workdir is the directory commands for dir run in: the repository name when
// several repositories are scanned, then the directory itself.
func (r *repoResult) workdir(dir string) string {
	return strings.TrimSuffix(r.prefix+dir, "/")
}

// inDir wraps cmd so it runs in dir.
func (r *repoResult) inDir(dir, cmd string) string {
	if wd := r.workdir(dir); wd != "" {
		return "cd " + wd + " && " + cmd
	}
	return cmd
}

// scanRepo lists one repository and runs every detector over it within the budget.
func scanRepo(ctx context.Context, repo Repo, multi bool, tb *Tables, b *budget, lim limits) (*repoResult, error) {
	r := &repoResult{repoName: repo.Name, make: map[string][]string{}}
	if multi {
		r.prefix = repo.Name + "/"
	}
	t, err := walk(ctx, repo, tb, b, lim)
	if err != nil {
		return nil, err
	}
	r.listed = len(t.files)
	r.detectManifests(t, tb, b)
	r.detectMakefiles(t, tb, b)
	r.detectCI(t, tb, b)
	r.detectDocs(t, tb, b)
	r.detectContainers(t, tb, b)
	r.detectContracts(t, tb, b)
	r.detectTests(t, tb)
	r.detectSeeds(t, tb)
	r.detectVoice(t, tb)
	r.detectKinds(t, tb)
	r.detectAreas(t, tb)
	r.rep.Services = r.services()
	return r, ctx.Err()
}
