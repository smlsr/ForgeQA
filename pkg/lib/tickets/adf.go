package tickets

import (
	"regexp"
	"strings"
)

// adfToMarkdown converts an Atlassian Document Format document to markdown.
// It covers what ticket descriptions use: paragraph, heading, bullet, ordered
// and task lists, code blocks, tables, panels, quotes and the inline marks code
// and link. Unknown nodes contribute their text content.
func adfToMarkdown(doc any) string {
	n, ok := doc.(map[string]any)
	if !ok {
		return ""
	}
	blocks := adfBlocks(children(n), "")
	return strings.TrimSpace(strings.Join(blocks, "\n\n")) + "\n"
}

func children(n map[string]any) []any {
	c, _ := n["content"].([]any)
	return c
}

func str(n map[string]any, key string) string {
	s, _ := n[key].(string)
	return s
}

func attrs(n map[string]any) map[string]any {
	a, _ := n["attrs"].(map[string]any)
	return a
}

func adfBlocks(nodes []any, indent string) []string {
	var out []string
	for _, raw := range nodes {
		n, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		switch str(n, "type") {
		case "paragraph":
			if t := adfInline(children(n)); strings.TrimSpace(t) != "" {
				out = append(out, indentLines(t, indent))
			}
		case "heading":
			level := 1
			if l, ok := attrs(n)["level"].(float64); ok && l >= 1 && l <= 6 {
				level = int(l)
			}
			out = append(out, indent+strings.Repeat("#", level)+" "+strings.TrimSpace(adfInline(children(n))))
		case "bulletList", "orderedList", "taskList":
			out = append(out, adfList(n, indent))
		case "codeBlock":
			lang, _ := attrs(n)["language"].(string)
			out = append(out, indent+"```"+lang+"\n"+indentLines(adfInline(children(n)), indent)+"\n"+indent+"```")
		case "rule":
			out = append(out, indent+"---")
		case "blockquote":
			for _, b := range adfBlocks(children(n), "") {
				out = append(out, indent+"> "+strings.ReplaceAll(b, "\n", "\n"+indent+"> "))
			}
		case "table":
			out = append(out, adfTable(n, indent))
		default:
			if kids := children(n); len(kids) > 0 {
				out = append(out, adfBlocks(kids, indent)...)
			}
		}
	}
	return out
}

func indentLines(s, indent string) string {
	if indent == "" {
		return s
	}
	return indent + strings.ReplaceAll(s, "\n", "\n"+indent)
}

func adfList(list map[string]any, indent string) string {
	kind := str(list, "type")
	var lines []string
	for i, raw := range children(list) {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		marker := "- "
		switch kind {
		case "orderedList":
			marker = itoa(i+1) + ". "
		case "taskList":
			marker = "- [ ] "
			if str(attrs(item), "state") == "DONE" {
				marker = "- [x] "
			}
		}
		var head string
		var nested []any
		if kind == "taskList" {
			// taskItem holds inline content directly
			head = adfInline(children(item))
		} else {
			for _, c := range children(item) {
				cn, _ := c.(map[string]any)
				if head == "" && str(cn, "type") == "paragraph" {
					head = adfInline(children(cn))
					continue
				}
				nested = append(nested, c)
			}
		}
		head = strings.ReplaceAll(strings.TrimSpace(head), "\n", "\n"+indent+strings.Repeat(" ", len(marker)))
		lines = append(lines, indent+marker+head)
		for _, b := range adfBlocks(nested, indent+"  ") {
			lines = append(lines, b)
		}
	}
	return strings.Join(lines, "\n")
}

func itoa(n int) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{digits[n%10]}, b...)
		n /= 10
	}
	return string(b)
}

func adfTable(t map[string]any, indent string) string {
	var lines []string
	for i, raw := range children(t) {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		var cells []string
		header := false
		for _, c := range children(row) {
			cell, _ := c.(map[string]any)
			if str(cell, "type") == "tableHeader" {
				header = true
			}
			text := strings.Join(adfBlocks(children(cell), ""), " ")
			cells = append(cells, strings.ReplaceAll(strings.TrimSpace(text), "|", `\|`))
		}
		lines = append(lines, indent+"| "+strings.Join(cells, " | ")+" |")
		if i == 0 && header {
			seps := make([]string, len(cells))
			for j := range seps {
				seps[j] = "---"
			}
			lines = append(lines, indent+"| "+strings.Join(seps, " | ")+" |")
		}
	}
	return strings.Join(lines, "\n")
}

func adfInline(nodes []any) string {
	var b strings.Builder
	for _, raw := range nodes {
		n, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		switch str(n, "type") {
		case "text":
			b.WriteString(adfMarks(str(n, "text"), n))
		case "hardBreak":
			b.WriteString("\n")
		case "mention":
			b.WriteString(str(attrs(n), "text"))
		case "emoji":
			b.WriteString(firstNonEmpty(str(attrs(n), "text"), str(attrs(n), "shortName")))
		case "inlineCard":
			b.WriteString(str(attrs(n), "url"))
		case "status":
			b.WriteString(str(attrs(n), "text"))
		default:
			b.WriteString(adfInline(children(n)))
		}
	}
	return b.String()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func adfMarks(text string, n map[string]any) string {
	marks, _ := n["marks"].([]any)
	for _, m := range marks {
		mk, _ := m.(map[string]any)
		switch str(mk, "type") {
		case "code":
			text = "`" + text + "`"
		case "link":
			if href := str(attrs(mk), "href"); href != "" {
				text = "[" + text + "](" + href + ")"
			}
		}
	}
	return text
}

var (
	wikiHeading = regexp.MustCompile(`(?m)^h([1-6])\.\s+(.*)$`)
	wikiBullet  = regexp.MustCompile(`(?m)^(\*+|-)\s+(.*)$`)
	wikiNumber  = regexp.MustCompile(`(?m)^(#+)\s+(.*)$`)
	wikiCode    = regexp.MustCompile(`\{code(?::[^}]*)?\}`)
	wikiMono    = regexp.MustCompile(`\{\{([^}]*)\}\}`)
	wikiMarker  = regexp.MustCompile(`(?m)^h[1-6]\.\s`)
)

func looksLikeWiki(s string) bool { return wikiMarker.MatchString(s) || strings.Contains(s, "{code") }

// wikiToMarkdown converts Jira wiki markup to markdown: headings, bullet and
// numbered lists, {code} blocks and {{monospace}}.
func wikiToMarkdown(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = wikiCode.ReplaceAllString(s, "```")
	s = wikiNumber.ReplaceAllStringFunc(s, func(m string) string {
		sub := wikiNumber.FindStringSubmatch(m)
		if len(sub[1]) > 6 {
			return m
		}
		return strings.Repeat("  ", len(sub[1])-1) + "1. " + sub[2]
	})
	s = wikiHeading.ReplaceAllStringFunc(s, func(m string) string {
		sub := wikiHeading.FindStringSubmatch(m)
		return strings.Repeat("#", int(sub[1][0]-'0')) + " " + sub[2]
	})
	s = wikiBullet.ReplaceAllStringFunc(s, func(m string) string {
		sub := wikiBullet.FindStringSubmatch(m)
		depth := 0
		if sub[1] != "-" {
			depth = len(sub[1]) - 1
		}
		return strings.Repeat("  ", depth) + "- " + sub[2]
	})
	s = wikiMono.ReplaceAllString(s, "`$1`")
	return s
}

// ADFToMarkdown converts an Atlassian Document Format value (the decoded
// description field of a Jira issue) to markdown.
func ADFToMarkdown(doc any) string { return adfToMarkdown(doc) }
