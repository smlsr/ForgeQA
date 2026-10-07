package integrity

import (
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

type addedLine struct {
	n    int
	text string
}

// patchFile is what one file section of a unified patch says.
type patchFile struct {
	path     string
	oldPath  string
	status   string
	added    []addedLine
	numbered bool
}

type patchInfo struct {
	files []*patchFile
}

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func stripPrefix(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexByte(p, '\t'); i >= 0 {
		p = p[:i]
	}
	if strings.HasPrefix(p, "a/") || strings.HasPrefix(p, "b/") {
		return p[2:]
	}
	return p
}

// parsePatch reads a unified diff. It tolerates a bare patch without `diff --git`
// headers and without hunk headers, as a minimal tool might produce.
func parsePatch(patch string) patchInfo {
	var info patchInfo
	var cur *patchFile
	var oldRem, newRem, newLine int
	var sawPlus bool
	flush := func() {
		if cur != nil && cur.path != "" {
			info.files = append(info.files, cur)
		}
		cur = nil
		sawPlus = false
	}
	for _, line := range strings.Split(patch, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if cur != nil && (oldRem > 0 || newRem > 0) {
			switch {
			case strings.HasPrefix(line, "+"):
				newRem--
				cur.added = append(cur.added, addedLine{n: newLine, text: line[1:]})
				newLine++
			case strings.HasPrefix(line, "-"):
				oldRem--
			case strings.HasPrefix(line, `\`):
			default:
				oldRem--
				newRem--
				newLine++
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			rest := strings.TrimPrefix(line, "diff --git ")
			cur = &patchFile{status: "modified"}
			if i := strings.LastIndex(rest, " b/"); i >= 0 {
				cur.oldPath = stripPrefix(rest[:i])
				cur.path = stripPrefix(rest[i+1:])
			}
		case cur != nil && strings.HasPrefix(line, "rename from "):
			cur.oldPath = strings.TrimPrefix(line, "rename from ")
			cur.status = "renamed"
		case cur != nil && strings.HasPrefix(line, "rename to "):
			cur.path = strings.TrimPrefix(line, "rename to ")
			cur.status = "renamed"
		case cur != nil && strings.HasPrefix(line, "new file mode"):
			cur.status = "added"
		case cur != nil && strings.HasPrefix(line, "deleted file mode"):
			cur.status = "deleted"
		case strings.HasPrefix(line, "--- "):
			if cur != nil && sawPlus {
				flush()
			}
			if cur == nil {
				cur = &patchFile{status: "modified"}
			}
			if p := stripPrefix(line[4:]); p == "/dev/null" {
				cur.status = "added"
			} else if cur.oldPath == "" {
				cur.oldPath = p
			}
		case strings.HasPrefix(line, "+++ "):
			if cur == nil {
				cur = &patchFile{status: "modified"}
			}
			sawPlus = true
			if p := stripPrefix(line[4:]); p == "/dev/null" {
				cur.status = "deleted"
				cur.path = cur.oldPath
			} else {
				cur.path = p
			}
			if cur.status == "modified" && cur.oldPath != "" && cur.oldPath != cur.path {
				cur.status = "renamed"
			}
		case cur != nil && strings.HasPrefix(line, "@@ "):
			m := hunkHeader.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			oldRem = atoiDefault(m[1], 1)
			newLine = atoiDefault(m[2], 1)
			newRem = atoiDefault(m[3], 1)
			cur.numbered = true
		case cur != nil && strings.HasPrefix(line, "+"):
			cur.added = append(cur.added, addedLine{n: len(cur.added) + 1, text: line[1:]})
		}
	}
	flush()
	return info
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func (p patchInfo) byPath(path string) *patchFile {
	for _, f := range p.files {
		if f.path == path {
			return f
		}
	}
	return nil
}

// changedFiles lists the files the patch names.
func (p patchInfo) changedFiles() []common.ChangedFile {
	out := make([]common.ChangedFile, 0, len(p.files))
	for _, f := range p.files {
		cf := common.ChangedFile{Path: f.path, Status: f.status}
		if f.status == "renamed" {
			cf.OldPath = f.oldPath
		}
		out = append(out, cf)
	}
	return out
}
