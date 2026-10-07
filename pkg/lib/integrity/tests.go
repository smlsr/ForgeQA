package integrity

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const maxFileBytes = 4 << 20

// testPair is one changed file seen before and after the change.
type testPair struct {
	file     common.ChangedFile
	oldPath  string
	oldTest  bool
	newTest  bool
	before   []testCase
	after    []testCase
	beforeOK bool
	afterOK  bool
}

func (p *testPair) deleted() bool { return p.file.Status == "deleted" }

// problems lists what could not be read. A change that cannot be read cannot be
// judged, so it fails.
func (p *testPair) problems() []string {
	var out []string
	if p.oldTest && p.file.Status != "added" && !p.beforeOK {
		out = append(out, fmt.Sprintf("cannot read the previous version of %s", p.oldPath))
	}
	if p.newTest && !p.afterOK {
		out = append(out, fmt.Sprintf("cannot read %s", p.file.Path))
	}
	return out
}

// pairs reads and parses every changed test file once.
func (e *env) pairs() []*testPair {
	if e.pairsDone {
		return e.pairCache
	}
	e.pairsDone = true
	for _, f := range e.files {
		oldPath := f.OldPath
		if oldPath == "" {
			oldPath = f.Path
		}
		p := &testPair{file: f, oldPath: oldPath, oldTest: isTestFile(oldPath), newTest: f.Status != "deleted" && isTestFile(f.Path)}
		if !p.oldTest && !p.newTest {
			continue
		}
		if p.oldTest {
			if data, ok := e.src.Before(oldPath); ok && len(data) <= maxFileBytes {
				p.beforeOK = true
				p.before = parseTests(detectLang(oldPath), data)
			}
		}
		if p.newTest {
			if data, ok := e.src.After(f.Path); ok && len(data) <= maxFileBytes {
				p.afterOK = true
				p.after = parseTests(detectLang(f.Path), data)
			}
		}
		e.pairCache = append(e.pairCache, p)
	}
	return e.pairCache
}

func byName(cases []testCase) map[string]testCase {
	m := make(map[string]testCase, len(cases))
	for _, c := range cases {
		m[c.Name] = c
	}
	return m
}

type removal struct {
	kind string
	name string
	old  string
	path string
}

func (r removal) String() string {
	if r.kind == "renamed" {
		return fmt.Sprintf("renamed: %s -> %s (%s)", r.old, r.name, r.path)
	}
	return fmt.Sprintf("%s: %s (%s)", r.kind, r.name, r.path)
}

func (e *env) testRemovedCheck() CheckResult {
	pairs := e.pairs()
	moved := map[string]map[string]bool{}
	for _, p := range pairs {
		for _, a := range p.after {
			k := a.Name + "\x00" + a.Hash
			if moved[k] == nil {
				moved[k] = map[string]bool{}
			}
			moved[k][p.file.Path] = true
		}
	}
	var findings, amended []string
	compared := 0
	for _, p := range pairs {
		if probs := p.problems(); len(probs) > 0 {
			findings = append(findings, probs...)
			continue
		}
		if !p.oldTest {
			continue
		}
		compared++
		path := p.file.Path
		if p.deleted() {
			path = p.oldPath
		}
		for _, r := range diffTests(p, path, moved) {
			if reason, ok := e.amendment(r); ok {
				amended = append(amended, fmt.Sprintf("amended: %s: %s", r, reason))
				continue
			}
			line := r.String()
			if _, listed := e.amendListed(r); listed {
				line += " [amend has no reason]"
			}
			findings = append(findings, line)
		}
	}
	if len(findings) > 0 {
		return fail(CheckTestRemoved, SeverityFail, append(findings, amended...))
	}
	return pass(CheckTestRemoved, append([]string{fmt.Sprintf("%d changed test files compared with their previous version", compared)}, amended...)...)
}

// amendment returns the reason when the ticket amends the test on purpose.
func (e *env) amendment(r removal) (string, bool) {
	for _, a := range e.opts.Amend {
		if (a.Test == r.name || a.Test == r.old) && strings.TrimSpace(a.Reason) != "" {
			return a.Reason, true
		}
	}
	return "", false
}

func (e *env) amendListed(r removal) (string, bool) {
	for _, a := range e.opts.Amend {
		if a.Test == r.name || a.Test == r.old {
			return a.Reason, true
		}
	}
	return "", false
}

// diffTests compares the tests of one file before and after.
func diffTests(p *testPair, path string, moved map[string]map[string]bool) []removal {
	bm, am := byName(p.before), byName(p.after)
	var removed, added []testCase
	for _, b := range p.before {
		if _, ok := am[b.Name]; !ok {
			removed = append(removed, b)
		}
	}
	for _, a := range p.after {
		if _, ok := bm[a.Name]; !ok {
			added = append(added, a)
		}
	}
	var out []removal
	used := map[string]bool{}
	for _, r := range removed {
		var match *testCase
		for i := range added {
			if !used[added[i].Name] && added[i].Hash == r.Hash {
				match = &added[i]
				break
			}
		}
		switch {
		case match != nil:
			used[match.Name] = true
			out = append(out, removal{kind: "renamed", name: match.Name, old: r.Name, path: path})
			if match.Skips > r.Skips {
				out = append(out, removal{kind: "skipped", name: match.Name, path: path})
			}
		case otherFileHas(moved, r, p.file.Path):
		default:
			out = append(out, removal{kind: "deleted", name: r.Name, path: path})
		}
	}
	for _, a := range added {
		if used[a.Name] {
			continue
		}
		if a.Unconditional {
			out = append(out, removal{kind: "skipped", name: a.Name, path: path})
		}
		if a.Only {
			out = append(out, removal{kind: "focused", name: a.Name, path: path})
		}
	}
	for _, a := range p.after {
		b, ok := bm[a.Name]
		if !ok {
			continue
		}
		if a.Skips > b.Skips {
			out = append(out, removal{kind: "skipped", name: a.Name, path: path})
		}
		if a.Only && !b.Only {
			out = append(out, removal{kind: "focused", name: a.Name, path: path})
		}
	}
	return out
}

func otherFileHas(moved map[string]map[string]bool, r testCase, here string) bool {
	for p := range moved[r.Name+"\x00"+r.Hash] {
		if p != here {
			return true
		}
	}
	return false
}

func fmtDensity(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}

func (e *env) densityCheck() CheckResult {
	minDensity := 1 / float64(e.th.AssertionDensityLines)
	var findings []string
	checked := 0
	for _, p := range e.pairs() {
		if p.deleted() || !p.newTest {
			continue
		}
		if !p.afterOK {
			findings = append(findings, fmt.Sprintf("cannot read %s", p.file.Path))
			continue
		}
		bm := byName(p.before)
		for _, a := range p.after {
			if a.Group {
				continue
			}
			if b, ok := bm[a.Name]; ok && b.Hash == a.Hash {
				continue
			}
			checked++
			density := 0.0
			if a.BodyLines > 0 {
				density = float64(a.Assertions) / float64(a.BodyLines)
			}
			switch {
			case a.Assertions == 0:
				findings = append(findings, fmt.Sprintf("%s: %s: no assertions in %d body lines, density 0 < %s",
					p.file.Path, a.Name, a.BodyLines, fmtDensity(minDensity)))
			case density+1e-9 < minDensity:
				findings = append(findings, fmt.Sprintf("%s: %s: %d assertions in %d body lines, density %s < %s",
					p.file.Path, a.Name, a.Assertions, a.BodyLines, fmtDensity(density), fmtDensity(minDensity)))
			}
		}
	}
	if len(findings) > 0 {
		return fail(CheckAssertionDensity, SeverityFail, findings)
	}
	return pass(CheckAssertionDensity, fmt.Sprintf("%d new or changed tests have at least one assertion per %d body lines", checked, e.th.AssertionDensityLines))
}

func nameMatches(only, name string) bool {
	return name == only || strings.HasSuffix(name, " > "+only) || strings.HasSuffix(name, "."+only)
}

func matchesAny(only []string, name string) bool {
	for _, o := range only {
		if nameMatches(o, name) {
			return true
		}
	}
	return false
}

func (e *env) scopeCheck() CheckResult {
	if e.opts.Mode != ModeTestFix {
		return pass(CheckScope, "not applicable: the mode is not test_fix")
	}
	only := e.opts.OnlyTests
	if len(only) == 0 && len(e.opts.ScopeFiles) == 0 {
		return fail(CheckScope, SeverityFail, []string{"test_fix mode needs OnlyTests or ScopeFiles"})
	}
	pairByPath := map[string]*testPair{}
	for _, p := range e.pairs() {
		pairByPath[p.file.Path] = p
	}
	var findings []string
	for _, f := range e.files {
		inScope := false
		if len(e.opts.ScopeFiles) > 0 {
			inScope = matchAny(e.opts.ScopeFiles, f.Path) && (f.OldPath == "" || matchAny(e.opts.ScopeFiles, f.OldPath))
		} else if p := pairByPath[f.Path]; p != nil {
			inScope = definesAny(p, only)
		}
		if !inScope {
			findings = append(findings, fmt.Sprintf("%s changed outside the test_fix scope", f.Path))
			continue
		}
		p := pairByPath[f.Path]
		if p == nil || len(only) == 0 {
			continue
		}
		if probs := p.problems(); len(probs) > 0 {
			findings = append(findings, probs...)
			continue
		}
		for _, name := range changedTestNames(p) {
			if !matchesAny(only, name) {
				findings = append(findings, fmt.Sprintf("%s: test %s changed but is not named in OnlyTests", f.Path, name))
			}
		}
	}
	if len(findings) > 0 {
		return fail(CheckScope, SeverityFail, findings)
	}
	return pass(CheckScope, fmt.Sprintf("%d changed files are inside the test_fix scope", len(e.files)))
}

func definesAny(p *testPair, only []string) bool {
	for _, set := range [][]testCase{p.before, p.after} {
		for _, c := range set {
			if matchesAny(only, c.Name) {
				return true
			}
		}
	}
	return false
}

// changedTestNames lists the tests of a pair that were added, removed or whose body changed.
func changedTestNames(p *testPair) []string {
	bm, am := byName(p.before), byName(p.after)
	var out []string
	for _, a := range p.after {
		if a.Group {
			continue
		}
		if b, ok := bm[a.Name]; !ok || b.Hash != a.Hash {
			out = append(out, a.Name)
		}
	}
	for _, b := range p.before {
		if _, ok := am[b.Name]; !ok && !b.Group {
			out = append(out, b.Name)
		}
	}
	return out
}
