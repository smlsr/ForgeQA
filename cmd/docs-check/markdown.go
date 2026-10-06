package main

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

type fence struct {
	line int
	info string
	body []string
}

type imageRef struct {
	line   int
	target string
}

type pageScan struct {
	fences  []fence
	images  []imageRef
	problem []problem
}

var (
	inlineCode  = regexp.MustCompile("`[^`\n]*`")
	mdImage     = regexp.MustCompile(`!\[[^\]]*\]\(\s*(<[^>]*>|[^)\s]+)(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`)
	htmlImage   = regexp.MustCompile(`(?i)<img\b[^>]*?\ssrc\s*=\s*["']([^"']+)["']`)
	externalRef = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9+.-]*:|//|#)`)
)

var mermaidDiagramTypes = map[string]bool{
	"flowchart": true, "graph": true, "sequenceDiagram": true, "classDiagram": true,
	"stateDiagram": true, "stateDiagram-v2": true, "erDiagram": true, "journey": true,
	"gantt": true, "pie": true, "gitGraph": true, "mindmap": true, "timeline": true,
	"quadrantChart": true, "requirementDiagram": true, "C4Context": true,
	"C4Container": true, "C4Component": true, "C4Dynamic": true, "C4Deployment": true,
	"sankey-beta": true, "xychart-beta": true, "block-beta": true,
	"architecture-beta": true, "packet-beta": true, "kanban": true,
}

// openingFence reports the fence character, its length and the info string of
// a code-fence opening line.
func openingFence(line string) (char byte, size int, info string, ok bool) {
	s := strings.TrimLeft(line, " \t")
	if len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return 0, 0, "", false
	}
	char = s[0]
	for size < len(s) && s[size] == char {
		size++
	}
	if size < 3 {
		return 0, 0, "", false
	}
	info = strings.TrimSpace(s[size:])
	if char == '`' && strings.Contains(info, "`") {
		return 0, 0, "", false
	}
	return char, size, info, true
}

func closesFence(line string, char byte, size int) bool {
	s := strings.TrimSpace(line)
	if len(s) < size {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != char {
			return false
		}
	}
	return true
}

// scanMarkdown collects fenced blocks and image references outside code, from
// the first body line. firstLine is the 1-based line number of lines[0] in the
// original file, so reports point at the right place when frontmatter is cut.
func scanMarkdown(file string, lines []string, firstLine int) pageScan {
	var scan pageScan
	for i := 0; i < len(lines); i++ {
		char, size, info, ok := openingFence(lines[i])
		if !ok {
			scan.collectImages(lines[i], firstLine+i)
			continue
		}
		block := fence{line: firstLine + i, info: info}
		closed := false
		for i++; i < len(lines); i++ {
			if closesFence(lines[i], char, size) {
				closed = true
				break
			}
			block.body = append(block.body, lines[i])
		}
		if !closed {
			scan.problem = append(scan.problem, problem{file: file, line: block.line, msg: "code fence is never closed"})
		}
		scan.fences = append(scan.fences, block)
	}
	return scan
}

func (s *pageScan) collectImages(line string, number int) {
	text := inlineCode.ReplaceAllString(line, "")
	for _, m := range mdImage.FindAllStringSubmatch(text, -1) {
		s.images = append(s.images, imageRef{line: number, target: strings.Trim(m[1], "<>")})
	}
	for _, m := range htmlImage.FindAllStringSubmatch(text, -1) {
		s.images = append(s.images, imageRef{line: number, target: m[1]})
	}
}

func checkMermaid(file string, fences []fence) []problem {
	var out []problem
	for _, f := range fences {
		if kind := strings.Fields(f.info); len(kind) == 0 || kind[0] != "mermaid" {
			continue
		}
		first, found := firstMermaidStatement(f.body)
		if !found {
			out = append(out, problem{file: file, line: f.line, msg: "mermaid block is empty"})
			continue
		}
		word := strings.TrimRight(strings.Fields(first)[0], ";")
		if !mermaidDiagramTypes[word] {
			out = append(out, problem{file: file, line: f.line, msg: fmt.Sprintf("mermaid block must start with a diagram type (flowchart, sequenceDiagram, stateDiagram-v2, erDiagram, ...), found %q", word)})
		}
	}
	return out
}

// firstMermaidStatement skips blank lines, %% comments and directives, and an
// optional --- config block, and returns the first line that declares content.
func firstMermaidStatement(body []string) (string, bool) {
	inConfig := false
	started := false
	for _, raw := range body {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			continue
		case !started && !inConfig && line == "---":
			inConfig = true
			continue
		case inConfig && line == "---":
			inConfig = false
			started = true
			continue
		case inConfig, strings.HasPrefix(line, "%%"):
			continue
		}
		return line, true
	}
	return "", false
}

// resolveImage maps an image reference on a page to a repo-relative path, or
// reports false when the reference is not a local file (URL, anchor, data URI).
func resolveImage(pageFile, sourceRoot, target string) (string, bool) {
	if target == "" || externalRef.MatchString(target) {
		return "", false
	}
	clean := target
	if i := strings.IndexAny(clean, "?#"); i >= 0 {
		clean = clean[:i]
	}
	if decoded, err := url.PathUnescape(clean); err == nil {
		clean = decoded
	}
	if clean == "" {
		return "", false
	}
	if strings.HasPrefix(clean, "/") {
		return path.Join(sourceRoot, clean), true
	}
	return path.Join(path.Dir(pageFile), clean), true
}
