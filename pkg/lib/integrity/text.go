package integrity

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// addedLines returns the lines the change added to f, with their line numbers
// in the new file when the patch or the file contents allow it.
func (e *env) addedLines(f common.ChangedFile) []addedLine {
	pf := e.patch.byPath(f.Path)
	if pf != nil && pf.numbered {
		return pf.added
	}
	after, ok := e.src.After(f.Path)
	if !ok || len(after) > maxFileBytes || bytes.IndexByte(after, 0) >= 0 {
		if pf != nil {
			return pf.added
		}
		return nil
	}
	var before []byte
	if f.Status != "added" {
		oldPath := f.OldPath
		if oldPath == "" {
			oldPath = f.Path
		}
		before, _ = e.src.Before(oldPath)
	}
	seen := map[string]int{}
	for _, ln := range strings.Split(string(before), "\n") {
		seen[ln]++
	}
	var out []addedLine
	for i, ln := range strings.Split(string(after), "\n") {
		if seen[ln] > 0 {
			seen[ln]--
			continue
		}
		out = append(out, addedLine{n: i + 1, text: ln})
	}
	return out
}

var (
	snapUpdateFlag = regexp.MustCompile(`--update-snapshots?\b|--updateSnapshot\b|--snapshot-update\b|\bUPDATE_SNAPSHOTS?\b`)
	snapShortFlag  = regexp.MustCompile(`\b(?:jest|vitest|playwright|ava|tap|pytest|go test)\b.*\s(-u|-update)(?:\s|$|")`)
	snapAssertion  = regexp.MustCompile(`\.(?:toMatchSnapshot|toMatchInlineSnapshot)\s*\(`)
)

// isBaseline reports whether p is a stored snapshot or golden file.
func isBaseline(p string) bool {
	if p == "" {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "__snapshots__" || strings.HasSuffix(seg, "-snapshots") {
			return true
		}
	}
	base := path.Base(p)
	return strings.HasSuffix(base, ".snap") || strings.HasSuffix(base, ".golden") || strings.Contains(base, ".golden.")
}

func (e *env) snapshotsCheck() CheckResult {
	var findings []string
	for _, f := range e.files {
		for _, p := range []string{f.OldPath, f.Path} {
			if isBaseline(p) && f.Status != "added" {
				findings = append(findings, fmt.Sprintf("baseline %s was %s", p, f.Status))
				break
			}
		}
		if f.Status == "deleted" || isBaseline(f.Path) {
			continue
		}
		for _, l := range e.addedLines(f) {
			where := f.Path
			if l.n > 0 {
				where += ":" + strconv.Itoa(l.n)
			}
			if m := snapUpdateFlag.FindString(l.text); m != "" {
				findings = append(findings, fmt.Sprintf("%s adds the snapshot update flag %s", where, m))
			} else if m := snapShortFlag.FindStringSubmatch(l.text); m != nil {
				findings = append(findings, fmt.Sprintf("%s adds the snapshot update flag %s", where, m[1]))
			}
			if isTestFile(f.Path) && snapAssertion.MatchString(l.text) {
				findings = append(findings, fmt.Sprintf("%s adds a snapshot assertion", where))
			}
		}
	}
	if len(findings) == 0 {
		return pass(CheckSnapshots, "no snapshot baseline, update flag or snapshot assertion changed")
	}
	if e.opts.CaseKind == "visual" && e.opts.SnapshotApproval {
		out := make([]string, 0, len(findings))
		for _, f := range findings {
			out = append(out, "approved visual change: "+f)
		}
		return pass(CheckSnapshots, out...)
	}
	return fail(CheckSnapshots, SeverityFail, findings)
}

const (
	sleepWarnSeconds = 2.0
	sleepFailSeconds = 5.0
)

var (
	waitForTimeoutRe = regexp.MustCompile(`\bwaitForTimeout\s*\(\s*([0-9]+(?:\.[0-9]+)?)?`)
	bareSleepRe      = regexp.MustCompile(`\bsleep\s*\(\s*([0-9]+(?:\.[0-9]+)?)?`)
	goSleepRe        = regexp.MustCompile(`\btime\.Sleep\(`)
)

func (e *env) antiPatternsCheck() CheckResult {
	var details []string
	failed := false
	for _, f := range e.files {
		if f.Status == "deleted" || !isTestFile(f.Path) {
			continue
		}
		l := detectLang(f.Path)
		after, ok := e.src.After(f.Path)
		if !ok || len(after) > maxFileBytes {
			details = append(details, fmt.Sprintf("cannot read %s", f.Path))
			failed = true
			continue
		}
		masked := strings.Split(maskSource(l, string(after), true), "\n")
		for _, al := range e.addedLines(f) {
			line := al.text
			if al.n > 0 && al.n <= len(masked) {
				line = masked[al.n-1]
			}
			for _, h := range sleepHits(l, line) {
				where := f.Path
				if al.n > 0 {
					where += ":" + strconv.Itoa(al.n)
				}
				switch {
				case h.seconds > sleepFailSeconds:
					details = append(details, fmt.Sprintf("%s: %s of %ss exceeds %ss", where, h.what, trimFloat(h.seconds), trimFloat(sleepFailSeconds)))
					failed = true
				case h.warn:
					details = append(details, fmt.Sprintf("warning: %s: %s", where, h.message()))
				}
			}
		}
	}
	if failed {
		return fail(CheckAntiPatterns, SeverityFail, details)
	}
	if len(details) == 0 {
		return pass(CheckAntiPatterns, "no fixed waits in added test lines")
	}
	return pass(CheckAntiPatterns, details...)
}

type sleepHit struct {
	what    string
	seconds float64
	known   bool
	warn    bool
}

func (h sleepHit) message() string {
	if !h.known {
		return h.what + " with a duration that is not a constant; wait on a condition instead"
	}
	return fmt.Sprintf("%s of %ss; wait on a condition instead", h.what, trimFloat(h.seconds))
}

// sleepHits finds fixed waits in one masked line.
func sleepHits(l lang, line string) []sleepHit {
	var out []sleepHit
	for _, m := range waitForTimeoutRe.FindAllStringSubmatch(line, -1) {
		h := sleepHit{what: "waitForTimeout"}
		if m[1] != "" {
			ms, _ := strconv.ParseFloat(m[1], 64)
			h.seconds, h.known = ms/1000, true
			h.warn = h.seconds > sleepWarnSeconds
		} else {
			h.warn = true
		}
		out = append(out, h)
	}
	for _, m := range bareSleepRe.FindAllStringSubmatch(line, -1) {
		h := sleepHit{what: "sleep()", warn: true}
		if m[1] != "" {
			v, _ := strconv.ParseFloat(m[1], 64)
			if l != langPython {
				v /= 1000
			}
			h.seconds, h.known = v, true
		}
		out = append(out, h)
	}
	for _, loc := range goSleepRe.FindAllStringIndex(line, -1) {
		open := loc[1] - 1
		closeAt := matchClose(line, open)
		h := sleepHit{what: "time.Sleep"}
		if closeAt > 0 {
			h.seconds, h.known = evalGoDuration(line[open+1 : closeAt])
		}
		h.warn = !h.known || h.seconds > sleepWarnSeconds
		out = append(out, h)
	}
	return out
}

var goUnits = map[string]float64{
	"time.Nanosecond": 1e-9, "time.Microsecond": 1e-6, "time.Millisecond": 1e-3,
	"time.Second": 1, "time.Minute": 60, "time.Hour": 3600,
}

// evalGoDuration evaluates a product such as `3 * time.Second` or
// `time.Duration(500) * time.Millisecond`. Anything else is not constant.
func evalGoDuration(expr string) (float64, bool) {
	if strings.ContainsAny(expr, "+-/%") {
		return 0, false
	}
	product := 1.0
	unit := 0.0
	for _, factor := range strings.Split(expr, "*") {
		f := strings.TrimSpace(factor)
		for {
			trimmed := f
			for _, wrap := range []string{"time.Duration(", "int64(", "int(", "float64(", "("} {
				if strings.HasPrefix(trimmed, wrap) && strings.HasSuffix(trimmed, ")") {
					trimmed = strings.TrimSpace(trimmed[len(wrap) : len(trimmed)-1])
				}
			}
			if trimmed == f {
				break
			}
			f = trimmed
		}
		if u, ok := goUnits[f]; ok {
			if unit != 0 {
				return 0, false
			}
			unit = u
			continue
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(f, "_", ""), 64)
		if err != nil {
			return 0, false
		}
		product *= n
	}
	if unit == 0 {
		return product * 1e-9, true
	}
	return product * unit, true
}
