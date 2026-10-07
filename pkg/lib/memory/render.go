package memory

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RepoMemoryPath is where the project's MEMORY.md lives in its repository.
const RepoMemoryPath = ".forge/qa/MEMORY.md"

var (
	// footnoteRe matches the provenance footnote Render appends to a bullet.
	footnoteRe = regexp.MustCompile(`\s*\[(?:human|scout|clarification|run_learning|import|onboarding|decision|unknown)(?:,[^\]\n]*)?\]\s*$`)
	bulletRe   = regexp.MustCompile(`^[-*+]\s+(.*)$`)
	headingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
)

// headingAliases maps headings found in hand-written MEMORY.md files to sections.
var headingAliases = map[string]common.MemorySection{
	"overview":                common.MemorySectionPurpose,
	"services_topology":       common.MemorySectionServices,
	"topology":                common.MemorySectionServices,
	"seed_data_and_fixtures":  common.MemorySectionDataAndFixtures,
	"seed_and_data":           common.MemorySectionDataAndFixtures,
	"data_fixtures":           common.MemorySectionDataAndFixtures,
	"test_command":            common.MemorySectionTestCommands,
	"known_flaky_tests":       common.MemorySectionKnownFlakes,
	"do_not_rules":            common.MemorySectionDoNot,
	"build_and_run":           common.MemorySectionBuildRun,
	"environment":             common.MemorySectionEnvironments,
	"decision":                common.MemorySectionDecisions,
	"clarifications":          common.MemorySectionQaAnswers,
	"qa_answers_clarified":    common.MemorySectionQaAnswers,
	"strategy":                common.MemorySectionStrategies,
	"convention":              common.MemorySectionConventions,
	"glossary_of_terms":       common.MemorySectionGlossary,
	"observability":           common.MemorySectionObserve,
	"purpose_and_description": common.MemorySectionPurpose,
}

// sectionOf maps a heading to a memory section.
func sectionOf(heading string) (common.MemorySection, bool) {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(heading) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if sep && b.Len() > 0 {
				b.WriteByte('_')
			}
			sep = false
			b.WriteRune(r)
		} else {
			sep = true
		}
	}
	key := b.String()
	if s := common.MemorySection(key); s.Valid() {
		return s, true
	}
	s, ok := headingAliases[key]
	return s, ok
}

// Bullet is one fact found in a MEMORY.md file.
type Bullet struct {
	Section common.MemorySection
	Body    string
	Line    int
}

// ParseMarkdown reads a MEMORY.md. Every bullet under a heading that names a
// memory section (or a known alias) is a fact; a trailing provenance footnote
// is dropped, and indented lines continue the bullet above. Text under an
// unknown heading, bullets before any heading and prose that is not a bullet
// come back as warnings, never as facts.
func ParseMarkdown(markdown string) ([]Bullet, []string) {
	var (
		out         []Bullet
		warnings    []string
		section     common.MemorySection
		known       bool
		skipped     int
		skipFrom    string
		skipLine    int
		skipPending bool
		cur         *Bullet
		inFence     bool
	)
	flushSkipped := func() {
		if skipPending {
			warnings = append(warnings, fmt.Sprintf("line %d: unknown heading %q is not a memory section; %d bullet(s) skipped", skipLine, skipFrom, skipped))
		}
		skipped, skipPending = 0, false
	}
	flush := func() {
		if cur == nil {
			return
		}
		body := strings.TrimSpace(footnoteRe.ReplaceAllString(strings.TrimSpace(cur.Body), ""))
		if body != "" {
			cur.Body = body
			out = append(out, *cur)
		}
		cur = nil
	}
	hadHeading := false
	for i, raw := range strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence {
			if m := headingRe.FindStringSubmatch(line); m != nil {
				flush()
				if len(m[1]) != 2 {
					continue
				}
				flushSkipped()
				hadHeading = true
				section, known = sectionOf(m[2])
				if !known {
					skipFrom, skipLine, skipPending = m[2], i+1, true
				}
				continue
			}
		}
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "<!--"):
			flush()
		case bulletRe.MatchString(line) && !inFence:
			flush()
			text := bulletRe.FindStringSubmatch(line)[1]
			switch {
			case !hadHeading:
				warnings = append(warnings, fmt.Sprintf("line %d: bullet before any section heading skipped", i+1))
			case !known:
				skipped++
			default:
				cur = &Bullet{Section: section, Body: text, Line: i + 1}
			}
		case cur != nil && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t") || inFence):
			cur.Body += "\n" + trimmed
		case known && !inFence:
			flush()
			warnings = append(warnings, fmt.Sprintf("line %d: text outside a bullet ignored", i+1))
		}
	}
	flush()
	flushSkipped()
	return out, warnings
}

// ImportResult is what an import or a repo sync produced.
type ImportResult struct {
	// Proposals are the entries the import created or whose confidence it raised.
	Proposals []common.MemoryEntry
	// Unchanged counts facts that already exist as live entries.
	Unchanged int
	// Warnings lists what could not be read.
	Warnings []string
}

// Import reads a MEMORY.md and proposes every bullet under a recognised
// section (source kind import, file set to file). A bullet that already
// exists is not proposed again.
func (e *Engine) Import(ctx context.Context, projectID, markdown, file string) (ImportResult, error) {
	if projectID == "" {
		return ImportResult{}, fmt.Errorf("%w: project id is required", ports.ErrInvalid)
	}
	bullets, warnings := ParseMarkdown(markdown)
	res := ImportResult{Warnings: warnings}
	src := common.MemorySource{Kind: common.MemorySourceKindImport, File: file}
	if err := e.proposeAll(ctx, projectID, src, bullets, &res); err != nil {
		return res, err
	}
	return res, nil
}

func (e *Engine) proposeAll(ctx context.Context, projectID string, src common.MemorySource, bullets []Bullet, res *ImportResult) error {
	for _, b := range bullets {
		s := src
		got, out, err := e.propose(ctx, common.MemoryEntry{ProjectID: projectID, Section: b.Section, Body: b.Body, Source: &s})
		if err != nil {
			return fmt.Errorf("memory: propose line %d: %w", b.Line, err)
		}
		if out == outcomeUnchanged {
			res.Unchanged++
			continue
		}
		res.Proposals = append(res.Proposals, got)
	}
	return nil
}

// Render writes the project's active entries as MEMORY.md: sections in the
// fixed order of FORGEQA/spec/MEMORY.md, entries of a section in creation
// order, each bullet ending in a provenance footnote such as [human] or
// [run_learning, 01RUN]. Sections without an active entry are left out.
func (e *Engine) Render(ctx context.Context, projectID string) (string, error) {
	if projectID == "" {
		return "", fmt.Errorf("%w: project id is required", ports.ErrInvalid)
	}
	e.mu.Lock()
	entries, err := e.freshLocked(ctx, projectID)
	e.mu.Unlock()
	if err != nil {
		return "", err
	}
	return renderEntries(projectID, entries), nil
}

func renderEntries(projectID string, entries []common.MemoryEntry) string {
	bySection := map[common.MemorySection][]common.MemoryEntry{}
	for _, en := range entries {
		if en.Status == common.MemoryStatusActive {
			bySection[en.Section] = append(bySection[en.Section], en)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# QA MEMORY — %s (rendered by forge-qa; edit here when sync: both, or in the console)\n", projectID)
	for _, s := range common.MemorySection("").Values() {
		list := bySection[s]
		if len(list) == 0 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		fmt.Fprintf(&b, "\n## %s\n", s)
		for _, en := range list {
			lines := strings.Split(strings.TrimSpace(en.Body), "\n")
			b.WriteString("- " + strings.TrimSpace(lines[0]))
			for _, l := range lines[1:] {
				b.WriteString("\n  " + strings.TrimSpace(l))
			}
			fmt.Fprintf(&b, " [%s]\n", provenance(en.Source))
		}
	}
	return b.String()
}
