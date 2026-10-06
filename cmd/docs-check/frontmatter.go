package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type problem struct {
	file string
	line int
	msg  string
}

func (p problem) String() string {
	if p.line > 0 {
		return fmt.Sprintf("%s:%d: %s", p.file, p.line, p.msg)
	}
	return fmt.Sprintf("%s: %s", p.file, p.msg)
}

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// splitFrontmatter returns the YAML between the opening and closing --- lines
// and the index of the first body line. present is false when the file does
// not open with a --- line or the block is never closed.
func splitFrontmatter(lines []string) (yamlText string, bodyStart int, present bool) {
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t\r") != "---" {
		return "", 0, false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t\r") == "---" {
			return strings.Join(lines[1:i], "\n"), i + 1, true
		}
	}
	return "", 0, false
}

type frontmatter struct {
	fields map[string]*yaml.Node
}

func emptyFrontmatter() frontmatter {
	return frontmatter{fields: map[string]*yaml.Node{}}
}

func parseFrontmatter(file string, yamlText string, present bool) (frontmatter, []problem) {
	fm := emptyFrontmatter()
	if !present {
		return fm, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(yamlText), &doc); err != nil {
		return fm, []problem{{file: file, line: 1, msg: fmt.Sprintf("frontmatter is not valid YAML: %v", err)}}
	}
	if len(doc.Content) == 0 {
		return fm, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fm, []problem{{file: file, line: 1, msg: "frontmatter must be a YAML mapping"}}
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		fm.fields[root.Content[i].Value] = root.Content[i+1]
	}
	return fm, nil
}

func scalarText(n *yaml.Node) (string, bool) {
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return strings.TrimSpace(n.Value), true
}

// checkFrontmatter validates the required fields of one page. audience is the
// source the page lives in (technical or user).
func checkFrontmatter(file, audience string, fm frontmatter, present bool, tickets map[string]ticket) []problem {
	var out []problem
	required := []string{"title", "ticket", "audience", "updated", "related"}
	if audience == "user" {
		required = append(required, "screens")
	}
	if !present {
		out = append(out, problem{file: file, line: 1, msg: "no frontmatter block (--- ... ---) at the top of the page"})
	}
	for _, name := range required {
		if _, ok := fm.fields[name]; !ok {
			out = append(out, problem{file: file, msg: fmt.Sprintf("frontmatter: missing field %q", name)})
		}
	}

	if n, ok := fm.fields["title"]; ok {
		if text, isScalar := scalarText(n); !isScalar || text == "" {
			out = append(out, problem{file: file, line: n.Line, msg: `frontmatter: field "title" must be a non-empty string`})
		}
	}
	if n, ok := fm.fields["ticket"]; ok {
		text, isScalar := scalarText(n)
		switch {
		case !isScalar || text == "":
			out = append(out, problem{file: file, line: n.Line, msg: `frontmatter: field "ticket" must be one ticket id`})
		case !knownTicket(tickets, text):
			out = append(out, problem{file: file, line: n.Line, msg: fmt.Sprintf("frontmatter: ticket %q is not in %s", text, ticketsFile)})
		}
	}
	if n, ok := fm.fields["audience"]; ok {
		if text, isScalar := scalarText(n); !isScalar || text != audience {
			out = append(out, problem{file: file, line: n.Line, msg: fmt.Sprintf("frontmatter: field \"audience\" must be %q for a page under docs/%s/", audience, audience)})
		}
	}
	if n, ok := fm.fields["updated"]; ok {
		text, isScalar := scalarText(n)
		if _, err := time.Parse("2006-01-02", text); !isScalar || !datePattern.MatchString(text) || err != nil {
			out = append(out, problem{file: file, line: n.Line, msg: `frontmatter: field "updated" must be a date as YYYY-MM-DD`})
		}
	}
	if n, ok := fm.fields["related"]; ok {
		out = append(out, checkRelated(file, n, tickets)...)
	}
	if n, ok := fm.fields["screens"]; ok && audience == "user" {
		if n.Kind != yaml.SequenceNode {
			out = append(out, problem{file: file, line: n.Line, msg: `frontmatter: field "screens" must be a list of screen ids ([] when the page shows none)`})
		}
	}
	return out
}

func checkRelated(file string, n *yaml.Node, tickets map[string]ticket) []problem {
	if n.Kind != yaml.SequenceNode {
		return []problem{{file: file, line: n.Line, msg: `frontmatter: field "related" must be a list of ticket ids ([] when none)`}}
	}
	var out []problem
	for _, item := range n.Content {
		text, isScalar := scalarText(item)
		if !isScalar || !knownTicket(tickets, text) {
			out = append(out, problem{file: file, line: item.Line, msg: fmt.Sprintf("frontmatter: related ticket %q is not in %s", text, ticketsFile)})
		}
	}
	return out
}

func knownTicket(tickets map[string]ticket, id string) bool {
	_, ok := tickets[id]
	return ok
}

func screenIDs(fm frontmatter) []string {
	n, ok := fm.fields["screens"]
	if !ok || n.Kind != yaml.SequenceNode {
		return nil
	}
	var ids []string
	for _, item := range n.Content {
		if text, isScalar := scalarText(item); isScalar && text != "" {
			ids = append(ids, text)
		}
	}
	return ids
}
