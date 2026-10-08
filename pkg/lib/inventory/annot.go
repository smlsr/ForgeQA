package inventory

import (
	"regexp"
	"sort"
	"strings"
)

var (
	acTag       = regexp.MustCompile(`@ac[ \t]+((?:AC-\d+(?:[ \t]*,[ \t]*|[ \t]+)?)+)`)
	acToken     = regexp.MustCompile(`AC-\d+`)
	acBracket   = regexp.MustCompile(`\[(AC-\d+)\]`)
	acColon     = regexp.MustCompile(`(?:^|[^\w-])(AC-\d+):`)
	areaTag     = regexp.MustCompile(`@area[ \t]+([A-Za-z0-9_,\- \t]+)`)
	ticketTag   = regexp.MustCompile(`@ticket[ \t]+([A-Za-z][A-Za-z0-9]*-\d+|[A-Za-z]-\d+)`)
	kindTag     = regexp.MustCompile(`@kind[ \t]+([a-z0-9]+)`)
	tagTag      = regexp.MustCompile(`@tags?[ \t]+([A-Za-z0-9_,\- \t]+)`)
	listSplit   = regexp.MustCompile(`[,\s]+`)
	annotLineRe = regexp.MustCompile(`@(?:ac|area|ticket|kind|tags?)\b`)
)

// Annotations are what the comments and the name of a test declare.
type Annotations struct {
	ACRefs []string
	Areas  []string
	Tags   []string
	Ticket string
	Kind   Kind
}

// readAnnotations reads the annotations of text, the joined name and comments of one test.
func readAnnotations(texts ...string) Annotations {
	var a Annotations
	acs, areas, tags := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, text := range texts {
		for _, m := range acTag.FindAllStringSubmatch(text, -1) {
			for _, id := range acToken.FindAllString(m[1], -1) {
				acs[id] = true
			}
		}
		for _, m := range acBracket.FindAllStringSubmatch(text, -1) {
			acs[m[1]] = true
		}
		for _, m := range acColon.FindAllStringSubmatch(text, -1) {
			acs[m[1]] = true
		}
		for _, line := range strings.Split(text, "\n") {
			if !annotLineRe.MatchString(line) {
				continue
			}
			if m := areaTag.FindStringSubmatch(line); m != nil {
				addWords(areas, m[1])
			}
			if m := tagTag.FindStringSubmatch(line); m != nil {
				addWords(tags, m[1])
			}
			if m := ticketTag.FindStringSubmatch(line); m != nil && a.Ticket == "" {
				a.Ticket = m[1]
			}
			if m := kindTag.FindStringSubmatch(line); m != nil && a.Kind == "" {
				a.Kind = Kind(m[1])
			}
		}
	}
	a.ACRefs, a.Areas, a.Tags = keys(acs), keys(areas), keys(tags)
	return a
}

func addWords(set map[string]bool, s string) {
	for _, w := range listSplit.Split(strings.TrimSpace(s), -1) {
		if w != "" && !strings.HasPrefix(w, "@") {
			set[strings.ToLower(w)] = true
		}
	}
}

func keys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func mergeStrings(lists ...[]string) []string {
	set := map[string]bool{}
	for _, l := range lists {
		for _, s := range l {
			set[s] = true
		}
	}
	return keys(set)
}
