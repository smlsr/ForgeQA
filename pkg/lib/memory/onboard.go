package memory

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// OnboardDoc is one repository file the scout read.
type OnboardDoc struct {
	// Path is the file's path in the repository.
	Path string
	// Content is the file text.
	Content string
}

var (
	makeTargetRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*)\s*:(?:[^=]|$)`)
	vetoRe       = regexp.MustCompile(`(?i)^(never|do not|don't|must not)\b`)
	commandRe    = regexp.MustCompile(`^(\./\S+|make|go|npm|npx|pnpm|yarn|docker|docker-compose|python3?|pytest|pip3?|uv|poetry|cargo|mvn|gradle|\./gradlew|bundle|rake|dotnet|composer|php|sbt|bazel)(\s|$)`)
	testWordRe   = regexp.MustCompile(`(?i)\b(test|tests|pytest|lint|vet|check|e2e|coverage|verify)\b`)
	runWordRe    = regexp.MustCompile(`(?i)\b(build|run|start|dev|serve|up|install|setup|compose|migrate|seed)\b`)
	testHeadRe   = regexp.MustCompile(`(?i)\btest`)
	setupHeadRe  = regexp.MustCompile(`(?i)(build|run|install|setup|set up|getting started|quick ?start|develop|usage|local)`)
)

// Onboard reads README, AGENTS.md, CONTRIBUTING and Makefile files and
// proposes what they say about running the project: Makefile targets, commands
// in fenced code blocks, and "never / do not" rules. Everything is a proposal
// with source kind onboarding; the scout calls it on setup.
func (e *Engine) Onboard(ctx context.Context, projectID string, docs []OnboardDoc) (ImportResult, error) {
	if projectID == "" {
		return ImportResult{}, fmt.Errorf("%w: project id is required", ports.ErrInvalid)
	}
	var res ImportResult
	for _, d := range docs {
		var bullets []Bullet
		switch base := strings.ToLower(path.Base(d.Path)); {
		case base == "makefile" || strings.HasSuffix(base, ".mk"):
			bullets = makeBullets(d.Content)
		case strings.HasSuffix(base, ".md"):
			bullets = docBullets(d.Content)
		default:
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: not a file the onboarding import reads", d.Path))
			continue
		}
		src := common.MemorySource{Kind: common.MemorySourceKindOnboarding, File: d.Path}
		if err := e.proposeAll(ctx, projectID, src, bullets, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func makeBullets(content string) []Bullet {
	var out []Bullet
	seen := map[string]bool{}
	for i, line := range strings.Split(content, "\n") {
		m := makeTargetRe.FindStringSubmatch(line)
		if m == nil || strings.HasPrefix(m[1], ".") || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		var section common.MemorySection
		switch {
		case testWordRe.MatchString(m[1]):
			section = common.MemorySectionTestCommands
		case runWordRe.MatchString(m[1]):
			section = common.MemorySectionBuildRun
		default:
			continue
		}
		out = append(out, Bullet{Section: section, Body: "`make " + m[1] + "`", Line: i + 1})
	}
	return out
}

func docBullets(content string) []Bullet {
	var out []Bullet
	heading := ""
	inFence := false
	seen := map[string]bool{}
	add := func(s common.MemorySection, body string, line int) {
		if key := string(s) + "|" + Normalize(body); !seen[key] {
			seen[key] = true
			out = append(out, Bullet{Section: s, Body: body, Line: line})
		}
	}
	for i, raw := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			cmd := strings.TrimSpace(strings.TrimPrefix(line, "$ "))
			if cmd == "" || strings.HasPrefix(cmd, "#") || !commandRe.MatchString(cmd) {
				continue
			}
			if s, ok := classifyCommand(heading, cmd); ok {
				add(s, "`"+cmd+"`", i+1)
			}
			continue
		}
		if m := headingRe.FindStringSubmatch(line); m != nil {
			heading = m[2]
			continue
		}
		if m := bulletRe.FindStringSubmatch(line); m != nil && vetoRe.MatchString(m[1]) {
			add(common.MemorySectionDoNot, strings.TrimSpace(m[1]), i+1)
		}
	}
	return out
}

func classifyCommand(heading, cmd string) (common.MemorySection, bool) {
	switch {
	case testWordRe.MatchString(cmd), testHeadRe.MatchString(heading):
		return common.MemorySectionTestCommands, true
	case runWordRe.MatchString(cmd), setupHeadRe.MatchString(heading):
		return common.MemorySectionBuildRun, true
	}
	return "", false
}
