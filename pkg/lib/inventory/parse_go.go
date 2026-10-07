package inventory

import (
	"regexp"
	"strings"
)

var (
	goTestFunc   = regexp.MustCompile(`(?m)^func\s+((?:Test|Fuzz|Benchmark)\w*)\s*\(\s*\w+\s+\*testing\.([TFB])\s*\)\s*\{?`)
	goImportBlk  = regexp.MustCompile(`(?s)\bimport\s*\((.*?)\)`)
	goImportOne  = regexp.MustCompile(`(?m)^\s*import\s+(?:[\w.]+\s+)?"([^"]+)"`)
	goQuoted     = regexp.MustCompile(`"([^"]+)"`)
	goBuildLine  = regexp.MustCompile(`(?m)^//\s*(?:go:build|\+build)\s+(.*)$`)
	buildWordSep = regexp.MustCompile(`[^A-Za-z0-9_]+`)
)

func parseGo(text string) Parsed {
	s := newSource(text)
	cs := cComments(s)
	p := Parsed{Language: "go", Header: headerComments(s, cs)}

	words := map[string]bool{}
	for _, m := range goBuildLine.FindAllStringSubmatch(text, -1) {
		for _, w := range buildWordSep.Split(m[1], -1) {
			if w != "" && w != "ignore" {
				words[w] = true
			}
		}
	}
	p.BuildTags = keys(words)

	for _, m := range goImportBlk.FindAllStringSubmatch(text, -1) {
		for _, q := range goQuoted.FindAllStringSubmatch(m[1], -1) {
			p.Imports = append(p.Imports, q[1])
		}
	}
	for _, m := range goImportOne.FindAllStringSubmatch(text, -1) {
		p.Imports = append(p.Imports, m[1])
	}

	for _, loc := range goTestFunc.FindAllStringSubmatchIndex(text, -1) {
		name := text[loc[2]:loc[3]]
		kind := text[loc[4]:loc[5]]
		openAt := strings.IndexByte(text[loc[1]-1:], '{')
		bodyStart, bodyEnd := loc[1], loc[1]
		if openAt >= 0 {
			bodyStart = loc[1] - 1 + openAt
			bodyEnd = matchClose(text, bodyStart) + 1
			if bodyEnd > len(text) {
				bodyEnd = len(text)
			}
		}
		line := s.line(loc[0])
		p.Tests = append(p.Tests, RawTest{
			Name:      name,
			Line:      line,
			Comments:  commentsFor(cs, line, bodyStart, bodyEnd),
			Body:      text[bodyStart:bodyEnd],
			Benchmark: kind == "B",
		})
	}
	return p
}
