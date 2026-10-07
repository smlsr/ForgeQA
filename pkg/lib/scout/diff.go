package scout

import (
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// singleValued sections hold one value: a different proposal is a conflict.
var singleValued = map[string]bool{
	string(common.MemorySectionBuildRun): true,
	string(common.MemorySectionPurpose):  true,
}

// diffOne compares a proposal with what the project already has.
func diffOne(c candidate, ex Existing) DiffEntry {
	e := DiffEntry{Kind: c.Kind, Section: c.Section, Key: c.key, State: DiffNew, Proposed: c.Body}
	switch c.Kind {
	case kindMemory:
		return diffMemory(c, ex, e)
	case kindArea:
		return diffList(e, ex.Areas, c.key)
	case kindEnvironment:
		return diffList(e, ex.Environments, c.key)
	case kindSkill:
		return diffList(e, ex.Skills, c.key)
	case kindTestCommand:
		return diffList(e, ex.TestCommands, c.key)
	case kindConnector:
		return diffConnector(e, ex.Connectors, c.Body)
	}
	return e
}

func diffList(e DiffEntry, existing []string, key string) DiffEntry {
	for _, v := range existing {
		if normalize(v) == normalize(key) {
			e.State = DiffUnchanged
			return e
		}
	}
	return e
}

// diffConnector treats "scm: github" and "scm: bitbucket" as the same setting.
func diffConnector(e DiffEntry, existing []string, body string) DiffEntry {
	kind, _, _ := strings.Cut(body, ":")
	for _, v := range existing {
		if normalize(v) == normalize(body) {
			e.State = DiffUnchanged
			return e
		}
		if k, _, _ := strings.Cut(v, ":"); normalize(k) == normalize(kind) {
			e.State, e.Current = DiffConflict, v
		}
	}
	return e
}

func diffMemory(c candidate, ex Existing, e DiffEntry) DiffEntry {
	var current []string
	for _, m := range ex.Memory {
		if string(m.Section) != c.Section || (m.Status != common.MemoryStatusActive && m.Status != common.MemoryStatusProposed) {
			continue
		}
		current = append(current, memoryLines(m.Body)...)
	}
	for _, l := range current {
		if normalize(l) == normalize(c.Body) {
			e.State = DiffUnchanged
			return e
		}
	}
	switch {
	case c.keyed:
		for _, l := range current {
			if startsWithKey(l, c.key) {
				e.State, e.Current = DiffConflict, l
				return e
			}
		}
	case singleValued[c.Section] && len(current) > 0:
		e.State, e.Current = DiffConflict, strings.Join(current, "\n")
	}
	return e
}

func startsWithKey(line, key string) bool {
	l, k := normalize(line), normalize(key)
	if !strings.HasPrefix(l, k) {
		return false
	}
	rest := l[len(k):]
	return rest == "" || strings.ContainsAny(rest[:1], " :(;,")
}

// memoryLines splits an entry body into lines without list markers.
func memoryLines(body string) []string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(l)
		l = strings.TrimSpace(strings.TrimLeft(l, "-*+ "))
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// normalize makes two spellings of one fact equal: case, spacing, backticks,
// quotes and a closing period do not matter.
func normalize(s string) string {
	s = strings.NewReplacer("`", "", `"`, "", "'", "").Replace(s)
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.TrimSuffix(s, ".")
}
