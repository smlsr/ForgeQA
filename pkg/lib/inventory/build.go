package inventory

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// DefaultFlakeScoreRisk is the threshold used when the project sets none; it
// is the default of thresholds.flakeScoreRisk.
const DefaultFlakeScoreRisk = 0.2

// Config wires a Builder. Source and Store are required.
type Config struct {
	// Source reads the repository under test.
	Source Source
	// Store persists qa_inventory_files and qa_inventory_ac_map.
	Store Store
	// Cache keeps the per-commit index. Nil disables the cache and with it incremental builds.
	Cache ports.ObjectStore
	// History supplies the junit documents of earlier runs. Nil means no history.
	History History
	// Parser parses test files. Nil uses NewParser.
	Parser Parser
	// CodeIndex resolves call sites to symbols. Nil keeps imports only.
	CodeIndex ports.CodeIndex
	// Areas returns the project's area path rules. Nil means none.
	Areas func(ctx context.Context, projectID string) ([]AreaRule, error)
	// FlakeScoreRisk returns thresholds.flakeScoreRisk of the project. Nil uses DefaultFlakeScoreRisk.
	FlakeScoreRisk func(ctx context.Context, projectID string) (float64, error)
	// Diff lists the files changed between two commits, for a build that is
	// not told which files changed. ports.Scm.Diff satisfies it.
	Diff func(ctx context.Context, base, head string) (common.DiffResult, error)
	// Clock stamps last_seen_at. Nil uses the real clock.
	Clock clock.Clock
	// Logger is the base logger. The zero value is replaced by the service logger.
	Logger *zerolog.Logger
}

// Builder builds the inventory of a repository.
type Builder struct {
	cfg    Config
	parser Parser
	clock  clock.Clock
	logger zerolog.Logger
}

// New returns a Builder.
func New(cfg Config) (*Builder, error) {
	if cfg.Source == nil {
		return nil, errors.New("inventory: a source is required")
	}
	if cfg.Store == nil {
		return nil, errors.New("inventory: a store is required")
	}
	b := &Builder{cfg: cfg, parser: cfg.Parser, clock: cfg.Clock}
	if b.parser == nil {
		b.parser = NewParser()
	}
	if b.clock == nil {
		b.clock = clock.Real{}
	}
	if cfg.Logger != nil {
		b.logger = *cfg.Logger
	} else {
		b.logger = qalog.New("qa-worker", "inventory")
	}
	return b, nil
}

func (b *Builder) log(ctx context.Context) *zerolog.Logger {
	l := b.logger
	return &l
}

// Build indexes project at ref. changedFiles are the paths that changed since
// the last indexed commit: only those test files are parsed again. A nil slice
// asks the SCM for the diff; with no cached index, or no way to diff, the whole
// repository is indexed.
func (b *Builder) Build(ctx context.Context, project Project, ref string, changedFiles []string) (Result, error) {
	return b.BuildRequest(ctx, Request{Project: project, Ref: ref, ChangedFiles: changedFiles})
}

// BuildRequest is Build with every option.
func (b *Builder) BuildRequest(ctx context.Context, req Request) (Result, error) {
	if req.Project.ID == "" || req.Ref == "" {
		return Result{}, errors.New("inventory: project id and ref are required")
	}
	p := req.Project
	threshold, err := b.threshold(ctx, p.ID)
	if err != nil {
		return Result{}, err
	}
	rules, err := b.areaRules(ctx, p.ID)
	if err != nil {
		return Result{}, err
	}

	base, err := b.pickBase(ctx, req)
	if err != nil {
		return Result{}, err
	}
	plan, err := b.plan(ctx, req, base)
	if err != nil {
		return Result{}, err
	}

	run := &buildRun{
		b: b, req: req, rules: rules, base: base, dirs: map[string][]Framework{}, unparsed: map[string]bool{},
		symbols: b.symbols(ctx, req.Ref),
	}
	if base != nil && plan.incremental {
		for _, pk := range base.Packages {
			if !plan.invalidDirs[pk.Dir] {
				run.dirs[pk.Dir] = pk.Frameworks
			}
		}
	}

	var entries []Entry
	removed := map[string]bool{}
	stats := Stats{Incremental: plan.incremental, CacheHit: base != nil && base.Commit == req.Ref && !req.Full}
	if plan.incremental {
		keep := map[string]bool{}
		for _, e := range base.Entries {
			if !plan.reparse[e.File] {
				entries = append(entries, e)
				keep[e.File] = true
			}
		}
		for _, f := range sortedKeys(plan.reparse) {
			got, found, err := run.parseFile(ctx, f)
			if err != nil {
				return Result{}, err
			}
			if !found {
				removed[f] = true
				stats.Removed++
				continue
			}
			if got == nil {
				continue
			}
			stats.Parsed++
			entries = append(entries, got...)
		}
	} else {
		files, err := walkTests(ctx, b.cfg.Source, req.Ref)
		if err != nil {
			return Result{}, fmt.Errorf("inventory: list test files at %s: %w", req.Ref, err)
		}
		for _, f := range files {
			got, found, err := run.parseFile(ctx, f)
			if err != nil {
				return Result{}, err
			}
			if found && got != nil {
				stats.Parsed++
				entries = append(entries, got...)
			}
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].File != entries[j].File {
			return entries[i].File < entries[j].File
		}
		return entries[i].Line < entries[j].Line
	})
	uniqueIDs(entries)

	flaky, err := b.applyHistory(ctx, p.ID, entries, threshold)
	if err != nil {
		return Result{}, err
	}

	idx := Index{
		ProjectID: p.ID, Commit: req.Ref, BuiltAt: b.clock.Now().UTC(), Packages: run.packages(),
		Entries: entries, FlakeScoreRisk: threshold, Flaky: flaky,
	}
	if plan.incremental && base.Commit != req.Ref {
		idx.BaseCommit = base.Commit
	}
	if idx.Entries == nil {
		idx.Entries = []Entry{}
	}

	if base != nil {
		present := map[string]bool{}
		for _, e := range entries {
			present[e.File] = true
		}
		for f := range run.unparsed {
			present[f] = true
		}
		for _, e := range base.Entries {
			if !present[e.File] {
				removed[e.File] = true
			}
		}
	}
	if err := b.persist(ctx, req, idx, plan.changed, sortedKeys(removed)); err != nil {
		return Result{}, err
	}
	if err := b.saveIndex(ctx, p, idx); err != nil {
		return Result{}, err
	}
	b.log(ctx).Info().Str("project_id", p.ID).Str("commit", req.Ref).Bool("incremental", stats.Incremental).
		Int("parsed", stats.Parsed).Int("removed", len(removed)).Int("entries", len(entries)).Int("flaky", len(flaky)).
		Msg("inventory built")
	return Result{Index: idx, Stats: stats}, nil
}

func (b *Builder) threshold(ctx context.Context, projectID string) (float64, error) {
	if b.cfg.FlakeScoreRisk == nil {
		return DefaultFlakeScoreRisk, nil
	}
	v, err := b.cfg.FlakeScoreRisk(ctx, projectID)
	if err != nil {
		return 0, fmt.Errorf("inventory: flake threshold of %s: %w", projectID, err)
	}
	return v, nil
}

func (b *Builder) areaRules(ctx context.Context, projectID string) ([]AreaRule, error) {
	if b.cfg.Areas == nil {
		return nil, nil
	}
	rules, err := b.cfg.Areas(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("inventory: areas of %s: %w", projectID, err)
	}
	return rules, nil
}

// symbols returns the names the code index defines at ref, or nil.
func (b *Builder) symbols(ctx context.Context, ref string) map[string]bool {
	if b.cfg.CodeIndex == nil {
		return nil
	}
	syms, err := b.cfg.CodeIndex.Symbols(ctx, ref)
	if err != nil {
		b.log(ctx).Warn().Str("ref", ref).Err(err).Msg("code index unavailable, symbols limited to imports")
		return nil
	}
	set := make(map[string]bool, len(syms))
	for _, s := range syms {
		set[s.Name] = true
	}
	return set
}

func (b *Builder) applyHistory(ctx context.Context, projectID string, entries []Entry, threshold float64) ([]string, error) {
	var runs []RunJUnit
	if b.cfg.History != nil {
		var err error
		if runs, err = b.cfg.History.Recent(ctx, projectID, HistoryWindow); err != nil {
			return nil, fmt.Errorf("inventory: junit history of %s: %w", projectID, err)
		}
	}
	flaky, err := applyHistory(entries, runs, HistoryWindow, threshold)
	if err != nil {
		return nil, fmt.Errorf("inventory: junit history of %s: %w", projectID, err)
	}
	return flaky, nil
}

// pickBase chooses the cached index to build from.
func (b *Builder) pickBase(ctx context.Context, req Request) (*Index, error) {
	if b.cfg.Cache == nil {
		return nil, nil
	}
	if !req.Full {
		same, err := b.loadIndex(ctx, req.Project, req.Ref)
		if err != nil {
			return nil, err
		}
		if same != nil {
			return same, nil
		}
	}
	latest, err := b.loadLatest(ctx, req.Project)
	if err != nil {
		return nil, err
	}
	return latest, nil
}

type buildPlan struct {
	incremental bool
	// reparse are the test files to parse again.
	reparse map[string]bool
	// changed are the paths known to have changed in this ref.
	changed map[string]bool
	// invalidDirs are directories whose framework detection must be redone.
	invalidDirs map[string]bool
}

func (b *Builder) plan(ctx context.Context, req Request, base *Index) (buildPlan, error) {
	pl := buildPlan{reparse: map[string]bool{}, changed: map[string]bool{}, invalidDirs: map[string]bool{}}
	for _, f := range req.ChangedFiles {
		pl.changed[f] = true
	}
	if base == nil || req.Full {
		return pl, nil
	}
	var changed []string
	switch {
	case base.Commit == req.Ref:
	case req.ChangedFiles != nil:
		changed = req.ChangedFiles
	case b.cfg.Diff != nil:
		diff, err := b.cfg.Diff(ctx, base.Commit, req.Ref)
		if err != nil {
			b.log(ctx).Warn().Str("base", base.Commit).Str("ref", req.Ref).Err(err).Msg("diff failed, indexing the whole repository")
			return pl, nil
		}
		for _, f := range diff.Files {
			changed = append(changed, f.Path)
			pl.changed[f.Path] = true
			if f.OldPath != "" {
				changed = append(changed, f.OldPath)
			}
		}
	default:
		return pl, nil
	}
	pl.incremental = true
	for _, f := range changed {
		f = strings.TrimPrefix(f, "/")
		switch {
		case skipped(f):
		case isTestFile(f):
			pl.reparse[f] = true
		case IsConfigFile(f):
			dir := path.Dir(f)
			if dir == "." {
				dir = ""
			}
			pl.invalidDirs[dir] = true
		}
	}
	for dir := range pl.invalidDirs {
		for _, e := range base.Entries {
			if dir == "" || strings.HasPrefix(e.File, dir+"/") {
				pl.reparse[e.File] = true
			}
		}
	}
	return pl, nil
}

// persist writes the files of the index to the store.
func (b *Builder) persist(ctx context.Context, req Request, idx Index, changed map[string]bool, removed []string) error {
	byFile := map[string][]Entry{}
	var order []string
	for _, e := range idx.Entries {
		if _, ok := byFile[e.File]; !ok {
			order = append(order, e.File)
		}
		byFile[e.File] = append(byFile[e.File], e)
	}
	now := idx.BuiltAt
	rows := make([]FileRow, 0, len(order))
	for _, f := range order {
		es := byFile[f]
		row := FileRow{Path: f, Kind: dominantKind(es), LastSeenAt: now}
		links := map[ACLink]bool{}
		for _, e := range es {
			row.FlakeScore = max(row.FlakeScore, e.FlakeScore)
			ticket := e.Ticket
			if ticket == "" && changed[f] {
				ticket = req.TicketRef
			}
			if ticket == "" {
				continue
			}
			for _, ac := range e.ACRefs {
				links[ACLink{ACID: ac, TicketRef: ticket}] = true
			}
		}
		for l := range links {
			row.ACs = append(row.ACs, l)
		}
		sort.Slice(row.ACs, func(i, j int) bool {
			if row.ACs[i].ACID != row.ACs[j].ACID {
				return row.ACs[i].ACID < row.ACs[j].ACID
			}
			return row.ACs[i].TicketRef < row.ACs[j].TicketRef
		})
		rows = append(rows, row)
	}
	if err := b.cfg.Store.Remove(ctx, req.Project.ID, removed); err != nil {
		return fmt.Errorf("inventory: remove files of %s: %w", req.Project.ID, err)
	}
	if err := b.cfg.Store.Upsert(ctx, req.Project.ID, rows); err != nil {
		return fmt.Errorf("inventory: upsert files of %s: %w", req.Project.ID, err)
	}
	return nil
}

func dominantKind(es []Entry) Kind {
	count := map[Kind]int{}
	for _, e := range es {
		count[e.Kind]++
	}
	best, n := KindUnit, 0
	for k, c := range count {
		if c > n || (c == n && k < best) {
			best, n = k, c
		}
	}
	return best
}

func uniqueIDs(entries []Entry) {
	seen := map[string]bool{}
	for i := range entries {
		id := entries[i].ID
		if seen[id] {
			id = fmt.Sprintf("%s#%d", id, entries[i].Line)
			entries[i].ID = id
		}
		seen[id] = true
	}
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// buildRun carries the state of one Build.
type buildRun struct {
	b       *Builder
	req     Request
	rules   []AreaRule
	base    *Index
	dirs    map[string][]Framework
	symbols map[string]bool
	// unparsed are the files that exist but did not parse. They are neither
	// indexed nor removed: their stored row and AC links stay as they were.
	unparsed map[string]bool
}

// frameworksFor returns the frameworks of the nearest directory above file that declares any.
func (r *buildRun) frameworksFor(ctx context.Context, file string) ([]Framework, error) {
	dir := path.Dir(file)
	for {
		if dir == "." {
			dir = ""
		}
		fws, ok := r.dirs[dir]
		if !ok {
			var err error
			if fws, err = detectDir(ctx, r.b.cfg.Source, r.req.Ref, dir); err != nil {
				return nil, fmt.Errorf("inventory: detect frameworks in %q: %w", dir, err)
			}
			r.dirs[dir] = fws
		}
		if len(fws) > 0 {
			return fws, nil
		}
		if dir == "" {
			return nil, nil
		}
		dir = path.Dir(dir)
	}
}

func (r *buildRun) packages() []Package {
	out := make([]Package, 0, len(r.dirs))
	for dir, fws := range r.dirs {
		if len(fws) == 0 {
			continue
		}
		out = append(out, Package{Dir: dir, Frameworks: fws})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

// parseFile reads and parses one test file. found is false when the file is gone.
// A file that exists but does not parse comes back found with nil entries and is
// recorded in r.unparsed; a file with no tests comes back with empty, non-nil entries.
func (r *buildRun) parseFile(ctx context.Context, file string) (entries []Entry, found bool, err error) {
	src, err := r.b.cfg.Source.Get(ctx, r.req.Ref, file)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("inventory: read %s: %w", file, err)
	}
	parsed, err := r.b.parser.Parse(file, src)
	if err != nil {
		r.b.log(ctx).Warn().Str("project_id", r.req.Project.ID).Str("file", file).Err(err).Msg("test file skipped, it did not parse")
		r.unparsed[file] = true
		return nil, true, nil
	}
	pkg, err := r.frameworksFor(ctx, file)
	if err != nil {
		return nil, false, err
	}
	return r.entries(file, parsed, pkg), true, nil
}

var callSite = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*\(`)

func (r *buildRun) entries(file string, parsed Parsed, pkg []Framework) []Entry {
	fw := chooseFramework(file, parsed, pkg)
	fileAnn := readAnnotations(parsed.Header...)
	imports := relevantImports(parsed.Language, parsed.Imports)
	buildTags := tagsFromBuild(parsed.BuildTags)
	areas := areasFor(r.rules, file)

	tests := parsed.Tests
	if len(tests) == 0 && fw == FrameworkK6 {
		stem := strings.TrimSuffix(path.Base(file), path.Ext(path.Base(file)))
		tests = []RawTest{{Name: strings.TrimSuffix(stem, ".k6"), Line: 1}}
	}
	out := make([]Entry, 0, len(tests))
	for _, t := range tests {
		ann := readAnnotations(append([]string{t.Name}, t.Comments...)...)
		tags := mergeStrings(ann.Tags, lowerAll(t.Tags), fileAnn.Tags, buildTags)
		if fw == FrameworkPlaywright {
			tags = mergeStrings(tags, []string{"ui"})
		}
		annotated := firstKind(ann.Kind, fileAnn.Kind)
		if annotated == "" && t.Benchmark {
			annotated = KindPerf
		}
		ticket := ann.Ticket
		if ticket == "" {
			ticket = fileAnn.Ticket
		}
		out = append(out, Entry{
			ID: file + "::" + t.Name, File: file, Name: t.Name, Line: t.Line, Framework: fw,
			Kind:              classifyKind(file, fw, annotated, tags),
			Tags:              tags,
			Areas:             mergeStrings(ann.Areas, fileAnn.Areas, areas),
			ACRefs:            mergeStrings(ann.ACRefs, fileAnn.ACRefs),
			Ticket:            ticket,
			SymbolsReferenced: r.symbolsOf(imports, t.Body),
		})
	}
	return out
}

func (r *buildRun) symbolsOf(imports []string, body string) []string {
	set := map[string]bool{}
	for _, i := range imports {
		set[i] = true
	}
	if r.symbols != nil {
		for _, m := range callSite.FindAllStringSubmatch(body, -1) {
			if r.symbols[m[1]] {
				set[m[1]] = true
			}
		}
	}
	return keys(set)
}

func firstKind(kinds ...Kind) Kind {
	for _, k := range kinds {
		if k != "" {
			return k
		}
	}
	return ""
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

var buildTagNoise = map[string]bool{
	"linux": true, "darwin": true, "windows": true, "amd64": true, "arm64": true, "cgo": true, "ignore": true,
}

func tagsFromBuild(words []string) []string {
	var out []string
	for _, w := range words {
		if !buildTagNoise[w] && !strings.HasPrefix(w, "go1") {
			out = append(out, strings.ToLower(w))
		}
	}
	return out
}

var goStdRoots = map[string]bool{
	"archive": true, "bufio": true, "bytes": true, "cmp": true, "compress": true, "container": true, "context": true,
	"crypto": true, "database": true, "debug": true, "embed": true, "encoding": true, "errors": true, "expvar": true,
	"flag": true, "fmt": true, "go": true, "hash": true, "html": true, "image": true, "index": true, "io": true,
	"iter": true, "log": true, "maps": true, "math": true, "mime": true, "net": true, "os": true, "path": true,
	"plugin": true, "reflect": true, "regexp": true, "runtime": true, "slices": true, "sort": true, "strconv": true,
	"strings": true, "sync": true, "syscall": true, "testing": true, "text": true, "time": true, "unicode": true,
	"unique": true, "unsafe": true,
}

// relevantImports drops the imports that only say which framework or runtime the file uses.
func relevantImports(lang string, imports []string) []string {
	var out []string
	for _, imp := range imports {
		switch lang {
		case "go":
			if goStdRoots[strings.SplitN(imp, "/", 2)[0]] {
				continue
			}
		case "python":
			if root := strings.SplitN(imp, ".", 2)[0]; root == "pytest" || root == "unittest" || root == "__future__" {
				continue
			}
		case "java":
			if strings.HasPrefix(imp, "org.junit") || strings.HasPrefix(imp, "java.") || strings.HasPrefix(imp, "javax.") {
				continue
			}
		default:
			if _, isFramework := frameworkFromImports([]string{imp}); isFramework || strings.HasPrefix(imp, "node:") {
				continue
			}
		}
		out = append(out, imp)
	}
	return out
}
