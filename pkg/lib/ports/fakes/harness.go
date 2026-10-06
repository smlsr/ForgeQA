package fakes

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Harness writes the files named in the task into the session, plus a
// RESULT.json, and returns the scripted result.
type Harness struct {
	base
	result *common.HarnessResult
}

var _ ports.Harness = (*Harness)(nil)

// NewHarness returns a harness that reports the files it wrote.
func NewHarness() *Harness { return &Harness{} }

// Reply scripts the result Run returns and writes to RESULT.json.
func (f *Harness) Reply(r common.HarnessResult) *Harness {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.result = &r
	return f
}

// Run implements ports.Harness.
func (f *Harness) Run(ctx context.Context, session ports.Session, task common.HarnessTask) (common.HarnessResult, error) {
	unlock, err := f.begin("Run", fmt.Sprint(len(task.Files)))
	if err != nil {
		return common.HarnessResult{}, err
	}
	defer unlock()
	paths := make([]string, 0, len(task.Files))
	for p := range task.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if len(task.AllowedPaths) > 0 && !matchAny(task.AllowedPaths, p) {
			return common.HarnessResult{}, fmt.Errorf("%w: %s is outside the allowed paths", ports.ErrPolicyDenied, p)
		}
		if err := session.WriteFile(ctx, p, []byte(task.Files[p])); err != nil {
			return common.HarnessResult{}, err
		}
	}
	res := common.HarnessResult{Summary: "scripted harness run", FilesChanged: paths}
	for _, p := range paths {
		if isTestPath(p) {
			res.TestsAdded = append(res.TestsAdded, p)
		}
	}
	if f.result != nil {
		res = *f.result
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return common.HarnessResult{}, err
	}
	if err := session.WriteFile(ctx, "RESULT.json", raw); err != nil {
		return common.HarnessResult{}, err
	}
	return res, nil
}
