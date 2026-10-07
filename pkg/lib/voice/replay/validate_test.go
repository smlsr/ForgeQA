package replay

import (
	"fmt"
	"regexp"
	"strings"
)

// A small HTML conformance check for the page this package emits: the document
// shell, balanced and correctly nested elements, quoted and unique attributes,
// unique ids, accessible names on controls. It is not a general parser; it
// covers the constructs the template uses.

var (
	tagRe  = regexp.MustCompile(`(?s)<(/?)([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[a-zA-Z_:][-a-zA-Z0-9_:.]*(?:="[^"]*")?)*)\s*(/?)>`)
	attrRe = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:="([^"]*)")?`)
)

var voidElements = map[string]bool{"meta": true, "link": true, "br": true, "hr": true, "img": true, "input": true}

var svgElements = map[string]bool{"svg": true, "line": true, "rect": true, "polygon": true, "text": true, "g": true, "title": true}

var allowedParents = map[string][]string{
	"li":    {"ul", "ol"},
	"tr":    {"thead", "tbody", "tfoot", "table"},
	"td":    {"tr"},
	"th":    {"tr"},
	"thead": {"table"},
	"tbody": {"table"},
}

type htmlTag struct {
	name  string
	attrs map[string]string
}

func validateHTML(doc string) []string {
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	if !strings.HasPrefix(doc, "<!doctype html>\n") {
		bad("missing <!doctype html>")
	}
	var stack []htmlTag
	ids := map[string]bool{}
	seen := map[string]bool{}
	pos := 0
	for pos < len(doc) {
		i := strings.IndexByte(doc[pos:], '<')
		if i < 0 {
			break
		}
		pos += i
		if strings.HasPrefix(doc[pos:], "<!") {
			end := strings.IndexByte(doc[pos:], '>')
			if end < 0 {
				bad("unterminated declaration")
				break
			}
			pos += end + 1
			continue
		}
		m := tagRe.FindStringSubmatchIndex(doc[pos:])
		if m == nil || m[0] != 0 {
			bad("malformed tag near %.40q", doc[pos:])
			pos++
			continue
		}
		closing := doc[pos+m[2]:pos+m[3]] == "/"
		name := strings.ToLower(doc[pos+m[4] : pos+m[5]])
		attrText := doc[pos+m[6] : pos+m[7]]
		selfClose := doc[pos+m[8]:pos+m[9]] == "/"
		pos += m[1]
		seen[name] = true

		if closing {
			if len(stack) == 0 || stack[len(stack)-1].name != name {
				bad("closing </%s> does not match an open element", name)
				continue
			}
			stack = stack[:len(stack)-1]
			continue
		}
		tag := htmlTag{name: name, attrs: map[string]string{}}
		for _, am := range attrRe.FindAllStringSubmatch(attrText, -1) {
			if _, dup := tag.attrs[am[1]]; dup {
				bad("<%s> repeats attribute %s", name, am[1])
			}
			tag.attrs[am[1]] = am[2]
		}
		if id, ok := tag.attrs["id"]; ok {
			if ids[id] {
				bad("duplicate id %q", id)
			}
			ids[id] = true
		}
		if parents, ok := allowedParents[name]; ok {
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1].name
			}
			if !contains(parents, parent) {
				bad("<%s> inside <%s>, want one of %v", name, parent, parents)
			}
		}
		if name == "p" {
			for _, anc := range stack {
				if anc.name == "p" {
					bad("<p> nested in <p>")
				}
			}
		}
		checkTag(tag, bad)
		if voidElements[name] {
			continue
		}
		if selfClose {
			if !svgElements[name] {
				bad("<%s/> is not a void element", name)
			}
			continue
		}
		stack = append(stack, tag)
		if name == "script" || name == "style" {
			end := strings.Index(strings.ToLower(doc[pos:]), "</"+name+">")
			if end < 0 {
				bad("unterminated <%s>", name)
				return problems
			}
			pos += end
		}
	}
	if len(stack) > 0 {
		bad("unclosed element <%s>", stack[len(stack)-1].name)
	}
	for _, need := range []string{"html", "head", "body", "title", "main"} {
		if !seen[need] {
			bad("missing <%s>", need)
		}
	}
	return problems
}

func checkTag(t htmlTag, bad func(string, ...any)) {
	switch t.name {
	case "html":
		if t.attrs["lang"] == "" {
			bad("<html> has no lang")
		}
	case "meta":
		if _, ok := t.attrs["charset"]; !ok && t.attrs["name"] == "" && t.attrs["http-equiv"] == "" {
			bad("<meta> has no charset, name or http-equiv")
		}
	case "audio":
		if _, ok := t.attrs["controls"]; !ok || t.attrs["src"] == "" {
			bad("<audio> needs controls and src")
		}
	case "button":
		if t.attrs["type"] == "" {
			bad("<button> has no type")
		}
	case "img":
		if _, ok := t.attrs["alt"]; !ok {
			bad("<img> has no alt")
		}
	case "script", "style":
		if t.attrs["nonce"] == "" {
			bad("<%s> has no nonce", t.name)
		}
	case "th":
		if t.attrs["scope"] == "" {
			bad("<th> has no scope")
		}
	case "svg":
		if t.attrs["role"] == "" || t.attrs["aria-label"] == "" {
			bad("<svg> has no role and aria-label")
		}
	}
	for name := range t.attrs {
		if strings.HasPrefix(name, "on") {
			bad("<%s> has event-handler attribute %s", t.name, name)
		}
		if name == "style" {
			bad("<%s> has an inline style attribute", t.name)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
