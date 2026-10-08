package harness

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Script says what the fake harness does.
type Script struct {
	// Files are written through the session, so the sandbox policy applies.
	Files map[string]string
	// Remove lists files to delete through the session.
	Remove []string
	// Result is written to RESULT.json. Nil derives one from Files.
	Result *common.HarnessResult
	// NoResult makes the run end without RESULT.json.
	NoResult bool
	// Usage is reported to the Meter.
	Usage Usage
}

// Fake writes scripted files and a RESULT.json. A write the policy denies is
// skipped and reported at the end as a DeniedWritesError, the way a coding agent
// sees a refused tool call and carries on.
type Fake struct {
	mu     sync.Mutex
	script Script
	tasks  []common.HarnessTask
}

var _ Harness = (*Fake)(nil)

// NewFake returns a fake that follows script.
func NewFake(script Script) *Fake { return &Fake{script: script} }

// Tasks returns every task the fake was given.
func (f *Fake) Tasks() []common.HarnessTask {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]common.HarnessTask(nil), f.tasks...)
}

// Run implements ports.Harness.
func (f *Fake) Run(ctx context.Context, session ports.Session, task common.HarnessTask) (common.HarnessResult, error) {
	f.mu.Lock()
	f.tasks = append(f.tasks, task)
	script := f.script
	f.mu.Unlock()
	Report(ctx, script.Usage)

	var denied, written []string
	for _, p := range sortedKeys(script.Files) {
		if err := session.WriteFile(ctx, p, []byte(script.Files[p])); err != nil {
			if isDenied(err) {
				denied = append(denied, p)
				continue
			}
			return common.HarnessResult{}, err
		}
		written = append(written, p)
	}
	for _, p := range script.Remove {
		if _, err := session.Exec(ctx, []string{"rm", "-f", p}, common.ExecOptions{}); err != nil {
			if isDenied(err) {
				denied = append(denied, p)
				continue
			}
			return common.HarnessResult{}, err
		}
		written = append(written, p)
	}
	res := common.HarnessResult{Summary: "scripted harness run", FilesChanged: written}
	sort.Strings(res.FilesChanged)
	for _, p := range res.FilesChanged {
		if isTestFile(p) {
			res.TestsAdded = append(res.TestsAdded, p)
		}
	}
	if script.Result != nil {
		res = *script.Result
	}
	if !script.NoResult {
		raw, err := json.Marshal(res)
		if err != nil {
			return common.HarnessResult{}, err
		}
		if err := session.WriteFile(ctx, ResultPath, raw); err != nil {
			if !isDenied(err) {
				return common.HarnessResult{}, err
			}
			denied = append(denied, ResultPath)
		}
	}
	if len(denied) > 0 {
		return common.HarnessResult{}, &DeniedWritesError{Paths: denied}
	}
	if script.NoResult {
		return common.HarnessResult{}, ErrNoResult
	}
	return res, nil
}

func isDenied(err error) bool { return errors.Is(err, ports.ErrPolicyDenied) }
