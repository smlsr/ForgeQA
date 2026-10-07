package s07authoring

import (
	"path"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Layout is the repository layout the project's MEMORY conventions section
// declares. A convention line is `layout.<key>: <value>`:
//
//	layout.languages: go, typescript     preferred languages, first match wins
//	layout.go: internal/orders           directory for tests of that language
//	layout.fixtures: tests/fixtures      directory for fixture and data files
//	layout.ci: .github/workflows/qa.yml  CI config the authoring may change
//
// A directory is used only when the skill's outputPaths cover it; fixtures and
// CI paths are listed only when the write scope allows them.
type Layout struct {
	Languages []string
	Dirs      map[string]string
	Fixtures  string
	CI        string
}

const layoutPrefix = "layout."

// ParseLayout reads the layout lines of the active conventions entries.
func ParseLayout(memory []common.MemoryEntry) Layout {
	l := Layout{Dirs: map[string]string{}}
	for _, e := range memory {
		if e.Section != common.MemorySectionConventions {
			continue
		}
		if e.Status != "" && e.Status != common.MemoryStatusActive {
			continue
		}
		for _, line := range strings.Split(e.Body, "\n") {
			l.add(line)
		}
	}
	return l
}

func (l *Layout) add(line string) {
	line = strings.Trim(strings.TrimSpace(line), "-*` ")
	if !strings.HasPrefix(strings.ToLower(line), layoutPrefix) {
		return
	}
	key, val, ok := strings.Cut(line[len(layoutPrefix):], ":")
	if !ok {
		return
	}
	key, val = strings.ToLower(strings.TrimSpace(key)), strings.Trim(strings.TrimSpace(val), "` ")
	if val == "" {
		return
	}
	switch key {
	case "languages":
		for _, lang := range strings.Split(val, ",") {
			if lang = strings.ToLower(strings.TrimSpace(lang)); lang != "" {
				l.Languages = append(l.Languages, lang)
			}
		}
	case "fixtures":
		l.Fixtures = cleanDir(val)
	case "ci":
		if c, ok := cleanRel(val); ok {
			l.CI = c
		}
	default:
		l.Dirs[key] = cleanDir(val)
	}
}

func cleanDir(p string) string {
	c, ok := cleanRel(p)
	if !ok {
		return ""
	}
	return path.Clean(c)
}
