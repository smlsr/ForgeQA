package tickets

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// descriptionToMarkdown turns a Jira description string into markdown: an ADF
// document serialized as a string, wiki markup, or markdown (returned as is).
func descriptionToMarkdown(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "{") {
		var doc map[string]any
		if json.Unmarshal([]byte(t), &doc) == nil && doc["type"] == "doc" {
			return adfToMarkdown(doc)
		}
	}
	return wikiToMarkdown(s)
}

// adfToMarkdown converts an Atlassian Document Format document to markdown.
// It covers what a ticket description uses: paragraphs, headings, bullet,
// ordered and task lists, code blocks, quotes, rules and small tables.
func adfToMarkdown(doc map[string]any) string {
	var b strings.Builder
	blocks(&b, children(doc), 0)
	return strings.TrimSpace(b.String()) + "\n"
}

func children(n map[string]any) []map[string]any {
	raw, _ := n["content"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, c := range raw {
		if m, ok := c.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func str(n map[string]any, key string) string {
	s, _ := n[key].(string)
	return s
}

func attrs(n map[string]any) map[string]any {
	a, _ := n["attrs"].(map[string]any)
	return a
}

func blocks(b *strings.Builder, nodes []map[string]any, depth int) {
	for _, n := range nodes {
		block(b, n, depth)
	}
}

func block(b *strings.Builder, n map[string]any, depth int) {
	switch str(n, "type") {
	case "paragraph":
		b.WriteString(inline(children(n)))
		b.WriteString("\n\n")
	case "heading":
		level := 2
		if f, ok := attrs(n)["level"].(float64); ok {
			level = int(f)
		}
		fmt.Fprintf(b, "%s %s\n\n", strings.Repeat("#", max(1, min(level, 6))), inline(children(n)))
	case "bulletList", "orderedList", "taskList":
		list(b, n, depth)
		if depth == 0 {
			b.WriteString("\n")
		}
	case "codeBlock":
		lang, _ := attrs(n)["language"].(string)
		fmt.Fprintf(b, "```%s\n%s\n```\n\n", lang, plain(children(n)))
	case "blockquote":
		var inner strings.Builder
		blocks(&inner, children(n), depth)
		for _, ln := range strings.Split(strings.TrimSpace(inner.String()), "\n") {
			b.WriteString("> " + ln + "\n")
		}
		b.WriteString("\n")
	case "rule":
		b.WriteString("---\n\n")
	case "table":
		table(b, n)
	default:
		if kids := children(n); len(kids) > 0 {
			blocks(b, kids, depth)
		}
	}
}

func list(b *strings.Builder, n map[string]any, depth int) {
	kind := str(n, "type")
	num := 1
	if f, ok := attrs(n)["order"].(float64); ok {
		num = int(f)
	}
	for _, item := range children(n) {
		marker := "- "
		switch kind {
		case "orderedList":
			marker = strconv.Itoa(num) + ". "
			num++
		case "taskList":
			marker = "- [ ] "
			if st, _ := attrs(item)["state"].(string); st == "DONE" {
				marker = "- [x] "
			}
		}
		var nested []map[string]any
		var text []string
		for _, c := range children(item) {
			switch str(c, "type") {
			case "bulletList", "orderedList", "taskList":
				nested = append(nested, c)
			case "paragraph":
				text = append(text, inline(children(c)))
			default:
				var inner strings.Builder
				block(&inner, c, depth+1)
				text = append(text, strings.TrimSpace(inner.String()))
			}
		}
		if str(item, "type") == "taskItem" {
			text = []string{inline(children(item))}
		}
		b.WriteString(strings.Repeat("  ", depth) + marker + strings.Join(text, " ") + "\n")
		for _, nl := range nested {
			list(b, nl, depth+1)
		}
	}
}

func table(b *strings.Builder, n map[string]any) {
	for i, row := range children(n) {
		var cells []string
		for _, cell := range children(row) {
			var inner strings.Builder
			blocks(&inner, children(cell), 0)
			cells = append(cells, strings.Join(strings.Fields(inner.String()), " "))
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		if i == 0 {
			b.WriteString("|" + strings.Repeat(" --- |", len(cells)) + "\n")
		}
	}
	b.WriteString("\n")
}

func plain(nodes []map[string]any) string {
	var parts []string
	for _, n := range nodes {
		parts = append(parts, str(n, "text"))
	}
	return strings.Join(parts, "")
}

func inline(nodes []map[string]any) string {
	var b strings.Builder
	for _, n := range nodes {
		switch str(n, "type") {
		case "text":
			b.WriteString(marked(str(n, "text"), n))
		case "hardBreak":
			b.WriteString("\n")
		case "mention":
			b.WriteString(str(attrs(n), "text"))
		case "emoji":
			if t := str(attrs(n), "text"); t != "" {
				b.WriteString(t)
			} else {
				b.WriteString(str(attrs(n), "shortName"))
			}
		case "inlineCard":
			b.WriteString(str(attrs(n), "url"))
		case "status":
			b.WriteString(str(attrs(n), "text"))
		default:
			b.WriteString(inline(children(n)))
		}
	}
	return b.String()
}

// marked applies the marks that change meaning in markdown: code and link.
// Emphasis is dropped so "**AC-1**: ..." and "AC-1: ..." read the same.
func marked(text string, n map[string]any) string {
	marks, _ := n["marks"].([]any)
	for _, m := range marks {
		mm, _ := m.(map[string]any)
		switch str(mm, "type") {
		case "code":
			text = "`" + text + "`"
		case "link":
			if href := str(attrs(mm), "href"); href != "" {
				text = "[" + text + "](" + href + ")"
			}
		}
	}
	return text
}

var (
	wikiHeadingRe = regexp.MustCompile(`^h([1-6])\.\s+(.*)$`)
	wikiBulletRe  = regexp.MustCompile(`^(\*+)\s+(.*)$`)
	wikiNumberRe  = regexp.MustCompile(`^(#+)\s+(.*)$`)
	wikiMonoRe    = regexp.MustCompile(`\{\{([^}]*)\}\}`)
	wikiLinkRe    = regexp.MustCompile(`\[([^\]|]+)\|([^\]]+)\]`)
	wikiCodeRe    = regexp.MustCompile(`^\{code(?::[^}]*)?\}$|^\{noformat\}$`)
)

// wikiToMarkdown converts Jira wiki markup. Text without a wiki heading is
// markdown already and comes back unchanged.
func wikiToMarkdown(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(s, "\n")
	wiki := false
	for _, ln := range lines {
		if wikiHeadingRe.MatchString(ln) {
			wiki = true
			break
		}
	}
	if !wiki {
		return s
	}
	out := make([]string, 0, len(lines))
	inCode := false
	for _, ln := range lines {
		if wikiCodeRe.MatchString(strings.TrimSpace(ln)) {
			inCode = !inCode
			out = append(out, "```")
			continue
		}
		if inCode {
			out = append(out, ln)
			continue
		}
		switch {
		case wikiHeadingRe.MatchString(ln):
			m := wikiHeadingRe.FindStringSubmatch(ln)
			n, _ := strconv.Atoi(m[1])
			ln = strings.Repeat("#", n) + " " + m[2]
		case wikiBulletRe.MatchString(ln):
			m := wikiBulletRe.FindStringSubmatch(ln)
			ln = strings.Repeat("  ", len(m[1])-1) + "- " + m[2]
		case wikiNumberRe.MatchString(ln):
			m := wikiNumberRe.FindStringSubmatch(ln)
			ln = strings.Repeat("  ", len(m[1])-1) + "1. " + m[2]
		}
		ln = wikiMonoRe.ReplaceAllString(ln, "`$1`")
		ln = wikiLinkRe.ReplaceAllString(ln, "[$1]($2)")
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}
