package tickets

import (
	"regexp"
	"strings"
)

var (
	headingRe     = regexp.MustCompile(`^(#{1,6})[ \t]+(.+?)[ \t]*#*[ \t]*$`)
	fenceRe       = regexp.MustCompile("^\\s*(```|~~~)")
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	bulletRe      = regexp.MustCompile(`^(\s*)(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?(.*)$`)
	aiMarkerRe    = regexp.MustCompile(`(?i)^\*?\(?\s*ai-expanded\b`)
	aiInlineRe    = regexp.MustCompile(`(?i)\s*\*?\(\s*AI-expanded[^)]*\)\*?`)
	titleIDRe     = regexp.MustCompile(`^([A-Z][A-Z0-9]*-[A-Za-z0-9]+)\s+[—–-]+\s+(.+)$`)
	titleColonRe  = regexp.MustCompile(`^([A-Z][A-Z0-9]*-[0-9]+):\s+(.+)$`)
)

// section is one level-2 block of the description: a heading and its lines.
type section struct {
	name string
	body []string
	// na is true when the author or Expand marked the section "Not applicable".
	na bool
}

func (s section) text() string { return strings.TrimSpace(strings.Join(s.body, "\n")) }

// document is a markdown ticket split into title, header lines and sections.
type document struct {
	title    string
	preamble []string
	sections []section
}

// sectionNames maps the normalized heading to the canonical section key.
var sectionNames = map[string]string{
	"why":                                    "why",
	"context":                                "context",
	"what":                                   "what",
	"acceptance criteria":                    "ac",
	"non-functional requirements":            "nfr",
	"non functional requirements":            "nfr",
	"nfrs":                                   "nfr",
	"out of scope":                           "outofscope",
	"technical details":                      "technical",
	"feature flag & rollout":                 "flag",
	"feature flag and rollout":               "flag",
	"feature flag":                           "flag",
	"release notes":                          "release",
	"user interface":                         "ui",
	"logging":                                "logging",
	"metrics, monitoring & slo":              "metrics",
	"metrics, monitoring and slo":            "metrics",
	"metrics":                                "metrics",
	"analytics / statistics events":          "analytics",
	"analytics events":                       "analytics",
	"analytics":                              "analytics",
	"environment & test data":                "environment",
	"environment and test data":              "environment",
	"environment":                            "environment",
	"test data":                              "testdata",
	"dependencies, risks & links":            "deps",
	"dependencies, risks and links":          "deps",
	"dependencies and risks":                 "deps",
	"links":                                  "links",
	"notes":                                  "notes",
	"open questions":                         "ignore",
	"questions for the author":               "ignore",
	"questions for the author (from expand)": "ignore",
}

func normHeading(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, "*_` ")
	s = htmlCommentRe.ReplaceAllString(s, "")
	if i := strings.Index(s, "·"); i > 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "("); i > 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "—"); i > 0 {
		s = s[:i]
	}
	s = strings.TrimRight(strings.TrimSpace(s), ":")
	return strings.Join(strings.Fields(s), " ")
}

func sectionKey(heading string) string {
	return sectionNames[normHeading(heading)]
}

// splitDocument cuts markdown into a title, header lines and sections. The
// section level is the shallowest heading level whose text names a known
// section; a heading of any other level stays inside the section's body.
func splitDocument(md string) document {
	md = strings.TrimPrefix(md, "\ufeff")
	md = strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n")
	md = htmlCommentRe.ReplaceAllStringFunc(md, func(c string) string {
		return strings.Repeat("\n", strings.Count(c, "\n"))
	})
	lines := strings.Split(md, "\n")

	type head struct {
		idx, level int
		text       string
	}
	var heads []head
	inFence := false
	for i, ln := range lines {
		if fenceRe.MatchString(ln) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := headingRe.FindStringSubmatch(ln); m != nil {
			heads = append(heads, head{idx: i, level: len(m[1]), text: m[2]})
		}
	}

	secLevel := 0
	for _, h := range heads {
		if sectionKey(h.text) != "" && (secLevel == 0 || h.level < secLevel) {
			secLevel = h.level
		}
	}
	if secLevel == 0 {
		secLevel = 2
	}

	var doc document
	var cur *section
	headIdx := map[int]head{}
	for _, h := range heads {
		headIdx[h.idx] = h
	}
	for i, ln := range lines {
		if h, ok := headIdx[i]; ok {
			switch {
			case h.level == secLevel:
				doc.sections = append(doc.sections, section{name: h.text})
				cur = &doc.sections[len(doc.sections)-1]
				continue
			case h.level < secLevel && doc.title == "" && cur == nil:
				doc.title = strings.TrimSpace(h.text)
				continue
			}
		}
		if cur == nil {
			doc.preamble = append(doc.preamble, ln)
			continue
		}
		trimmed := strings.TrimSpace(ln)
		if aiMarkerRe.MatchString(trimmed) {
			if strings.Contains(strings.ToLower(trimmed), "not applicable") {
				cur.na = true
			}
			continue
		}
		cur.body = append(cur.body, aiInlineRe.ReplaceAllString(ln, ""))
	}
	return doc
}

// stripBullet removes a list marker and checkbox from a line and reports the
// indentation width. ok is false when the line is not a list item.
func stripBullet(line string) (indent int, text string, ok bool) {
	m := bulletRe.FindStringSubmatch(line)
	if m == nil {
		return 0, "", false
	}
	return len(strings.ReplaceAll(m[1], "\t", "    ")), strings.TrimSpace(m[2]), true
}

// listItems returns one item per non-empty line of body, without list markers.
func listItems(body string) []string {
	var out []string
	for _, ln := range strings.Split(body, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if _, t, ok := stripBullet(ln); ok {
			ln = t
		}
		if ln = cleanValue(ln); ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

// cleanValue drops an unfilled template stub such as "<METHOD /path>" and an
// inline "(AI-expanded ...)" marker.
func cleanValue(v string) string {
	v = strings.TrimSpace(aiInlineRe.ReplaceAllString(v, ""))
	if strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">") && !strings.Contains(v[1:len(v)-1], "<") {
		return ""
	}
	return v
}

// splitList splits "a, b; c" into items.
func splitList(v string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(cleanValue(v), func(r rune) bool { return r == ',' || r == ';' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// field describes one labelled bullet of an optional section.
type field struct {
	key   string
	names []string
	// lines means the value is a list whose items are the sub-bullets (and the
	// inline value as one more item) instead of a comma separated list.
	lines bool
}

type labelled struct {
	value string
	items []string
	seen  bool
}

func normLabel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, "*_` ")
	if i := strings.Index(s, "("); i > 0 {
		s = s[:i]
	}
	return strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(s), ":")), " ")
}

// parseLabelled reads "- Label: value" bullets. A bullet may carry several
// fields separated by " · " when the text after the separator starts with a
// known label; indented bullets under a field are its items. Text that is not
// a labelled bullet is returned in loose.
func parseLabelled(body string, fields []field) (out map[string]*labelled, loose []string) {
	index := map[string]string{}
	repeated := map[string]bool{}
	for _, f := range fields {
		repeated[f.key] = f.lines
		for _, n := range f.names {
			index[n] = f.key
		}
	}
	out = map[string]*labelled{}
	var last *labelled
	for _, raw := range strings.Split(body, "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		indent, text, isBullet := stripBullet(raw)
		if !isBullet {
			text = strings.TrimSpace(raw)
			indent = 0
		}
		if isBullet && indent >= 2 && last != nil {
			if t := cleanValue(text); t != "" {
				last.items = append(last.items, t)
			}
			continue
		}
		segments := splitSegments(text, index)
		matched := false
		for _, seg := range segments {
			key, val, ok := matchLabel(seg, index)
			if !ok {
				continue
			}
			matched = true
			l := out[key]
			if l == nil {
				l = &labelled{}
				out[key] = l
			}
			l.seen = true
			if v := cleanValue(val); v != "" {
				switch {
				case l.value == "":
					l.value = v
				case repeated[key]:
					l.items = append(l.items, v)
				default:
					l.value += " " + v
				}
			}
			last = l
		}
		if !matched {
			if t := cleanValue(text); t != "" {
				loose = append(loose, t)
			}
		}
	}
	return out, loose
}

func matchLabel(seg string, index map[string]string) (key, value string, ok bool) {
	i := strings.Index(seg, ":")
	if i <= 0 {
		return "", "", false
	}
	key, ok = index[normLabel(seg[:i])]
	if !ok {
		if m := impactRe.FindStringSubmatch(normLabel(seg[:i])); m != nil {
			key, ok = index["impact"], true
		}
	}
	if !ok {
		return "", "", false
	}
	return key, strings.TrimSpace(seg[i+1:]), true
}

var impactRe = regexp.MustCompile(`^impact \d+$`)

func splitSegments(text string, index map[string]string) []string {
	parts := strings.Split(text, " · ")
	if len(parts) == 1 {
		return parts
	}
	var segs []string
	for _, p := range parts {
		if _, _, ok := matchLabel(p, index); ok || len(segs) == 0 {
			segs = append(segs, p)
			continue
		}
		segs[len(segs)-1] += " · " + p
	}
	return segs
}

// values returns the list value of a labelled field: its sub-bullets plus the
// inline value (split on commas unless lines is set).
func (l *labelled) values(lines bool) []string {
	if l == nil {
		return nil
	}
	var out []string
	if l.value != "" {
		if lines {
			out = append(out, l.value)
		} else {
			out = append(out, splitList(l.value)...)
		}
	}
	for _, it := range l.items {
		if lines {
			out = append(out, it)
		} else {
			out = append(out, splitList(it)...)
		}
	}
	return out
}

func (l *labelled) scalar() string {
	if l == nil {
		return ""
	}
	if len(l.items) == 0 {
		return l.value
	}
	return strings.TrimSpace(l.value + " " + strings.Join(l.items, " "))
}
