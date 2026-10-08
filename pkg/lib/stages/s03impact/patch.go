package s03impact

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// LineRange is a span of lines of the new side of a diff, 1-based and inclusive.
type LineRange struct{ Start, End int }

// FilePatch is what one file changed.
type FilePatch struct {
	Path    string
	OldPath string
	// Status is A, M, D or R.
	Status string
	// Ranges are the changed lines of the new file. A deletion is a one-line
	// range at the place the lines were removed.
	Ranges  []LineRange
	Added   []string
	Removed []string
	// NamesOnly marks a file known only by name, so every symbol counts as changed.
	NamesOnly bool
}

// Whole reports whether the file is new, so every line counts as changed.
func (p *FilePatch) Whole() bool { return p.Status == "A" }

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// ParsePatch reads a unified diff (any context width) into one FilePatch per
// changed path, sorted by path.
func ParsePatch(patch string) []*FilePatch {
	var files []*FilePatch
	var cur *FilePatch
	newLine := 0
	flush := func() {
		if cur != nil {
			files = append(files, cur)
		}
		cur = nil
	}
	pendingStart, inGroup := 0, false
	closeGroup := func(end int) {
		if inGroup && cur != nil {
			if end < pendingStart {
				end = pendingStart
			}
			cur.Ranges = append(cur.Ranges, LineRange{pendingStart, end})
		}
		inGroup = false
	}
	oldPath, rename, inHunk := "", false, false
	for _, line := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			closeGroup(newLine - 1)
			inHunk = false
			flush()
			cur = &FilePatch{Status: "M"}
			oldPath, rename = "", false
			if a, b, ok := splitGitHeader(line); ok {
				cur.Path, cur.OldPath = b, a
			}
			newLine = 0
		case cur == nil:
		case strings.HasPrefix(line, "new file mode"):
			cur.Status = "A"
		case strings.HasPrefix(line, "deleted file mode"):
			cur.Status = "D"
		case strings.HasPrefix(line, "rename from "):
			rename, oldPath = true, strings.TrimPrefix(line, "rename from ")
		case strings.HasPrefix(line, "rename to "):
			cur.Path = strings.TrimPrefix(line, "rename to ")
			if rename {
				cur.Status, cur.OldPath = "R", oldPath
			}
		case !inHunk && strings.HasPrefix(line, "--- "):
			if p := trimPrefixPath(line[4:]); p == "" {
				cur.Status = "A"
			} else if cur.Path == "" {
				cur.Path = p
			}
		case !inHunk && strings.HasPrefix(line, "+++ "):
			if p := trimPrefixPath(line[4:]); p == "" {
				cur.Status = "D"
			} else {
				cur.Path = p
			}
		case strings.HasPrefix(line, "@@"):
			closeGroup(newLine - 1)
			inHunk = true
			if m := hunkHeader.FindStringSubmatch(line); m != nil {
				newLine, _ = strconv.Atoi(m[3])
			}
		case strings.HasPrefix(line, "+"):
			if !inGroup {
				inGroup, pendingStart = true, newLine
			}
			cur.Added = append(cur.Added, line[1:])
			newLine++
		case strings.HasPrefix(line, "-"):
			if !inGroup {
				inGroup, pendingStart = true, max(newLine, 1)
			}
			cur.Removed = append(cur.Removed, line[1:])
		case strings.HasPrefix(line, "\\"):
		default:
			closeGroup(newLine - 1)
			newLine++
		}
	}
	closeGroup(newLine - 1)
	flush()
	var out []*FilePatch
	for _, f := range files {
		if f.Path != "" {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func splitGitHeader(line string) (a, b string, ok bool) {
	rest := strings.TrimPrefix(line, "diff --git ")
	i := strings.Index(rest, " b/")
	if !strings.HasPrefix(rest, "a/") || i < 0 {
		return "", "", false
	}
	return rest[2:i], rest[i+3:], true
}

func trimPrefixPath(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexByte(p, '\t'); i >= 0 {
		p = p[:i]
	}
	if p == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(strings.TrimPrefix(p, "a/"), "b/")
}
