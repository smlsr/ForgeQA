package tickets

import (
	"regexp"
	"strings"
)

var (
	htmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	aiExpanded   = regexp.MustCompile(`^\*?\(AI-expanded\b[^)]*\)\*?\s*`)
	listMarker   = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)
	checkbox     = regexp.MustCompile(`^\[[ xX]\]\s*`)
	headingLine  = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)[ \t]*#*[ \t]*$`)
	fenceLine    = regexp.MustCompile("^\\s*(```|~~~)")
	placeholder  = regexp.MustCompile(`^<[^<>]*>$`)
	wordSplitter = regexp.MustCompile(`\S+`)
)

// sectionKey is the canonical id of a template section.
type sectionKey string

const (
	secWhy       sectionKey = "why"
	secWhat      sectionKey = "what"
	secACs       sectionKey = "acs"
	secNFR       sectionKey = "nfr"
	secOut       sectionKey = "out"
	secTech      sectionKey = "tech"
	secFlag      sectionKey = "flag"
	secRelease   sectionKey = "release"
	secUI        sectionKey = "ui"
	secLogging   sectionKey = "logging"
	secMetrics   sectionKey = "metrics"
	secAnalytics sectionKey = "analytics"
	secEnvTest   sectionKey = "envtest"
	secEnv       sectionKey = "env"
	secTestData  sectionKey = "testdata"
	secDeps      sectionKey = "deps"
	secNotes     sectionKey = "notes"
)

var sectionNames = map[string]sectionKey{
	"why": secWhy, "context": secWhy,
	"what": secWhat, "description": secWhat,
	"acceptance criteria": secACs, "acceptance": secACs,
	"non-functional requirements": secNFR, "non functional requirements": secNFR, "nfrs": secNFR, "nfr": secNFR,
	"out of scope":           secOut,
	"technical details":      secTech,
	"feature flag & rollout": secFlag, "feature flag and rollout": secFlag, "feature flag": secFlag, "feature flags": secFlag,
	"release notes":  secRelease,
	"user interface": secUI, "ui": secUI,
	"logging":                   secLogging,
	"metrics, monitoring & slo": secMetrics, "metrics, monitoring and slo": secMetrics, "metrics": secMetrics, "monitoring": secMetrics,
	"analytics / statistics events": secAnalytics, "analytics events": secAnalytics, "analytics": secAnalytics,
	"environment & test data": secEnvTest, "environment and test data": secEnvTest,
	"environment":                 secEnv,
	"test data":                   secTestData,
	"dependencies, risks & links": secDeps, "dependencies, risks and links": secDeps, "dependencies": secDeps, "risks": secDeps, "links": secDeps,
	"notes": secNotes,
}

func sectionOf(heading string) (sectionKey, bool) {
	h := strings.ToLower(strings.TrimSpace(heading))
	h = strings.TrimRight(h, ":")
	h = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(h), "(required)"))
	h = strings.Join(strings.Fields(h), " ")
	k, ok := sectionNames[h]
	return k, ok
}

// document is a markdown ticket split into its title, header lines and sections.
type document struct {
	title    string
	preamble []string
	sections map[sectionKey][]string
	order    []sectionKey
	present  map[sectionKey]bool
	// contextAsWhy is true when Why came from a "Context" heading.
	contextAsWhy bool
}

func (d *document) body(k sectionKey) string {
	return strings.TrimSpace(strings.Join(d.sections[k], "\n"))
}

func (d *document) has(k sectionKey) bool { return d.present[k] }

// splitDocument cuts markdown into a title, preamble and known sections. A
// heading of any level that names a template section starts that section; any
// other heading stays in the body of the section it sits in. Headings inside
// fenced code are text.
func splitDocument(src string) *document {
	src = strings.ReplaceAll(strings.TrimPrefix(src, "\ufeff"), "\r\n", "\n")
	src = htmlComment.ReplaceAllString(src, "")
	d := &document{sections: map[sectionKey][]string{}, present: map[sectionKey]bool{}}
	var cur sectionKey
	inFence := false
	for _, line := range strings.Split(src, "\n") {
		if fenceLine.MatchString(line) {
			inFence = !inFence
		}
		if !inFence {
			if m := headingLine.FindStringSubmatch(line); m != nil {
				level, text := len(m[1]), strings.TrimSpace(m[2])
				if key, ok := sectionOf(text); ok {
					if key == secWhy && strings.EqualFold(strings.TrimSpace(text), "context") {
						d.contextAsWhy = true
					}
					cur = key
					if !d.present[key] {
						d.order = append(d.order, key)
					}
					d.present[key] = true
					continue
				}
				if level == 1 && cur == "" && d.title == "" {
					d.title = text
					continue
				}
			}
		}
		if cur == "" {
			d.preamble = append(d.preamble, line)
		} else {
			d.sections[cur] = append(d.sections[cur], line)
		}
	}
	return d
}

// cleanLine strips an AI-expanded marker and reports whether the line is a
// bare marker (nothing left after it).
func cleanLine(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if aiExpanded.MatchString(t) {
		t = strings.TrimSpace(aiExpanded.ReplaceAllString(t, ""))
		return t, t == ""
	}
	return t, false
}

// stripMarkers removes AI-expanded markers from block text and returns the
// number it removed. A line that was only a marker disappears.
func stripMarkers(text string) (string, int) {
	var out []string
	n := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if aiExpanded.MatchString(trimmed) {
			n++
			rest := strings.TrimSpace(aiExpanded.ReplaceAllString(trimmed, ""))
			if rest == "" {
				continue
			}
			line = rest
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n")), n
}

func notApplicable(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	return strings.HasPrefix(t, "not applicable") || strings.HasPrefix(t, "n/a")
}

func isPlaceholder(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || placeholder.MatchString(v) || strings.Contains(v, "<…>") || strings.Contains(v, "<...>") {
		return true
	}
	return false
}

func stripListMarker(line string) string {
	t := strings.TrimSpace(line)
	t = listMarker.ReplaceAllString(t, "")
	t = checkbox.ReplaceAllString(t, "")
	return strings.TrimSpace(t)
}

func isListLine(line string) bool { return listMarker.MatchString(strings.TrimSpace(line)) }

func wordCount(s string) int { return len(wordSplitter.FindAllString(s, -1)) }

// labelSet maps the surface spellings of a field label to a canonical id.
type labelSet map[string]string

type entry struct {
	key   string
	value string
}

func (ls labelSet) names() []string {
	out := make([]string, 0, len(ls))
	for n := range ls {
		out = append(out, n)
	}
	// longest first so "default per environment" beats "default"
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && len(out[j]) > len(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// match returns the canonical key and the value when seg starts with one of the labels.
func (ls labelSet) match(seg string) (string, string, bool) {
	s := strings.TrimSpace(seg)
	s = strings.TrimLeft(s, "*_ ")
	low := strings.ToLower(s)
	for _, name := range ls.names() {
		if !strings.HasPrefix(low, name) {
			continue
		}
		rest := s[len(name):]
		rest = strings.TrimLeft(rest, "*_ ")
		if rest == "" || (rest[0] != ':' && rest[0] != '=') {
			continue
		}
		rest = strings.TrimLeft(rest[1:], "*_ ")
		return ls[name], strings.TrimSpace(rest), true
	}
	return "", "", false
}

const dotSep = " · "

// scanLabeled reads the bullet lines of a section as "Label: value" entries.
// One line may hold several entries separated by " · "; an indented line that
// is not a new label continues the previous value. Lines that carry no known
// label are returned in rest.
func scanLabeled(lines []string, ls labelSet, skipPrefix ...string) (entries []entry, rest []string) {
	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		line, bare := cleanLine(strings.TrimSpace(stripListMarker(raw)))
		if bare {
			continue
		}
		indented := strings.HasPrefix(raw, "  ") || strings.HasPrefix(raw, "\t")
		for _, p := range skipPrefix {
			if strings.HasPrefix(strings.ToLower(line), p) {
				line = strings.TrimSpace(line[len(p):])
			}
		}
		segs := strings.Split(line, dotSep)
		matchedAny := false
		var cur *entry
		for i, seg := range segs {
			if key, val, ok := ls.match(seg); ok {
				entries = append(entries, entry{key: key, value: val})
				cur = &entries[len(entries)-1]
				matchedAny = true
				continue
			}
			if cur != nil && i > 0 {
				cur.value += dotSep + seg
			}
		}
		if matchedAny {
			continue
		}
		if indented && len(entries) > 0 {
			last := &entries[len(entries)-1]
			if last.value == "" {
				last.value = line
			} else {
				last.value += "\n" + line
			}
			continue
		}
		rest = append(rest, line)
	}
	for i := range entries {
		entries[i].value = strings.TrimSpace(entries[i].value)
		if isPlaceholder(entries[i].value) {
			entries[i].value = ""
		}
	}
	return entries, rest
}

func firstValue(entries []entry, key string) string {
	for _, e := range entries {
		if e.key == key && e.value != "" {
			return e.value
		}
	}
	return ""
}

func allValues(entries []entry, key string) []string {
	var out []string
	for _, e := range entries {
		if e.key == key && e.value != "" {
			out = append(out, e.value)
		}
	}
	return out
}

// splitList splits a comma or newline separated value into trimmed items.
func splitList(v string) []string {
	var out []string
	for _, line := range strings.Split(v, "\n") {
		line = stripListMarker(line)
		if line == "" {
			continue
		}
		for _, part := range strings.Split(line, ",") {
			part = strings.TrimSpace(strings.Trim(strings.TrimSpace(part), "`"))
			if part != "" && !isPlaceholder(part) {
				out = append(out, part)
			}
		}
	}
	return out
}
