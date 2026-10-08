package runners

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// LineCoverage maps a file to its instrumented lines; the value is true when
// the line ran at least once. A line absent from the map is not code.
type LineCoverage map[string]map[int]bool

func (lc LineCoverage) mark(file string, line int, covered bool) {
	m := lc[file]
	if m == nil {
		m = map[int]bool{}
		lc[file] = m
	}
	m[line] = m[line] || covered
}

// ErrCoverageFormat is returned for a coverage file that is none of Go
// cover profile, lcov or Cobertura.
var ErrCoverageFormat = errors.New("runners: unknown coverage format")

var goBlock = regexp.MustCompile(`^(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$`)

// ParseCoverage reads a Go cover profile, an lcov tracefile or a Cobertura
// XML report; the format is detected from the content.
func ParseCoverage(data []byte) (LineCoverage, error) {
	trim := bytes.TrimLeft(data, " \t\r\n\ufeff")
	switch {
	case bytes.HasPrefix(trim, []byte("mode:")):
		return parseGoProfile(trim)
	case bytes.HasPrefix(trim, []byte("<")):
		return parseCobertura(trim)
	case bytes.Contains(trim, []byte("SF:")):
		return parseLcov(trim)
	}
	return nil, ErrCoverageFormat
}

func parseGoProfile(data []byte) (LineCoverage, error) {
	lc := LineCoverage{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if first {
			first = false
			continue
		}
		if line == "" {
			continue
		}
		m := goBlock.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("runners: cover profile line %q", line)
		}
		start, _ := strconv.Atoi(m[2])
		end, _ := strconv.Atoi(m[3])
		count, _ := strconv.Atoi(m[4])
		for l := start; l <= end; l++ {
			lc.mark(m[1], l, count > 0)
		}
	}
	return lc, sc.Err()
}

func parseLcov(data []byte) (LineCoverage, error) {
	lc := LineCoverage{}
	file := ""
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "SF:"):
			file = strings.TrimPrefix(line, "SF:")
		case strings.HasPrefix(line, "DA:") && file != "":
			parts := strings.Split(strings.TrimPrefix(line, "DA:"), ",")
			if len(parts) < 2 {
				return nil, fmt.Errorf("runners: lcov line %q", line)
			}
			n, err1 := strconv.Atoi(parts[0])
			hits, err2 := strconv.Atoi(parts[1])
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("runners: lcov line %q", line)
			}
			lc.mark(file, n, hits > 0)
		case line == "end_of_record":
			file = ""
		}
	}
	return lc, sc.Err()
}

func parseCobertura(data []byte) (LineCoverage, error) {
	var doc struct {
		Classes []struct {
			File  string `xml:"filename,attr"`
			Lines []struct {
				N    int `xml:"number,attr"`
				Hits int `xml:"hits,attr"`
			} `xml:"lines>line"`
		} `xml:"packages>package>classes>class"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("runners: cobertura: %w", err)
	}
	lc := LineCoverage{}
	for _, c := range doc.Classes {
		for _, l := range c.Lines {
			lc.mark(c.File, l.N, l.Hits > 0)
		}
	}
	return lc, nil
}

// Merge adds other to lc: a line is covered when either report covers it.
func (lc LineCoverage) Merge(other LineCoverage) {
	for f, lines := range other {
		for n, c := range lines {
			lc.mark(f, n, c)
		}
	}
}

// ChangedLines is the set of added or modified lines of a patch, per file.
type ChangedLines map[string][]int

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// ParseChangedLines reads a unified diff and returns the new-side line numbers
// of every added line, per new path. Deleted files and binary files add nothing.
func ParseChangedLines(patch string) ChangedLines {
	out := ChangedLines{}
	file := ""
	next := 0
	inHunk := false
	for _, line := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, inHunk = "", false
		case !inHunk && strings.HasPrefix(line, "+++ "):
			p := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			if p == "/dev/null" {
				file = ""
			} else {
				file = strings.TrimPrefix(p, "b/")
			}
		case strings.HasPrefix(line, "@@"):
			if m := hunkHeader.FindStringSubmatch(line); m != nil {
				next, _ = strconv.Atoi(m[1])
				inHunk = true
			}
		case !inHunk || file == "":
		case strings.HasPrefix(line, "+"):
			out[file] = append(out[file], next)
			next++
		case strings.HasPrefix(line, "-"), strings.HasPrefix(line, `\`):
		default:
			next++
		}
	}
	return out
}

// Files returns the changed paths in order.
func (c ChangedLines) Files() []string {
	out := make([]string, 0, len(c))
	for f := range c {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// ChangedCoverage is the coverage of the changed lines.
type ChangedCoverage struct {
	Covered int
	Total   int
}

// Pct is the percentage of instrumented changed lines that ran, 0 to 100.
func (c ChangedCoverage) Pct() float64 {
	if c.Total == 0 {
		return 0
	}
	return float64(c.Covered) * 100 / float64(c.Total)
}

// Measured reports whether any changed line was instrumented. A diff that only
// touches docs or comments measures nothing, and nothing is not 100 percent.
func (c ChangedCoverage) Measured() bool { return c.Total > 0 }

// CoverageOfChanged counts the instrumented changed lines that ran. A coverage
// path matches a changed path when they are equal or one ends with "/" and the
// other (Go profiles name files by import path, lcov by a path under a root).
func CoverageOfChanged(changed ChangedLines, cov LineCoverage) ChangedCoverage {
	var res ChangedCoverage
	for file, lines := range changed {
		var entry map[int]bool
		for cf, m := range cov {
			if cf == file || strings.HasSuffix(cf, "/"+file) || strings.HasSuffix(file, "/"+cf) {
				entry = m
				break
			}
		}
		if entry == nil {
			continue
		}
		for _, n := range lines {
			if hit, ok := entry[n]; ok {
				res.Total++
				if hit {
					res.Covered++
				}
			}
		}
	}
	return res
}
