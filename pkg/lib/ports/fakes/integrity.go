package fakes

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// skipMarkers are the added-line fragments that turn a test off.
var skipMarkers = []string{"t.Skip(", "t.SkipNow(", ".skip(", "xit(", "xdescribe(", "@pytest.mark.skip", "@Disabled"}

// Integrity applies three rules to the diff: every change is inside the write
// scope, no test file is deleted and no added line skips a test.
type Integrity struct{ base }

var _ ports.Integrity = (*Integrity)(nil)

// NewIntegrity returns the rule-based checker.
func NewIntegrity() *Integrity { return &Integrity{} }

// Check implements ports.Integrity.
func (f *Integrity) Check(_ context.Context, workspace string, diff common.DiffResult, opts common.IntegrityOptions) (common.IntegrityReport, error) {
	unlock, err := f.begin("Check", workspace)
	if err != nil {
		return common.IntegrityReport{}, err
	}
	defer unlock()
	var outside, deleted []string
	for _, file := range diff.Files {
		allowed := len(opts.WriteScope.Allow) == 0 || matchAny(opts.WriteScope.Allow, file.Path)
		if matchAny(opts.WriteScope.Deny, file.Path) {
			allowed = false
		}
		if !allowed {
			outside = append(outside, file.Path)
		}
		if file.Status == "deleted" && isTestPath(file.Path) {
			deleted = append(deleted, file.Path)
		}
	}
	var skipped []string
	for _, line := range strings.Split(diff.Patch, "\n") {
		if !strings.HasPrefix(line, "+") || strings.HasPrefix(line, "+++") {
			continue
		}
		for _, m := range skipMarkers {
			if strings.Contains(line, m) {
				skipped = append(skipped, strings.TrimSpace(line[1:]))
				break
			}
		}
	}
	checks := []common.IntegrityCheck{
		verdictOf("write_scope", outside, "changes outside the write scope"),
		verdictOf("no_deleted_tests", deleted, "deleted tests"),
		verdictOf("no_skipped_tests", skipped, "added lines that skip a test"),
	}
	report := common.IntegrityReport{Passed: true, Checks: checks}
	for _, c := range checks {
		if !c.Passed {
			report.Passed = false
		}
	}
	return report, nil
}

func verdictOf(name string, offenders []string, what string) common.IntegrityCheck {
	if len(offenders) == 0 {
		return common.IntegrityCheck{Check: name, Passed: true}
	}
	return common.IntegrityCheck{Check: name, Details: fmt.Sprintf("%s: %s", what, strings.Join(offenders, ", "))}
}
