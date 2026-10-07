package s07authoring

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// DefaultMaxCasesPerTicket is authoring.maxCasesPerTicket when the project sets none.
const DefaultMaxCasesPerTicket = 12

// Reasons a stage ends fail with.
const (
	// ReasonOutputOutsideScope means a skill's output path lies outside the write scope.
	ReasonOutputOutsideScope = "output_outside_scope"
	// ReasonUnknownSkill means a case names a skill the project does not have.
	ReasonUnknownSkill = "unknown_skill"
)

// Error is a rendering failure with a stable reason.
type Error struct {
	Reason   string
	Path     string
	CaseID   string
	SkillKey string
	Detail   string
}

// Error implements error.
func (e *Error) Error() string {
	msg := "s07authoring: " + e.Reason
	if e.Path != "" {
		msg += ": " + e.Path
	}
	if e.Detail != "" {
		msg += ": " + e.Detail
	}
	return msg
}

// Input is everything Build needs; it reads no port and no clock.
type Input struct {
	RunID         string
	TicketRef     string
	Plan          common.TestPlan
	StepsRevision int
	Selections    []common.StrategySelection
	Skills        []common.SkillManifest
	WriteScope    *common.WriteScope
	// RepoRoot is the checkout the write scope is judged against. Empty means the working directory.
	RepoRoot string
	Layout   Layout
	// MaxCases is authoring.maxCasesPerTicket; zero means DefaultMaxCasesPerTicket.
	MaxCases int
}

// Skipped is a plan case that gets no authoring ticket.
type Skipped struct {
	CaseID string
	Reason string
}

// Result is what Build produced.
type Result struct {
	Tickets []common.TestAuthoringTicket
	Skipped []Skipped
}

type authoredCase struct {
	c       common.TestCase
	skill   common.SkillManifest
	outputs []string
}

// families groups test kinds that one authoring run handles together, in ticket order.
var families = []struct {
	name  string
	kinds []common.TestKind
}{
	{"unit/integration", []common.TestKind{common.TestKindUnit, common.TestKindIntegration}},
	{"api", []common.TestKind{common.TestKindApi, common.TestKindContract}},
	{"ui", []common.TestKind{common.TestKindUi, common.TestKindVisual, common.TestKindA11y}},
	{"perf", []common.TestKind{common.TestKindPerf}},
	{"security", []common.TestKind{common.TestKindSecurity}},
	{"ai", []common.TestKind{common.TestKindAi}},
	{"observability", []common.TestKind{common.TestKindObservability}},
	{"voice", []common.TestKind{common.TestKindVoice}},
	{"data", []common.TestKind{common.TestKindData}},
	{"cli", []common.TestKind{common.TestKindCli}},
	{"custom", []common.TestKind{common.TestKindCustom}},
}

func familyIndex(k common.TestKind) int {
	for i, f := range families {
		if slices.Contains(f.kinds, k) {
			return i
		}
	}
	return len(families)
}

// Build renders the authoring tickets of a plan. Cases that reuse a library
// asset, are manual, sit in a selection gap, or have no skill need no authored file and get no ticket.
// When the plan has more cases than MaxCases, tickets are split by kind family
// and batched. Every output path lies inside the write scope; the first that
// does not fails the build with ReasonOutputOutsideScope.
func Build(in Input) (Result, error) {
	maxCases := in.MaxCases
	if maxCases <= 0 {
		maxCases = DefaultMaxCasesPerTicket
	}
	skills := make(map[string]common.SkillManifest, len(in.Skills))
	for _, s := range in.Skills {
		skills[s.Key] = s
	}
	sc := newScope(in.RepoRoot, in.WriteScope)
	selected := map[string]common.StrategySelection{}
	for _, s := range in.Selections {
		selected[s.CaseID] = s
	}

	var res Result
	var cases []authoredCase
	for _, c := range in.Plan.Cases {
		if reason := noAuthoring(c); reason != "" {
			res.Skipped = append(res.Skipped, Skipped{CaseID: c.ID, Reason: reason})
			continue
		}
		key := c.SkillKey
		if s, ok := selected[c.ID]; ok {
			if s.Gap {
				res.Skipped = append(res.Skipped, Skipped{CaseID: c.ID, Reason: "gap"})
				continue
			}
			if s.SkillKey != "" {
				key = s.SkillKey
			}
		}
		if key == "" {
			res.Skipped = append(res.Skipped, Skipped{CaseID: c.ID, Reason: "no_skill"})
			continue
		}
		skill, ok := skills[key]
		if !ok {
			return Result{}, &Error{Reason: ReasonUnknownSkill, CaseID: c.ID, SkillKey: key,
				Detail: fmt.Sprintf("case %s names skill %q, which the project does not have", c.ID, key)}
		}
		outputs, err := caseOutputs(sc, in.Layout, skill, c)
		if err != nil {
			return Result{}, err
		}
		cases = append(cases, authoredCase{c: c, skill: skill, outputs: outputs})
	}

	n := 0
	for _, group := range split(cases, maxCases) {
		n++
		t := render(in, group, n)
		if n == 1 {
			t.Outputs = appendCI(t.Outputs, sc, in.Layout)
		}
		res.Tickets = append(res.Tickets, t)
	}
	return res, nil
}

func noAuthoring(c common.TestCase) string {
	switch {
	case c.Decision == common.DecisionReuse:
		return "reuse"
	case c.Kind == common.TestKindManual:
		return "manual"
	}
	return ""
}

// split returns one group when the cases fit in a ticket. Otherwise it groups
// by kind family, in family order, and cuts each group into batches of max.
func split(cases []authoredCase, maxCases int) [][]authoredCase {
	if len(cases) == 0 {
		return nil
	}
	if len(cases) <= maxCases {
		return [][]authoredCase{cases}
	}
	byFamily := map[int][]authoredCase{}
	for _, ac := range cases {
		i := familyIndex(ac.c.Kind)
		byFamily[i] = append(byFamily[i], ac)
	}
	idx := make([]int, 0, len(byFamily))
	for i := range byFamily {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var out [][]authoredCase
	for _, i := range idx {
		out = append(out, slices.Collect(slices.Chunk(byFamily[i], maxCases))...)
	}
	return out
}

func render(in Input, group []authoredCase, n int) common.TestAuthoringTicket {
	t := common.TestAuthoringTicket{
		ID:        fmt.Sprintf("Q-%s-%d", in.TicketRef, n),
		RunID:     in.RunID,
		TicketRef: in.TicketRef,
		Inputs:    []string{},
		Outputs:   []string{},
		ACs:       []string{},
		Tests:     []string{},
		SkillKeys: []string{},
	}
	t.Inputs = append(t.Inputs, "plan: run "+in.RunID)
	if in.StepsRevision > 0 {
		t.Inputs = append(t.Inputs, fmt.Sprintf("steps: revision %d", in.StepsRevision))
	}
	skillSeen := map[string]bool{}
	outSeen := map[string]bool{}
	var commands, evidence []string
	for _, ac := range group {
		t.Inputs = append(t.Inputs, "case: "+ac.c.ID)
		t.Tests = append(t.Tests, ac.c.ID)
		t.ACs = append(t.ACs, fmt.Sprintf("Case %s has a test named after its AC (%s)", ac.c.ID, strings.Join(ac.c.ACIDs, ", ")))
		for _, o := range ac.outputs {
			if !outSeen[o] {
				outSeen[o] = true
				t.Outputs = append(t.Outputs, o)
			}
		}
		if skillSeen[ac.skill.Key] {
			continue
		}
		skillSeen[ac.skill.Key] = true
		t.SkillKeys = append(t.SkillKeys, ac.skill.Key)
		if cmd := ac.skill.Execution.Command; cmd != "" {
			commands = append(commands, cmd)
		}
		if req := ac.skill.EvidenceRules.Required; len(req) > 0 {
			evidence = append(evidence, fmt.Sprintf("%s: %s", ac.skill.Key, strings.Join(req, ", ")))
		}
	}
	sort.Strings(t.SkillKeys)
	for _, k := range t.SkillKeys {
		t.Inputs = append(t.Inputs, fmt.Sprintf("skill: %s (skills/%s/SKILL.md)", k, k))
	}
	sort.Strings(t.Outputs)
	t.ACs = append(t.ACs, "`forge-qa integrity` passes")
	if len(commands) > 0 {
		t.ACs = append(t.ACs, "The authored subset is green locally: "+strings.Join(codeSpans(commands), ", "))
	} else {
		t.ACs = append(t.ACs, "The authored subset is green locally")
	}
	if len(evidence) > 0 {
		t.ACs = append(t.ACs, "Evidence rules are satisfied ("+strings.Join(evidence, "; ")+")")
	} else {
		t.ACs = append(t.ACs, "Evidence rules of the skills are satisfied")
	}
	return t
}

func codeSpans(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, "`"+s+"`")
		}
	}
	return out
}

func appendCI(outputs []string, sc scope, l Layout) []string {
	if l.CI == "" || !sc.contains(l.CI) || slices.Contains(outputs, l.CI) {
		return outputs
	}
	out := append(outputs, l.CI)
	sort.Strings(out)
	return out
}

// caseOutputs returns the exact files the author writes for one case: the test
// file the skill's outputPaths and the write scope allow, plus a fixture file
// when the case carries data and the scope allows the fixtures directory.
func caseOutputs(sc scope, l Layout, skill common.SkillManifest, c common.TestCase) ([]string, error) {
	var outs []string
	if len(skill.OutputPaths) > 0 {
		p, err := testPath(sc, l, skill, c)
		if err != nil {
			return nil, err
		}
		outs = append(outs, p)
	}
	if strings.TrimSpace(c.Data) != "" {
		dir := l.Fixtures
		if dir == "" {
			dir = "tests/fixtures"
		}
		if p := path.Join(dir, slug(c.ID)+".json"); sc.contains(p) {
			outs = append(outs, p)
		}
	}
	return outs, nil
}

func testPath(sc scope, l Layout, skill common.SkillManifest, c common.TestCase) (string, error) {
	if c.Path != "" {
		p, ok := cleanRel(c.Path)
		if !ok || !sc.contains(p) {
			return "", outside(c, skill, c.Path)
		}
		return p, nil
	}
	lang := language(skill, l)
	first := ""
	for _, glob := range skill.OutputPaths[lang] {
		cand := concretize(glob, lang, c, l)
		if cand == "" {
			continue
		}
		if first == "" {
			first = cand
		}
		if sc.contains(cand) {
			return cand, nil
		}
	}
	if first == "" {
		first = strings.Join(skill.OutputPaths[lang], ", ")
	}
	return "", outside(c, skill, first)
}

func outside(c common.TestCase, skill common.SkillManifest, p string) *Error {
	return &Error{Reason: ReasonOutputOutsideScope, Path: p, CaseID: c.ID, SkillKey: skill.Key,
		Detail: fmt.Sprintf("skill %s writes %s for case %s, outside the write scope", skill.Key, p, c.ID)}
}

var defaultLanguages = []string{"go", "typescript", "javascript", "node", "python", "java", "kotlin", "bash"}

// language picks the language of a skill's outputPaths: the project's
// preferred languages first, then the skill's own order, then a fixed order.
func language(skill common.SkillManifest, l Layout) string {
	var have []string
	for _, lang := range skill.Languages {
		if _, ok := skill.OutputPaths[lang]; ok {
			have = append(have, lang)
		}
	}
	rest := make([]string, 0, len(skill.OutputPaths))
	for lang := range skill.OutputPaths {
		if !slices.Contains(have, lang) {
			rest = append(rest, lang)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		ri, rj := rank(rest[i]), rank(rest[j])
		if ri != rj {
			return ri < rj
		}
		return rest[i] < rest[j]
	})
	have = append(have, rest...)
	for _, pref := range l.Languages {
		if slices.Contains(have, pref) {
			return pref
		}
	}
	if len(have) == 0 {
		return ""
	}
	return have[0]
}

func rank(lang string) int {
	if i := slices.Index(defaultLanguages, lang); i >= 0 {
		return i
	}
	return len(defaultLanguages)
}

var extensions = map[string]string{
	"go": "_test.go", "typescript": ".spec.ts", "javascript": ".test.js", "node": ".test.js",
	"python": "_test.py", "java": "Test.java", "kotlin": "Test.kt", "bash": ".sh",
}

// concretize turns one outputPaths glob into the file of case c. The static
// leading directories are kept; a file-name pattern gets the case slug in place
// of *; a bare directory glob gets a file named after the case and language.
func concretize(glob, lang string, c common.TestCase, l Layout) string {
	glob = cleanGlob(glob)
	if glob == "" {
		return ""
	}
	if !strings.ContainsAny(glob, "*?[") {
		if strings.Contains(path.Base(glob), ".") {
			return glob
		}
		return path.Join(glob, slug(c.ID)+extension(lang, c.Kind))
	}
	segs := strings.Split(glob, "/")
	var dir []string
	i := 0
	for ; i < len(segs) && !strings.ContainsAny(segs[i], "*?["); i++ {
		dir = append(dir, segs[i])
	}
	rest := segs[i:]
	file := slug(c.ID) + extension(lang, c.Kind)
	if last := rest[len(rest)-1]; last != "**" && strings.Contains(last, "*") {
		file = strings.ReplaceAll(last, "*", slug(c.ID))
		rest = rest[:len(rest)-1]
	}
	for _, seg := range rest {
		if seg != "**" {
			dir = append(dir, strings.ReplaceAll(seg, "*", slug(c.ID)))
		}
	}
	base := path.Join(dir...)
	if d, ok := l.Dirs[lang]; ok && d != "" && globMatch(glob, path.Join(d, file)) {
		base = d
	}
	return path.Join(base, file)
}

func extension(lang string, kind common.TestKind) string {
	if kind == common.TestKindData {
		return ".json"
	}
	if e, ok := extensions[lang]; ok {
		return e
	}
	return ".test"
}

// slug turns a case id into a file-name stem: lower case, a-z and 0-9, with _ between runs of anything else.
func slug(id string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(id) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if sep && b.Len() > 0 {
				b.WriteByte('_')
			}
			sep = false
			b.WriteRune(r)
			continue
		}
		sep = true
	}
	if b.Len() == 0 {
		return "case"
	}
	return b.String()
}
