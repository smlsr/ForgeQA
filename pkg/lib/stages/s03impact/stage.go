package s03impact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// Bundle files written by the stage.
const (
	ImpactBundleName = "03-impact.json"
	AreasBundleName  = "03-areas.json"
)

// DefaultDepth is how many hops the call and import graphs are walked.
const DefaultDepth = 2

// Options wire the stage. Only Source is required.
type Options struct {
	// Source opens the repository under test.
	Source Source
	// Parser reads source files. Nil means code.DefaultParser.
	Parser code.Parser
	// Areas returns the area rules of a project. Nil reads .forge/qa/areas.yaml
	// from the head tree; the composition root supplies the qa_areas rows.
	Areas func(ctx context.Context, projectID string, head fs.FS) ([]AreaRule, error)
	// Components maps an area slug to the tracker component set with its label.
	// An entry replaces the component of the same area in the area rules.
	Components map[string]string
	// SharedModuleGlobs replaces DefaultSharedModuleGlobs (config sharedModuleGlobs).
	SharedModuleGlobs []string
	// APIDiffer overrides the OpenAPI differ. Nil uses oasdiff when its binary
	// runs and the built-in differ otherwise.
	APIDiffer APIDiffer
	// OasdiffBin and Runner locate and run the oasdiff and ripgrep binaries.
	OasdiffBin string
	Runner     code.Runner
	// EnvURL returns the base URL of the run's environment. With Fetch it lets
	// the stage read a live /openapi.json when the repository holds no spec.
	EnvURL func(ctx context.Context, rc *pipeline.RunContext) string
	Fetch  FetchFunc
	// DryRun logs tracker writes instead of making them.
	DryRun bool
	// Depth overrides DefaultDepth.
	Depth int
}

// Output is the S03 stage document: the P-003 ImpactOutput plus what S10's gate
// and the planner read.
type Output struct {
	common.ImpactOutput
	// DiffAvailable is false when the run has no branch, commit or pull request.
	DiffAvailable bool `json:"diffAvailable"`
	// APIBreaking is true when an operation is breaking or removed. S10 reads it.
	APIBreaking bool `json:"apiBreaking"`
	// Seeds are the ticket-text starting points.
	Seeds Seeds `json:"seeds"`
	// Warnings are non-fatal problems, for example a spec that did not parse.
	Warnings []string `json:"warnings,omitempty"`
}

type impactDoc struct {
	Impact        common.ImpactSet `json:"impact"`
	DiffAvailable bool             `json:"diffAvailable"`
	APIBreaking   bool             `json:"apiBreaking"`
	Seeds         Seeds            `json:"seeds"`
	Warnings      []string         `json:"warnings,omitempty"`
}

// Stage is stage S03. It implements pipeline.Stage.
type Stage struct{ opts Options }

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S03 stage.
func New(opts Options) (*Stage, error) {
	if opts.Source == nil {
		return nil, errors.New("s03impact: a workspace source is required")
	}
	if opts.Depth <= 0 {
		opts.Depth = DefaultDepth
	}
	if opts.SharedModuleGlobs == nil {
		opts.SharedModuleGlobs = DefaultSharedModuleGlobs
	}
	return &Stage{opts: opts}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS03 }

// Run implements pipeline.Stage.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	ws, err := s.opts.Source.Open(ctx, rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	var cost int64

	text := ticketText(rc.Ticket)
	seeds := ExtractSeeds(text)
	if seeds.Count() < minRegexSeeds && rc.Adapters.Models != nil && strings.TrimSpace(text) != "" {
		ms, c, err := modelSeeds(ctx, rc.Adapters.Models, rc.Run.ID, text)
		if err != nil {
			return pipeline.StageOutput{}, err
		}
		seeds, cost = merge(seeds, ms), cost+c
	}

	indexer := &code.Indexer{Parser: s.opts.Parser, Store: rc.Adapters.ObjectStore, Namespace: rc.Run.ProjectID}
	loaded, err := indexer.Load(ctx, ws.Commit, ws.Head)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	if loaded.CacheErr != nil {
		rc.Logger.Warn().Err(loaded.CacheErr).Msg("s03 symbol index cache unavailable")
	}
	ix := loaded.Index

	patches := patchesOf(ws)
	patchByPath := make(map[string]*FilePatch, len(patches))
	changedFiles := map[string]bool{}
	for _, p := range patches {
		patchByPath[p.Path] = p
		changedFiles[p.Path] = true
	}

	changedSyms := changedSymbols(ix, patches)
	seedFiles, seedSyms := resolveSeeds(ctx, s.opts.Runner, ws, ix, seeds)

	var walkFiles []string
	for f := range changedFiles {
		if _, ok := ix.File(f); ok {
			walkFiles = append(walkFiles, f)
		}
	}
	for _, f := range seedFiles {
		if _, ok := ix.File(f); ok {
			walkFiles = append(walkFiles, f)
		}
	}
	reach := ix.Walk(sortedUnique(walkFiles), append(append([]code.Symbol(nil), changedSyms...), seedSyms...), s.opts.Depth)

	touched := sortedUnique(append(keys(changedFiles), seedFiles...))
	impactFiles := sortedUnique(append(append([]string(nil), touched...), reach.Files...))
	impactSet := setOf(impactFiles)

	var symbols []string
	for _, sym := range reach.Symbols {
		symbols = append(symbols, sym.Qualified())
	}

	var live [][]byte
	if s.opts.EnvURL != nil {
		if base := strings.TrimRight(s.opts.EnvURL(ctx, rc), "/"); base != "" && len(discoverSpecs(ws.Head, projectOpenAPI(rc.Project))) == 0 {
			fetch := s.opts.Fetch
			if fetch == nil {
				fetch = HTTPFetch
			}
			if data, err := fetch(ctx, base+"/openapi.json"); err == nil {
				live = append(live, data)
			} else {
				rc.Logger.Warn().Err(err).Msg("s03 live OpenAPI unavailable")
			}
		}
	}
	api := s.apiImpact(ctx, rc.Project, ws, patchByPath, seeds, live)

	entities := schemaEntities(ws.Head, patches, changedSyms)
	if len(seeds.Tables) > 0 {
		declared := declaredTables(ws.Head)
		for _, t := range seeds.Tables {
			if declared[t] {
				entities = append(entities, t)
			}
		}
	}

	var voicePaths []string
	if rc.Project != nil && rc.Project.Voice != nil {
		voicePaths = rc.Project.Voice.Paths
	}

	impact := common.ImpactSet{
		Files:          impactFiles,
		Symbols:        sortedUnique(symbols),
		Services:       services(impactFiles),
		APIOperations:  api.Ops,
		SchemaEntities: sortedUnique(entities),
		Integrations:   integrations(ws.Head, impactFiles),
		UIRoutes:       uiRoutes(ws.Head, ix, impactSet, changedFiles),
		VoiceSurfaces:  voiceSurfaces(impactFiles, voicePaths),
		ConfigKeys:     configKeys(patches),
		SharedModules:  sharedModules(touched, s.opts.SharedModuleGlobs),
	}

	areas, rules, areaCost, err := s.tagAreas(ctx, rc, ws, text, touched, impact, api.Tags)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	cost += areaCost
	if rc.Ticket != nil {
		if err := writeLabels(ctx, rc.Adapters.Tracker, rc.Ticket.Key, areas.Applied, componentsFor(rules, s.opts.Components), s.opts.DryRun, rc.Logger); err != nil {
			return pipeline.StageOutput{}, err
		}
	}

	out := Output{
		ImpactOutput:  common.ImpactOutput{Impact: impact, Areas: areas},
		DiffAvailable: ws.DiffAvailable,
		APIBreaking:   api.Breaking,
		Seeds:         seeds,
		Warnings:      api.Warnings,
	}
	if err := s.writeBundle(ctx, rc, out); err != nil {
		return pipeline.StageOutput{}, err
	}
	rc.Logger.Info().Bool("diff_available", ws.DiffAvailable).Int("files", len(impact.Files)).Int("symbols", len(impact.Symbols)).
		Int("api_operations", len(impact.APIOperations)).Bool("api_breaking", api.Breaking).
		Int("areas_applied", len(areas.Applied)).Int("areas_proposed", len(areas.Proposed)).Bool("index_cached", loaded.Cached).
		Msg("s03 impact computed")
	return pipeline.StageOutput{Output: out, CostUSDMicros: cost}, nil
}

func (s *Stage) writeBundle(ctx context.Context, rc *pipeline.RunContext, out Output) error {
	w := rc.Adapters.BundleWriter
	if w == nil {
		return nil
	}
	doc, err := json.Marshal(impactDoc{Impact: out.Impact, DiffAvailable: out.DiffAvailable, APIBreaking: out.APIBreaking, Seeds: out.Seeds, Warnings: out.Warnings})
	if err != nil {
		return fmt.Errorf("s03impact: marshal impact: %w", err)
	}
	if _, err := w.PutStage(ctx, rc.Run.ID, ImpactBundleName, doc); err != nil {
		return fmt.Errorf("s03impact: write %s: %w", ImpactBundleName, err)
	}
	areas, err := json.Marshal(out.Areas)
	if err != nil {
		return fmt.Errorf("s03impact: marshal areas: %w", err)
	}
	if _, err := w.PutStage(ctx, rc.Run.ID, AreasBundleName, areas); err != nil {
		return fmt.Errorf("s03impact: write %s: %w", AreasBundleName, err)
	}
	return nil
}

func (s *Stage) tagAreas(ctx context.Context, rc *pipeline.RunContext, ws Workspace, text string, touched []string, impact common.ImpactSet, tags []string) (common.AreaTags, []AreaRule, int64, error) {
	var rules []AreaRule
	var err error
	if s.opts.Areas != nil {
		rules, err = s.opts.Areas(ctx, rc.Run.ProjectID, ws.Head)
	} else if data, rerr := readSmall(ws.Head, areasConfigPath); rerr == nil {
		rules, err = ParseAreaRules(data)
	}
	if err != nil {
		return common.AreaTags{}, nil, 0, err
	}
	if len(rules) == 0 {
		return common.AreaTags{}, nil, 0, nil
	}
	syms := append([]string(nil), impact.Symbols...)
	for _, q := range impact.Symbols {
		if i := strings.LastIndexByte(q, '.'); i >= 0 {
			syms = append(syms, q[i+1:])
		}
	}
	areas, left := tagByRules(rules, areaFacts{Paths: touched, Symbols: syms, Tags: tags, Text: text})
	var cost int64
	if rc.Adapters.Models != nil {
		applied, proposed, c, err := tagByModel(ctx, rc.Adapters.Models, rc.Run.ID, text, impact, left)
		if err != nil {
			return common.AreaTags{}, nil, 0, err
		}
		areas.Applied = append(areas.Applied, applied...)
		areas.Proposed = append(areas.Proposed, proposed...)
		cost = c
	}
	sortTags(areas.Applied)
	sortTags(areas.Proposed)
	return areas, rules, cost, nil
}

// componentsFor maps an area slug to its tracker component: the area's own
// configured component, replaced by the Options.Components entry when set.
func componentsFor(rules []AreaRule, override map[string]string) map[string]string {
	out := make(map[string]string, len(rules)+len(override))
	for _, r := range rules {
		if r.Component != "" {
			out[r.Slug] = r.Component
		}
	}
	for slug, c := range override {
		out[slug] = c
	}
	return out
}

func projectOpenAPI(p *common.ProjectConfig) []string {
	if p == nil {
		return nil
	}
	return p.OpenAPI
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func setOf(in []string) map[string]bool {
	m := make(map[string]bool, len(in))
	for _, v := range in {
		m[v] = true
	}
	return m
}

// patchesOf reads the changed files of the workspace: from the patch when it
// has one, from the name list otherwise.
func patchesOf(ws Workspace) []*FilePatch {
	if !ws.DiffAvailable {
		return nil
	}
	patches := ParsePatch(ws.Patch)
	if len(patches) > 0 || len(ws.Files) == 0 {
		return patches
	}
	for _, f := range ws.Files {
		status := f.Status
		if status == "" {
			status = "M"
		}
		patches = append(patches, &FilePatch{Path: f.Path, OldPath: f.OldPath, Status: strings.ToUpper(status[:1]), NamesOnly: true})
	}
	return patches
}

// changedSymbols maps the changed lines of every code file to the symbols they fall in.
func changedSymbols(ix *code.Index, patches []*FilePatch) []code.Symbol {
	var out []code.Symbol
	seen := map[string]bool{}
	add := func(syms []code.Symbol) {
		for _, s := range syms {
			k := s.File + "\x00" + s.Qualified()
			if !seen[k] {
				seen[k] = true
				out = append(out, s)
			}
		}
	}
	for _, p := range patches {
		if p.Status == "D" {
			continue
		}
		f, ok := ix.File(p.Path)
		if !ok {
			continue
		}
		if p.Whole() || p.NamesOnly {
			add(f.Symbols)
			continue
		}
		for _, r := range p.Ranges {
			add(ix.SymbolsInRange(p.Path, r.Start, r.End))
		}
	}
	return out
}

var reStaticPrefix = regexp.MustCompile(`^[^{:]*`)

// resolveSeeds keeps the seeds that exist in the repository: files that are
// there, symbols the index defines, and the files that mention an endpoint's
// literal path.
func resolveSeeds(ctx context.Context, runner code.Runner, ws Workspace, ix *code.Index, seeds Seeds) (files []string, syms []code.Symbol) {
	for _, f := range seeds.Files {
		if info, err := fs.Stat(ws.Head, f); err == nil && !info.IsDir() {
			files = append(files, f)
			continue
		}
		base := path.Base(f)
		if strings.Contains(f, "/") {
			continue
		}
		for _, cand := range ix.Files() {
			if path.Base(cand) == base {
				files = append(files, cand)
			}
		}
	}
	for _, name := range seeds.Symbols {
		if len(name) < 3 {
			continue
		}
		found := ix.SymbolsNamed(name)
		if len(found) == 0 {
			if i := strings.LastIndexByte(name, '.'); i >= 0 {
				found = ix.SymbolsNamed(name[i+1:])
			}
		}
		if len(found) > 0 && len(found) <= 5 {
			syms = append(syms, found...)
		}
	}
	for _, ep := range seeds.Endpoints {
		_, p := splitEndpoint(ep)
		prefix := reStaticPrefix.FindString(p)
		if len(strings.Trim(prefix, "/")) < 3 {
			continue
		}
		matches := searchLiteral(ctx, runner, ws, prefix)
		for _, m := range matches {
			if _, ok := code.LanguageOf(m.File); ok {
				files = append(files, m.File)
			}
		}
	}
	return sortedUnique(files), syms
}

func searchLiteral(ctx context.Context, runner code.Runner, ws Workspace, lit string) []code.Match {
	pattern := regexp.QuoteMeta(lit)
	if ws.Dir != "" {
		rg := code.Ripgrep{Runner: runner}
		if rg.Available(ctx) {
			if m, err := rg.Search(ctx, ws.Dir, pattern, nil, 50); err == nil {
				return m
			}
		}
	}
	m, _ := code.SearchFS(ws.Head, pattern, 50)
	return m
}
