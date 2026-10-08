package scout

import (
	"context"
	"fmt"
	"sort"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// merged is the facts of every scanned repository, ready for proposals.
type merged struct {
	rep      Report
	make     map[string][]string
	defaults []string
	areas    []string
	seeds    []string
	purpose  string
	repos    []Repo
}

// Scan reads the repositories and returns the ScoutReport with proposals and
// their diff against opts.Existing. It never writes to a repository: repos are
// read through fs.FS. When the time budget runs out, or a file or depth limit is
// reached, Scan returns the partial report with Truncated set; it is not an error.
// A cancelled ctx returns ctx.Err().
func Scan(ctx context.Context, project string, repos []Repo, opts Options) (Report, error) {
	if len(repos) == 0 {
		return Report{}, ErrNoRepos
	}
	for i := range repos {
		if repos[i].FS == nil {
			return Report{}, fmt.Errorf("%w: %q", ErrInvalidRepo, repos[i].Name)
		}
		if repos[i].Name == "" {
			repos[i].Name = repoName(project, i)
		}
	}
	tb := opts.Tables
	if tb == nil {
		var err error
		if tb, err = DefaultTables(); err != nil {
			return Report{}, err
		}
	}
	clk := opts.Clock
	if clk == nil {
		clk = clock.Real{}
	}
	mode := opts.Mode
	if mode == "" {
		mode = ModeOnDemand
	}
	started := clk.Now()
	b := &budget{clk: clk, deadline: started.Add(timeBudget(mode, opts.TimeBudget))}
	lim := limits{files: maxListedFiles, depth: maxDepth}
	if opts.Full {
		lim = limits{files: maxListedFilesFl, depth: maxDepthFull}
	}

	m := &merged{make: map[string][]string{}, repos: repos}
	multi := len(repos) > 1
	for _, repo := range repos {
		r, err := scanRepo(ctx, repo, multi, tb, b, lim)
		if err != nil {
			return Report{}, err
		}
		m.add(r)
	}
	m.rep.SCM = scmOf(repos[0])
	for _, repo := range repos {
		m.rep.Repos = append(m.rep.Repos, repo.Name)
	}
	m.rep.Mode = mode
	m.rep.Truncated = b.why != ""
	m.rep.TruncatedWhy = b.why
	ts := common.NewTimestamp(started)
	m.rep.CreatedAt = &ts
	m.rep.Signals = signals(&m.rep)
	m.finish(tb, opts.Existing)
	return m.rep, nil
}

func repoName(project string, i int) string {
	if project != "" && i == 0 {
		return project
	}
	return fmt.Sprintf("repo-%d", i+1)
}

func timeBudget(mode Mode, explicit time.Duration) time.Duration {
	switch {
	case explicit > 0:
		return explicit
	case mode == ModeSetup:
		return SetupTimeBudget
	}
	return LongTimeBudget
}

func scmOf(r Repo) common.ScmKind {
	if r.SCM != "" {
		return r.SCM
	}
	return common.ScmLocalFs
}

func (m *merged) add(r *repoResult) {
	x, y := &m.rep, &r.rep
	x.FilesListed += r.listed
	x.Languages = union(x.Languages, y.Languages)
	x.Frameworks = union(x.Frameworks, y.Frameworks)
	x.CIFiles = append(x.CIFiles, y.CIFiles...)
	x.MakeTargets = union(x.MakeTargets, y.MakeTargets)
	x.RunCommands = union(x.RunCommands, y.RunCommands)
	x.Dockerfiles = append(x.Dockerfiles, y.Dockerfiles...)
	x.ComposeFiles = append(x.ComposeFiles, y.ComposeFiles...)
	x.OpenAPIFiles = append(x.OpenAPIFiles, y.OpenAPIFiles...)
	x.Migrations = append(x.Migrations, y.Migrations...)
	x.EnvExamples = append(x.EnvExamples, y.EnvExamples...)
	x.TestRoots = append(x.TestRoots, y.TestRoots...)
	x.VoicePaths = append(x.VoicePaths, y.VoicePaths...)
	x.Services = append(x.Services, y.Services...)
	x.ComposeServices = append(x.ComposeServices, y.ComposeServices...)
	x.TestRootDetails = append(x.TestRootDetails, y.TestRootDetails...)
	x.CITestSteps = append(x.CITestSteps, y.CITestSteps...)
	x.DocCommands = append(x.DocCommands, y.DocCommands...)
	x.Docs = append(x.Docs, y.Docs...)
	x.EnvKeys = union(x.EnvKeys, y.EnvKeys)
	for role, cmds := range r.make {
		m.make[role] = union(m.make[role], cmds)
	}
	m.defaults = union(m.defaults, r.defaultTests)
	m.areas = union(m.areas, r.areas)
	m.seeds = union(m.seeds, prefixAll(r.prefix, r.seeds))
	if m.purpose == "" {
		m.purpose = r.purpose
	}
}

func prefixAll(prefix string, in []string) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = prefix + v
	}
	return out
}

func union(a, b []string) []string {
	for _, v := range b {
		a = appendUnique(a, v)
	}
	return a
}

// signals is the sorted token set the skill rules match on.
func signals(rep *Report) []string {
	var s []string
	add := func(prefix string, vs ...string) {
		for _, v := range vs {
			s = appendUnique(s, prefix+v)
		}
	}
	add("language:", rep.Languages...)
	add("framework:", rep.Frameworks...)
	for _, tr := range rep.TestRootDetails {
		add("testfw:", tr.Frameworks...)
	}
	for _, cs := range rep.ComposeServices {
		add("capability:", cs.Capabilities...)
	}
	for _, sv := range rep.Services {
		add("kind:", sv.Kinds...)
	}
	flag := func(name string, on bool) {
		if on {
			add("has:", name)
		}
	}
	flag("openapi", len(rep.OpenAPIFiles) > 0)
	flag("migrations", len(rep.Migrations) > 0)
	flag("voice", len(rep.VoicePaths) > 0)
	flag("compose", len(rep.ComposeFiles) > 0)
	flag("ci", len(rep.CIFiles) > 0)
	sort.Strings(s)
	return s
}

// finish sorts the lists and builds proposals and the diff.
func (m *merged) finish(tb *Tables, ex Existing) {
	rep := &m.rep
	for _, l := range []*[]string{&rep.CIFiles, &rep.Dockerfiles, &rep.ComposeFiles, &rep.OpenAPIFiles, &rep.Migrations, &rep.EnvExamples, &rep.TestRoots, &rep.VoicePaths, &rep.Docs} {
		sort.Strings(*l)
	}
	if rep.SCM == "" || !rep.SCM.Valid() {
		rep.SCM = common.ScmLocalFs
	}
	cands := m.candidates(tb)
	for _, c := range cands {
		e := diffOne(c, ex)
		rep.Diff = append(rep.Diff, e)
		if e.State != DiffUnchanged {
			rep.Proposals = append(rep.Proposals, c.ScoutProposal)
		}
	}
}
