package inventory

import (
	"regexp"
	"strings"
)

var (
	javaImport   = regexp.MustCompile(`(?m)^\s*import\s+(?:static\s+)?([\w.*]+)\s*;`)
	javaTestAnno = regexp.MustCompile(`@(?:Test|ParameterizedTest|RepeatedTest|TestFactory)\b`)
	javaMethod   = regexp.MustCompile(`(?:public\s+|protected\s+|private\s+|static\s+|final\s+)*(?:void|\w+)\s+(\w+)\s*\(`)
	javaTagAnno  = regexp.MustCompile(`@Tag\(\s*"([^"]+)"\s*\)`)
	javaDisplay  = regexp.MustCompile(`@DisplayName\(\s*"([^"]+)"\s*\)`)
)

func parseJava(text string) Parsed {
	s := newSource(text)
	cs := cComments(s)
	p := Parsed{Language: "java", Header: headerComments(s, cs)}
	for _, m := range javaImport.FindAllStringSubmatch(text, -1) {
		p.Imports = append(p.Imports, m[1])
	}
	for _, loc := range javaTestAnno.FindAllStringIndex(text, -1) {
		rest := text[loc[1]:]
		m := javaMethod.FindStringSubmatchIndex(rest)
		if m == nil {
			continue
		}
		annos := text[loc[0] : loc[1]+m[0]]
		name := rest[m[2]:m[3]]
		bodyStart := loc[1] + m[1]
		open := strings.IndexByte(text[bodyStart:], '{')
		bodyEnd := bodyStart
		if open >= 0 {
			bodyStart += open
			bodyEnd = min(matchClose(text, bodyStart)+1, len(text))
		}
		line := s.line(loc[0])
		t := RawTest{Name: name, Line: line, Body: text[bodyStart:bodyEnd], Comments: commentsFor(cs, line, bodyStart, bodyEnd)}
		for _, tm := range javaTagAnno.FindAllStringSubmatch(annos, -1) {
			t.Tags = append(t.Tags, tm[1])
		}
		for _, dm := range javaDisplay.FindAllStringSubmatch(annos, -1) {
			t.Comments = append(t.Comments, dm[1])
		}
		p.Tests = append(p.Tests, t)
	}
	return p
}
