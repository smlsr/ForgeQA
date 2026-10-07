package harness

import "strings"

func isTestFile(p string) bool {
	return strings.HasSuffix(p, "_test.go") || strings.Contains(p, ".test.") || strings.Contains(p, ".spec.") ||
		strings.HasPrefix(p[strings.LastIndex(p, "/")+1:], "test_")
}
