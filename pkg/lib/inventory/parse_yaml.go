package inventory

import (
	"fmt"
	"strings"
)

// parseYAML reads a promptfoo config: every item of the top-level tests list is a test.
func parseYAML(text string) Parsed {
	lines := strings.Split(text, "\n")
	p := Parsed{Language: "yaml"}
	inTests := false
	itemIndent := -1
	var cur *RawTest
	var above []string
	flush := func() {
		if cur != nil {
			if cur.Name == "" {
				cur.Name = fmt.Sprintf("test %d", len(p.Tests)+1)
			}
			p.Tests = append(p.Tests, *cur)
			cur = nil
		}
	}
	for i, raw := range lines {
		l := strings.TrimRight(raw, "\r")
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "#") {
			c := strings.TrimSpace(strings.TrimPrefix(t, "#"))
			if cur != nil {
				cur.Comments = append(cur.Comments, c)
			} else {
				above = append(above, c)
			}
			continue
		}
		ind := indentOf(l)
		if ind == 0 {
			flush()
			inTests = t == "tests:"
			itemIndent = -1
			above = nil
			continue
		}
		if !inTests {
			continue
		}
		if strings.HasPrefix(t, "- ") || t == "-" {
			if itemIndent < 0 {
				itemIndent = ind
			}
			if ind == itemIndent {
				flush()
				cur = &RawTest{Line: i + 1, Comments: above}
				above = nil
				t = strings.TrimSpace(strings.TrimPrefix(t, "-"))
			}
		}
		if cur == nil {
			continue
		}
		cur.Body += t + "\n"
		if c, ok := pyComment(t); ok {
			cur.Comments = append(cur.Comments, c)
		}
		if v, ok := strings.CutPrefix(t, "description:"); ok && cur.Name == "" {
			cur.Name = strings.Trim(strings.TrimSpace(stripYAMLComment(v)), `"'`)
		}
	}
	flush()
	return p
}

func stripYAMLComment(v string) string {
	if i := strings.Index(v, " #"); i >= 0 {
		return v[:i]
	}
	return v
}
